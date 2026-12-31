package v1

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"slices"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"gopkg.in/yaml.v3"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// TemplateInfo is a starter policy to import.
type TemplateInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Note string `json:"note"`
}

// PolicyImport is a policy file or the id of a starter template.
type PolicyImport struct {
	Document string `json:"document,omitempty" doc:"YAML text of an exported policy"`
	Template string `json:"template,omitempty" doc:"Id from GET /templates, instead of document"`
	Name     string `json:"name,omitempty" maxLength:"120" doc:"Default: the name in the file"`
}

// ImportedItem is a building block an imported policy links to.
type ImportedItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// PolicyImported says what an import did.
type PolicyImported struct {
	ID            string         `json:"id" doc:"The new policy"`
	Name          string         `json:"name"`
	Created       []ImportedItem `json:"created" doc:"Building blocks that did not exist"`
	Reused        []ImportedItem `json:"reused" doc:"Building blocks with the same name that were already here; they were not changed"`
	NeedPasswords []string       `json:"needPasswords" doc:"New Wi-Fi groups whose networks need their password typed again"`
	MissingGames  []string       `json:"missingGames" doc:"Custom games that are not on this server; they were left out"`
}

// blockRef is a link inside a building block: rows[id] holds an id, which the
// document replaces by rows[name].
type blockRef struct{ rows, id, name, kind string }

// block is how one kind of building block is written to and read from a document.
type block struct {
	kind   string
	idKey  string // field of a policy item, "" when policies do not link it
	list   func(*policyspec.Document) *[]policyspec.Item
	refs   []blockRef
	load   func(ctx context.Context, q entity.Querier, id string) (any, error)
	create func(ctx context.Context, env *crud.Env, tx *sql.Tx, p *auth.Principal, v policyspec.Item) (string, error)
}

func newBlock[T any](kind, idKey string, list func(*policyspec.Document) *[]policyspec.Item, defaults T, refs ...blockRef) block {
	k, _ := entity.Get(kind)
	return block{kind, idKey, list, refs,
		func(ctx context.Context, q entity.Querier, id string) (any, error) {
			return crud.Get[T](ctx, q, k.Table, id)
		},
		func(ctx context.Context, env *crud.Env, tx *sql.Tx, p *auth.Principal, v policyspec.Item) (string, error) {
			item := defaults
			if err := recode(v, &item); err != nil {
				return "", unprocessable("%s %q: %v", kind, v["name"], err)
			}
			return crud.CreateIn(ctx, env, tx, p, kind, &item)
		}}
}

const gameKind = "game" // named by key, never created

// blocks are in the order they are created: a block comes after what it links to.
var blocks = []block{
	newBlock("software-group", "softwareGroupId", func(d *policyspec.Document) *[]policyspec.Item { return &d.SoftwareGroups }, SoftwareGroup{}),
	newBlock("hardware-group", "hardwareGroupId", func(d *policyspec.Document) *[]policyspec.Item { return &d.HardwareGroups }, HardwareGroup{}),
	newBlock("wifi-group", "wifiGroupId", func(d *policyspec.Document) *[]policyspec.Item { return &d.WifiGroups }, WifiGroup{}),
	newBlock("domain-group", "domainGroupId", func(d *policyspec.Document) *[]policyspec.Item { return &d.DomainGroups }, DomainGroup{SourceFormat: "plain", RefreshHours: 24}),
	newBlock("phone-group", "phoneGroupId", func(d *policyspec.Document) *[]policyspec.Item { return &d.PhoneGroups }, PhoneGroup{}),
	newBlock("place", "placeId", func(d *policyspec.Document) *[]policyspec.Item { return &d.Places }, Place{RadiusM: 200}),
	newBlock("holiday", "", func(d *policyspec.Document) *[]policyspec.Item { return &d.Holidays }, Holiday{}),
	newBlock("game-group", "", func(d *policyspec.Document) *[]policyspec.Item { return &d.GameGroups }, GameGroup{},
		blockRef{"games", "gameId", "game", gameKind}),
	newBlock("earning", "", func(d *policyspec.Document) *[]policyspec.Item { return &d.Earnings },
		Earning{SecondsPerCorrect: 60, MaxMinutesPerWindow: 30, Skips: 3, SkipWindowMinutes: 60, MinSeconds: 3, Bankable: true, RepeatPenaltyPct: 10, RepeatForgetAfter: 15},
		blockRef{"items", "gameId", "game", gameKind}, blockRef{"items", "gameGroupId", "gameGroup", "game-group"}),
	newBlock("schedule", "scheduleId", func(d *policyspec.Document) *[]policyspec.Item { return &d.Schedules }, Schedule{},
		blockRef{"windows", "earningId", "earning", "earning"}, blockRef{"windows", "softwareGroupId", "softwareGroup", "software-group"},
		blockRef{"holidays", "holidayId", "holiday", "holiday"}),
}

func blockOf(kind string) *block {
	i := slices.IndexFunc(blocks, func(b block) bool { return b.kind == kind })
	return &blocks[i]
}

func hasOS(kind string) bool { return kind == "software-group" || kind == "hardware-group" }

// recode copies a value through JSON, so documents use the API's field names.
func recode(in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

// serverFields are filled in by the server and left out of a document.
var serverFields = []string{"id", "createdAt", "updatedAt", "createdBy", "updatedBy", "usedBy", "position", "lastRefreshedAt", "lastError", "fromSource", "hasPassword", "isDefault"}

func strip(v policyspec.Item) policyspec.Item {
	for _, f := range serverFields {
		delete(v, f)
	}
	for k, x := range v {
		if x == nil || x == "" {
			delete(v, k)
		}
		if rows, ok := x.([]any); ok {
			for _, r := range rows {
				if m, ok := r.(map[string]any); ok {
					strip(m)
				}
			}
		}
	}
	return v
}

func rowsOf(v policyspec.Item, key string) []policyspec.Item {
	var out []policyspec.Item
	list, _ := v[key].([]any)
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// exporter collects what a policy links to.
type exporter struct {
	q     entity.Querier
	doc   policyspec.Document
	names map[string]string // kind/id to the name in the document
	os    map[string]string
	taken map[string]bool
}

// add puts a building block in the document once and returns its name there.
func (e *exporter) add(ctx context.Context, kind, id string) (string, error) {
	if n, ok := e.names[kind+"/"+id]; ok {
		return n, nil
	}
	if kind == gameKind {
		var key string
		err := e.q.QueryRowContext(ctx, `SELECT key FROM game WHERE id = ?`, id).Scan(&key)
		e.names[kind+"/"+id] = key
		return key, err
	}
	b := blockOf(kind)
	item, err := b.load(ctx, e.q, id)
	if err != nil {
		return "", err
	}
	v := policyspec.Item{}
	if err := recode(item, &v); err != nil {
		return "", err
	}
	strip(v)
	os, _ := v["os"].(string)
	name, _ := v["name"].(string)
	for base, n := name, 2; e.taken[kind+"/"+os+"/"+name]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	v["name"] = name
	e.taken[kind+"/"+os+"/"+name], e.names[kind+"/"+id], e.os[kind+"/"+id] = true, name, os
	for _, r := range b.refs {
		for _, row := range rowsOf(v, r.rows) {
			if err := e.link(ctx, row, r.id, r.name, r.kind); err != nil {
				return "", err
			}
		}
	}
	l := b.list(&e.doc)
	*l = append(*l, v)
	return name, nil
}

func (e *exporter) link(ctx context.Context, row policyspec.Item, idKey, nameKey, kind string) error {
	id, _ := row[idKey].(string)
	if id == "" {
		return nil
	}
	name, err := e.add(ctx, kind, id)
	if err != nil {
		return err
	}
	delete(row, idKey)
	row[nameKey] = name
	if hasOS(kind) {
		row["os"] = e.os[kind+"/"+id]
	}
	return nil
}

func exportPolicy(ctx context.Context, q entity.Querier, pol *Policy) (policyspec.Document, error) {
	e := &exporter{q: q, names: map[string]string{}, os: map[string]string{}, taken: map[string]bool{},
		doc: policyspec.Document{Name: pol.Name, Kind: pol.Kind, OS: deref(pol.OS), Note: pol.Note, Color: pol.Color, Settings: pol.Settings}}
	if pol.Triggers != nil {
		if err := recode(pol.Triggers, &e.doc.Triggers); err != nil {
			return e.doc, err
		}
	}
	for _, it := range pol.Items {
		row := policyspec.Item{}
		if err := recode(it, &row); err != nil {
			return e.doc, err
		}
		strip(row)
		if it.LimitMinutes == 0 {
			delete(row, "limitMinutes")
		}
		for _, b := range blocks {
			if b.idKey != "" {
				if err := e.link(ctx, row, b.idKey, "name", b.kind); err != nil {
					return e.doc, err
				}
			}
		}
		e.doc.Items = append(e.doc.Items, row)
	}
	return e.doc, nil
}

// importer creates a document's building blocks in one transaction.
type importer struct {
	env  *crud.Env
	tx   *sql.Tx
	p    *auth.Principal
	ids  map[string]string // kind/os/name and kind//name to id
	made []struct{ kind, id string }
	out  PolicyImported
}

func (m *importer) existing(ctx context.Context, kind, name, os string) (string, error) {
	k, _ := entity.Get(kind)
	q, args := `SELECT id FROM `+k.Table+` WHERE name = ?`, []any{name}
	if kind == gameKind {
		q = `SELECT id FROM game WHERE key = ?`
	}
	if os != "" {
		q, args = q+` AND os = ?`, append(args, os)
	}
	var id string
	err := m.tx.QueryRowContext(ctx, q+` ORDER BY created_at LIMIT 1`, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// find returns the id behind a name in the document.
func (m *importer) find(ctx context.Context, kind, name, os string) (string, error) {
	if id := m.ids[kind+"/"+os+"/"+name]; id != "" {
		return id, nil
	}
	id, err := m.existing(ctx, kind, name, os)
	if err == nil && id == "" && kind != gameKind {
		err = unprocessable("the policy links to %s %q, which is neither in the file nor on this server", kind, name)
	}
	return id, err
}

func (m *importer) unlink(ctx context.Context, row policyspec.Item, idKey, nameKey, kind string) error {
	name, _ := row[nameKey].(string)
	if name == "" {
		return nil
	}
	os := ""
	if hasOS(kind) {
		os, _ = row["os"].(string)
		delete(row, "os")
	}
	id, err := m.find(ctx, kind, name, os)
	if err != nil {
		return err
	}
	delete(row, nameKey)
	if id == "" {
		row["missing"] = true
		if !slices.Contains(m.out.MissingGames, name) {
			m.out.MissingGames = append(m.out.MissingGames, name)
		}
		return nil
	}
	row[idKey] = id
	return nil
}

func (m *importer) block(ctx context.Context, b block, v policyspec.Item) error {
	name, _ := v["name"].(string)
	os, _ := v["os"].(string)
	id, err := m.existing(ctx, b.kind, name, os)
	if err != nil {
		return err
	}
	if id != "" {
		m.out.Reused = append(m.out.Reused, ImportedItem{b.kind, name})
	} else {
		for _, r := range b.refs {
			var keep []any
			for _, row := range rowsOf(v, r.rows) {
				if err := m.unlink(ctx, row, r.id, r.name, r.kind); err != nil {
					return err
				}
				if row["missing"] == nil {
					keep = append(keep, row)
				}
			}
			if v[r.rows] != nil {
				v[r.rows] = keep
			}
		}
		if all, ok := v["autoAdd"]; ok && b.kind == "game-group" {
			// Files from before the choice was split by kind.
			v["autoAddArcade"], v["autoAddEducation"] = all, all
			delete(v, "autoAdd")
		}
		if pct, ok := v["timeMultiplierPct"]; ok && b.kind == "earning" {
			// Files from before the profile's multiplier went into its time per right answer.
			p, _ := strconv.ParseFloat(fmt.Sprint(pct), 64)
			s, err := strconv.ParseFloat(fmt.Sprint(v["secondsPerCorrect"]), 64)
			if err != nil {
				s = 60
			}
			v["secondsPerCorrect"] = min(3600, max(15, int(math.Round(s*p/1500))*15))
			delete(v, "timeMultiplierPct")
		}
		if id, err = b.create(ctx, m.env, m.tx, m.p, v); err != nil {
			return err
		}
		m.made = append(m.made, struct{ kind, id string }{b.kind, id})
		m.out.Created = append(m.out.Created, ImportedItem{b.kind, name})
		if b.kind == "wifi-group" && slices.ContainsFunc(rowsOf(v, "networks"), func(n policyspec.Item) bool { return n["action"] == "add" && n["security"] != "open" }) {
			m.out.NeedPasswords = append(m.out.NeedPasswords, name)
		}
	}
	m.ids[b.kind+"/"+os+"/"+name], m.ids[b.kind+"//"+name] = id, id
	return nil
}

func (m *importer) policy(ctx context.Context, doc policyspec.Document) error {
	for _, b := range blocks {
		for _, v := range *b.list(&doc) {
			if err := m.block(ctx, b, v); err != nil {
				return err
			}
		}
	}
	if doc.Items == nil {
		for _, s := range doc.Schedules {
			doc.Items = append(doc.Items, policyspec.Item{"kind": "schedule", "name": s["name"]})
		}
	}
	pol := Policy{Kind: doc.Kind, Settings: doc.Settings, Items: []PolicyItem{}}
	pol.Name, pol.Note, pol.Color = doc.Name, doc.Note, doc.Color
	if doc.OS != "" {
		pol.OS = &doc.OS
	}
	if doc.Triggers != nil {
		if err := recode(doc.Triggers, &pol.Triggers); err != nil {
			return unprocessable("triggers: %v", err)
		}
	}
	for _, row := range doc.Items {
		kind, _ := row["kind"].(string)
		i := slices.IndexFunc(blocks, func(b block) bool { return b.idKey == kind+"GroupId" || b.idKey == kind+"Id" })
		if kind == "" || i < 0 {
			return unprocessable("unknown item kind %q", kind)
		}
		if err := m.unlink(ctx, row, blocks[i].idKey, "name", blocks[i].kind); err != nil {
			return err
		}
		var it PolicyItem
		if err := recode(row, &it); err != nil {
			return unprocessable("item: %v", err)
		}
		pol.Items = append(pol.Items, it)
	}
	for base, n := pol.Name, 2; ; n++ {
		id, err := m.existing(ctx, "policy", pol.Name, "")
		if err != nil {
			return err
		}
		if id == "" {
			break
		}
		pol.Name = fmt.Sprintf("%s (%d)", base, n)
	}
	id, err := crud.CreateIn(ctx, m.env, m.tx, m.p, "policy", &pol)
	if err != nil {
		return err
	}
	m.made = append(m.made, struct{ kind, id string }{"policy", id})
	m.out.ID, m.out.Name = id, pol.Name
	return nil
}

// importPolicy creates a document's policy, and what it links to, in the caller's transaction.
// Call env.Created for each of made after the commit.
func (d *Deps) importPolicy(ctx context.Context, tx *sql.Tx, p *auth.Principal, doc policyspec.Document) (*importer, error) {
	// Through JSON once, so numbers and lists have the types the API works with.
	var err error
	plain := func(v any) {
		if err == nil {
			err = recode(v, v)
		}
	}
	plain(&doc.Settings)
	plain(&doc.Items)
	for _, b := range blocks {
		plain(b.list(&doc))
	}
	if err != nil {
		return nil, unprocessable("this is not a policy file: %v", err)
	}
	m := &importer{env: d.env, tx: tx, p: p, ids: map[string]string{}, out: PolicyImported{Created: []ImportedItem{}, Reused: []ImportedItem{}, NeedPasswords: []string{}, MissingGames: []string{}}}
	return m, m.policy(ctx, doc)
}

func registerPolicyTransfer(api huma.API, d *Deps) {
	tags := []string{"Policies"}
	huma.Register(api, huma.Operation{OperationID: "list-templates", Method: http.MethodGet, Path: Prefix + "/templates", Tags: tags, Summary: "Starter policy templates; import one with POST /policies/import"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []TemplateInfo }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			l, err := policyspec.Templates()
			out := []TemplateInfo{}
			for _, t := range l {
				out = append(out, TemplateInfo{t.ID, t.Name, t.Kind, t.Note})
			}
			return &struct{ Body []TemplateInfo }{out}, err
		})

	huma.Register(api, huma.Operation{OperationID: "export-policy", Method: http.MethodGet, Path: Prefix + "/policies/{id}/export", Tags: tags,
		Summary: "Download a policy and everything it links to as YAML (Wi-Fi passwords are left out)"},
		func(ctx context.Context, in *idPath) (*huma.StreamResponse, error) {
			if err := auth.Require(auth.FromContext(ctx), "policies.view"); err != nil {
				return nil, crud.Err(err)
			}
			pol, err := crud.Get[Policy](ctx, d.DB, "policy", in.ID)
			if err != nil {
				return nil, crud.Err(err)
			}
			doc, err := exportPolicy(ctx, d.DB, pol)
			if err != nil {
				return nil, crud.Err(err)
			}
			b, err := yaml.Marshal(doc)
			if err != nil {
				return nil, err
			}
			d.Audit(ctx, "policy.exported", "policy/"+in.ID, nil)
			return &huma.StreamResponse{Body: func(hctx huma.Context) {
				hctx.SetHeader("Content-Type", "application/yaml")
				hctx.SetHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": pol.Name + ".yaml"}))
				_, _ = hctx.BodyWriter().Write(b)
			}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "import-policy", Method: http.MethodPost, Path: Prefix + "/policies/import", Tags: tags,
		Summary: "Create a policy from an exported file or a starter template", DefaultStatus: http.StatusCreated, MaxBodyBytes: 8 << 20},
		func(ctx context.Context, in *struct{ Body PolicyImport }) (*struct{ Body PolicyImported }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "policies.edit"); err != nil {
				return nil, crud.Err(err)
			}
			var doc policyspec.Document
			if in.Body.Template != "" {
				l, err := policyspec.Templates()
				if err != nil {
					return nil, err
				}
				i := slices.IndexFunc(l, func(t policyspec.Document) bool { return t.ID == in.Body.Template })
				if i < 0 {
					return nil, unprocessable("unknown template %q", in.Body.Template)
				}
				doc = l[i]
			} else {
				dec := yaml.NewDecoder(bytes.NewReader([]byte(in.Body.Document)))
				dec.KnownFields(true)
				if err := dec.Decode(&doc); err != nil {
					return nil, unprocessable("this is not a policy file: %v", err)
				}
			}
			if in.Body.Name != "" {
				doc.Name = in.Body.Name
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			m, err := d.importPolicy(ctx, tx, p, doc)
			if err != nil {
				return nil, crud.Err(err)
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			for _, x := range m.made {
				d.env.Created(ctx, x.kind, x.id)
			}
			return &struct{ Body PolicyImported }{m.out}, nil
		})
}
