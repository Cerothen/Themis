// Package device is the agent API under /api/device/v1. A device proves its
// identity with its CA-issued certificate and a signed challenge (works behind
// a TLS-terminating proxy), then uses a short-lived bearer token. Every
// response is signed with the server identity key so the agent can check it
// came from the server it pinned at enrolment.
package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/ca"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/policy"
	"github.com/Cerothen/themis/server/internal/version"
	"github.com/Cerothen/themis/server/internal/wake"
)

// Prefix is where the device API lives.
const Prefix = "/api/device/v1"

// Deps reuses the admin API's dependencies.
type Deps = v1.Deps

type ctxKey struct{}

// FromContext returns the authenticated device id, or "".
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// Middleware authenticates device bearer tokens on device routes and signs
// every response (headers X-Themis-Time, X-Themis-Nonce, X-Themis-Signature).
func Middleware(d *Deps) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, Prefix+"/") {
				next.ServeHTTP(w, r)
				return
			}
			if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") && d.Devices != nil {
				if id, err := d.Devices.Authenticate(r.Context(), strings.TrimPrefix(h, "Bearer ")); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, id))
				}
			}
			if r.Header.Get("Upgrade") != "" || d.CA == nil {
				next.ServeHTTP(w, r)
				return
			}
			buf := &bufferedWriter{header: http.Header{}, status: http.StatusOK}
			next.ServeHTTP(buf, r)
			if buf.file != nil {
				defer buf.file.Close()
			}
			at := d.Now()
			nonce := r.Header.Get("X-Request-Nonce")
			sum, err := buf.sum()
			if err != nil {
				http.Error(w, "the file can't be read", http.StatusInternalServerError)
				return
			}
			if sig, err := d.CA.SignHashed(r.Method, r.URL.Path, sum, nonce, at); err == nil {
				buf.header.Set("X-Themis-Time", strconv.FormatInt(at.Unix(), 10))
				buf.header.Set("X-Themis-Nonce", nonce)
				buf.header.Set("X-Themis-Signature", base64.StdEncoding.EncodeToString(sig))
			}
			for k, v := range buf.header {
				w.Header()[k] = v
			}
			w.WriteHeader(buf.status)
			if buf.file != nil {
				_, _ = io.Copy(w, buf.file)
				return
			}
			_, _ = w.Write(buf.body.Bytes())
		})
	}
}

// bufferedWriter holds an answer back until it is signed. A file stays on the disk: apps can be
// two gigabytes, and several devices may fetch one at once.
type bufferedWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
	file   *os.File
}

func (b *bufferedWriter) sum() (out [sha256.Size]byte, err error) {
	if b.file == nil {
		return sha256.Sum256(b.body.Bytes()), nil
	}
	h := sha256.New()
	if _, err = io.Copy(h, b.file); err == nil {
		_, err = b.file.Seek(0, io.SeekStart)
	}
	return [sha256.Size]byte(h.Sum(nil)), err
}

func (b *bufferedWriter) Header() http.Header         { return b.header }
func (b *bufferedWriter) WriteHeader(s int)           { b.status = s }
func (b *bufferedWriter) Write(p []byte) (int, error) { return b.body.Write(p) }

func b64(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

func chainB64(chain [][]byte) []string {
	out := make([]string, len(chain))
	for i, c := range chain {
		out[i] = base64.StdEncoding.EncodeToString(c)
	}
	return out
}

// EnrollRequest is the first contact of a new device.
type EnrollRequest struct {
	Token string             `json:"token" minLength:"1"`
	CSR   string             `json:"csr" doc:"Base64 DER PKCS#10 request made with the device's Keystore key (EC P-256)"`
	Info  devices.DeviceInfo `json:"info"`
}

// Identity is what a device keeps after enrolment.
type Identity struct {
	DeviceID    string          `json:"deviceId"`
	Certificate string          `json:"certificate" doc:"Base64 DER client certificate"`
	CA          string          `json:"ca" doc:"Base64 DER CA certificate (pin its SHA-256)"`
	ServerChain []string        `json:"serverChain" doc:"Base64 DER: server identity, CA, cross-signed CA during a rotation"`
	Preset      json.RawMessage `json:"preset,omitempty"`
}

// SessionRequest exchanges a signed challenge for a bearer token.
type SessionRequest struct {
	Certificate string `json:"certificate" doc:"Base64 DER client certificate"`
	Nonce       string `json:"nonce,omitempty" doc:"From POST /challenge; empty asks for one"`
	Signature   string `json:"signature,omitempty" doc:"Base64 ASN.1 ECDSA over SHA-256 of the nonce bytes"`
	// Reported so an unknown device can ask to reconnect.
	Info devices.DeviceInfo `json:"info"`
}

// Session is a device's bearer token plus housekeeping hints.
type Session struct {
	Nonce      string            `json:"nonce,omitempty" doc:"Set when a challenge was requested"`
	Token      string            `json:"token,omitempty"`
	ExpiresAt  *time.Time        `json:"expiresAt,omitempty"`
	RenewCert  bool              `json:"renewCert" doc:"Past half-life or lapsed: call POST /cert/renew"`
	Handshake  version.Handshake `json:"handshake"`
	ServerTime time.Time         `json:"serverTime"`
}

// Checkin is a periodic status report.
type Checkin struct {
	devices.Status
	MinServer string `json:"minServer,omitempty" doc:"Oldest server this agent supports"`
}

// CheckinResult tells the device what to do next.
type CheckinResult struct {
	Pending   int               `json:"pendingCommands"`
	Revision  int64             `json:"revision" doc:"Refetch the bundle when this differs"`
	Handshake version.Handshake `json:"handshake"`
	Wake      *wake.Offer       `json:"wake,omitempty" doc:"Ways this server can wake the device; register with PUT /wake"`
}

// UserTicket lets the app in another user account enrol.
type UserTicket struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// CommandResult acknowledges a command.
type CommandResult struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
}

// Register adds the device routes.
func Register(api huma.API, d *Deps) {
	tags := []string{"Device API"}
	huma.Register(api, huma.Operation{OperationID: "device-server-identity", Method: http.MethodGet, Path: Prefix + "/server-identity", Tags: tags, Summary: "Server identity chain (verify response signatures against the pinned CA)"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
			if d.CA == nil {
				return nil, huma.Error503ServiceUnavailable("no certificate authority")
			}
			return &struct{ Body []string }{chainB64(d.CA.ServerChain())}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-enroll", Method: http.MethodPost, Path: Prefix + "/enroll", Tags: tags, Summary: "Enrol with a ticket and a CSR; returns the device certificate"},
		func(ctx context.Context, in *struct{ Body EnrollRequest }) (*struct{ Body Identity }, error) {
			if d.CA == nil || d.Devices == nil {
				return nil, huma.Error503ServiceUnavailable("enrolment unavailable")
			}
			der, err := b64(in.Body.CSR)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("csr must be base64 DER")
			}
			csr, err := x509.ParseCertificateRequest(der)
			if err != nil || csr.CheckSignature() != nil {
				return nil, huma.Error422UnprocessableEntity("invalid csr")
			}
			pub, err := x509.MarshalPKIXPublicKey(csr.PublicKey)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("invalid key")
			}
			dev, err := d.Devices.Enroll(ctx, in.Body.Token, base64.StdEncoding.EncodeToString(pub), in.Body.Info)
			if errors.Is(err, devices.ErrInvalidToken) {
				return nil, huma.Error401Unauthorized("invalid or expired enrolment ticket")
			}
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			id := dev.ID
			if dev.Again {
				err = letGo(ctx, d, "set_up_again", append(dev.Gone, id)...)
				for _, account := range dev.Gone {
					if err == nil {
						_, err = entity.Delete(ctx, d.DB, "device", account)
					}
				}
			}
			var cert *x509.Certificate
			if err == nil {
				cert, err = d.CA.Issue(ctx, d.DB, id, der, d.Now())
			}
			if err == nil && !dev.Again { // a known device keeps its PIN
				_, err = d.RotatePIN(ctx, d.DB, id)
			}
			if err != nil {
				if !dev.Again {
					_, _ = d.DB.ExecContext(ctx, `DELETE FROM device WHERE id = ?`, id)
				}
				return nil, err
			}
			what := "device.enrolled"
			if dev.Again {
				what = "device.set_up_again"
			}
			audit(ctx, d, id, what, nil)
			d.Changed(ctx, "device", id)
			chain := d.CA.ServerChain()
			return &struct{ Body Identity }{Identity{DeviceID: id, Certificate: base64.StdEncoding.EncodeToString(cert.Raw),
				CA: base64.StdEncoding.EncodeToString(chain[1]), ServerChain: chainB64(chain), Preset: dev.Preset}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-session", Method: http.MethodPost, Path: Prefix + "/session", Tags: tags,
		Summary: "Without nonce: get a challenge. With nonce + signature: get a bearer token. 403 revoked = let go; 409 = waiting for a parent to approve reconnecting"},
		func(ctx context.Context, in *struct{ Body SessionRequest }) (*struct{ Body Session }, error) {
			if d.CA == nil || d.Devices == nil {
				return nil, huma.Error503ServiceUnavailable("unavailable")
			}
			der, err := b64(in.Body.Certificate)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("certificate must be base64 DER")
			}
			st, err := d.CA.Verify(ctx, d.DB, der, d.Now())
			switch {
			case errors.Is(err, ca.ErrRevoked):
				return nil, huma.NewError(http.StatusForbidden, "revoked")
			case errors.Is(err, ca.ErrExpired), errors.Is(err, ca.ErrInvalid), errors.Is(err, ca.ErrUnknown):
				return nil, huma.Error401Unauthorized("certificate not accepted")
			case err != nil:
				return nil, err
			}
			out := Session{RenewCert: st.Renew, ServerTime: d.Now(), Handshake: version.Check(in.Body.Info.AgentVersion, "")}
			var exists int
			if err := d.DB.QueryRowContext(ctx, `SELECT count(*) FROM device WHERE id = ?`, st.DeviceID).Scan(&exists); err != nil {
				return nil, err
			}
			if exists == 0 {
				// Prove key possession before recording a reconnect request: an
				// unknown device signs the current Unix time as its nonce.
				t, perr := strconv.ParseInt(in.Body.Nonce, 10, 64)
				if perr != nil || d.Now().Sub(time.Unix(t, 0)).Abs() > ca.MaxSkew || ca.VerifyChallengeB64(der, in.Body.Nonce, in.Body.Signature) != nil {
					return nil, huma.NewError(http.StatusConflict, "unknown_device: sign the current Unix time as nonce to ask to reconnect")
				}
				asked, isNew, err := ca.HandleUnknown(ctx, d.DB, ca.Request{DeviceID: st.DeviceID, Fingerprint: st.Fingerprint, Name: in.Body.Info.Name,
					Model: in.Body.Info.Model, OS: orDefault(in.Body.Info.OS, "android"), AgentVersion: in.Body.Info.AgentVersion}, d.Now())
				if err != nil {
					return nil, err
				}
				if isNew {
					audit(ctx, d, st.DeviceID, "device.reconnect_requested", nil)
					d.Tell(notify.Message{Event: "device.reconnect_requested", DeviceID: st.DeviceID, Args: notify.Args{"device": notify.NameOr(in.Body.Info.Name, "a_device")}, URL: "/dashboard",
						Actions: []notify.Action{
							{Word: "approve", Path: "/api/v1/reconnect-requests/" + asked.ID + "/approve", Done: "approved"},
							{Word: "refuse", Path: "/api/v1/reconnect-requests/" + asked.ID + "/reject", Done: "refused"},
						}})
					if d.Hub != nil {
						d.Hub.EventFor("device.reconnect_requested", map[string]string{"deviceId": st.DeviceID, "name": in.Body.Info.Name}, func(p *auth.Principal) bool { return p.Can("devices.enroll") })
					}
				}
				return nil, huma.NewError(http.StatusConflict, "reconnect_pending")
			}
			if in.Body.Nonce == "" {
				nonce, err := d.Devices.Challenge(ctx, st.DeviceID)
				if err != nil {
					return nil, err
				}
				out.Nonce = nonce
				return &struct{ Body Session }{out}, nil
			}
			tok, exp, err := d.Devices.IssueTokenForCert(ctx, st.DeviceID, in.Body.Nonce, func(nonce string) error {
				return ca.VerifyChallengeB64(der, nonce, in.Body.Signature)
			})
			if err != nil {
				return nil, huma.Error401Unauthorized("challenge failed")
			}
			out.Token, out.ExpiresAt = tok, &exp
			return &struct{ Body Session }{out}, nil
		})

	type renewIn struct {
		Body struct {
			Certificate string `json:"certificate" doc:"Current (possibly lapsed) certificate"`
			CSR         string `json:"csr"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "device-renew-cert", Method: http.MethodPost, Path: Prefix + "/cert/renew", Tags: tags, Summary: "Renew the device certificate (revoked serials are refused)"},
		func(ctx context.Context, in *renewIn) (*struct{ Body Identity }, error) {
			id, err := need(ctx)
			if err != nil {
				return nil, err
			}
			old, err1 := b64(in.Body.Certificate)
			csr, err2 := b64(in.Body.CSR)
			if err1 != nil || err2 != nil {
				return nil, huma.Error422UnprocessableEntity("base64 DER expected")
			}
			st, err := d.CA.Verify(ctx, d.DB, old, d.Now())
			if err != nil || st.DeviceID != id {
				return nil, huma.Error403Forbidden("certificate not accepted")
			}
			c, err := d.CA.Renew(ctx, d.DB, old, csr, d.Now())
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			chain := d.CA.ServerChain()
			return &struct{ Body Identity }{Identity{DeviceID: id, Certificate: base64.StdEncoding.EncodeToString(c.Raw),
				CA: base64.StdEncoding.EncodeToString(chain[1]), ServerChain: chainB64(chain)}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-user-ticket", Method: http.MethodPost, Path: Prefix + "/users/ticket", Tags: tags, DefaultStatus: http.StatusOK,
		Summary: "A single-use token with which the app in another user account of this device enrols"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body UserTicket }, error) {
			id, err := need(ctx)
			if err != nil {
				return nil, err
			}
			e, err := d.Devices.CreateUserTicket(ctx, id)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error403Forbidden("only the account the device was set up in can add accounts")
			}
			if err != nil {
				return nil, err
			}
			return &struct{ Body UserTicket }{UserTicket{Token: e.Token, ExpiresAt: e.ExpiresAt}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-checkin", Method: http.MethodPost, Path: Prefix + "/checkin", Tags: tags, Summary: "Report status; learn about commands, bundle revision and version compatibility"},
		func(ctx context.Context, in *struct{ Body Checkin }) (*struct{ Body CheckinResult }, error) {
			id, err := need(ctx)
			if err != nil {
				return nil, err
			}
			var prevTier string
			_ = d.DB.QueryRowContext(ctx, `SELECT control_tier FROM device WHERE id = ?`, id).Scan(&prevTier)
			before, err := d.Devices.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			n, gone, err := d.Devices.Checkin(ctx, id, in.Body.Status)
			if err != nil {
				return nil, err
			}
			for _, account := range gone {
				audit(ctx, d, id, "device.user_removed", map[string]any{"user": deviceName(ctx, d.DB, account)})
				if err := forget(ctx, d, account, "account_removed"); err != nil {
					return nil, err
				}
			}
			if devices.TierDropped(prevTier, in.Body.ControlTier) {
				audit(ctx, d, id, "device.tier_dropped", map[string]string{"from": prevTier, "to": in.Body.ControlTier})
				d.Tell(notify.Message{Event: "device.tier_drop", DeviceID: id, Urgency: "high", Args: notify.Args{"device": deviceName(ctx, d.DB, id), "from": notify.Word("tier." + prevTier), "to": notify.Word("tier." + in.Body.ControlTier)}, URL: "/devices?open=device:" + id})
			}
			tellNews(ctx, d, before, in.Body.Status)
			out := CheckinResult{Pending: n, Handshake: version.Check(in.Body.AgentVersion, in.Body.MinServer), Wake: d.Wake.Offer(ctx, id)}
			if err := d.DB.QueryRowContext(ctx, `SELECT revision FROM rules_revision WHERE id = 1`).Scan(&out.Revision); err != nil {
				return nil, err
			}
			return &struct{ Body CheckinResult }{out}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "device-bundle", Method: http.MethodGet, Path: Prefix + "/bundle", Tags: tags, Summary: "The resolved policy bundle (version 2) for this device"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body policy.Bundle }, error) {
			id, err := need(ctx)
			if err != nil {
				return nil, err
			}
			bi, err := v1.LoadBundleInput(ctx, d.DB, d.Sealer, id, d.Now())
			if err != nil {
				return nil, err
			}
			bi.AllowUntrusted = d.Cfg.Security.AllowUntrustedCerts
			b, err := policy.BuildBundle(d.Spec, d.Matrix, bi)
			if err != nil {
				return nil, err
			}
			d.Devices.RulesFetched(ctx, id, b.Revision)
			return &struct{ Body policy.Bundle }{b}, nil
		})

	registerEvents(api, d, tags)
	registerFiles(api, d, tags)
	registerAgent(api, d, tags)
	registerMedia(api, d, tags)
	registerInstalls(api, d, tags)
	registerBackups(api, d, tags)

	huma.Register(api, huma.Operation{OperationID: "device-commands", Method: http.MethodGet, Path: Prefix + "/commands", Tags: tags, Summary: "Commands waiting for this device"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []devices.Command }, error) {
			id, err := need(ctx)
			if err != nil {
				return nil, err
			}
			list, err := d.Devices.Commands(ctx, id, true, 50)
			slices.Reverse(list) // oldest first: a pause and its end must run in that order
			for _, c := range list {
				_ = d.Devices.MarkDelivered(ctx, c.ID)
			}
			return &struct{ Body []devices.Command }{list}, err
		})
	huma.Register(api, huma.Operation{OperationID: "device-command-result", Method: http.MethodPost, Path: Prefix + "/commands/{id}/result", Tags: tags, Summary: "Report a command's outcome"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body CommandResult
		}) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			unlock, err := finishBackup(ctx, d, dev, in.ID, &in.Body)
			if err != nil {
				return nil, err
			}
			defer unlock()
			cmd, err := d.Devices.Ack(ctx, dev, in.ID, in.Body.OK, in.Body.Result)
			if errors.Is(err, devices.ErrNotFound) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, err
			}
			if in.Body.OK && devices.RemovesDevice(cmd.Kind) {
				// Offboard and erase end the enrolment: revoke, then forget.
				end := forget
				if cmd.KeepsRecord() {
					end = release
				}
				if err := end(ctx, d, dev, cmd.Kind); err != nil {
					return nil, err
				}
			}
			if err := finishTransfer(ctx, d, cmd, in.Body.OK, in.Body.Result); err != nil {
				return nil, err
			}
			details := map[string]any{"command": in.ID, "kind": cmd.Kind, "ok": in.Body.OK}
			if what := d.SoftwareOf(ctx, cmd.Kind, cmd.Payload); what != "" {
				var r struct{ Message, Error string }
				_ = json.Unmarshal(in.Body.Result, &r)
				details["software"], details["message"] = what, orDefault(r.Error, r.Message)
			}
			audit(ctx, d, dev, "device.command_result", details)
			if d.Hub != nil {
				d.Hub.EventDevice("command.updated", map[string]string{"id": cmd.ID, "deviceId": dev, "status": cmd.Status}, dev)
			}
			return nil, nil
		})
}

// tellNews tells parents once about each new thing that keeps a device's app from doing its work:
// an update that can't be installed from here, and another app that manages devices.
func tellNews(ctx context.Context, d *Deps, before *devices.Device, now devices.Status) {
	say := func(event string, args notify.Args) {
		args["device"] = deviceName(ctx, d.DB, before.ID)
		d.Tell(notify.Message{Event: event, DeviceID: before.ID, Args: args, URL: "/devices?open=device:" + before.ID})
	}
	if p := now.Problem; p != nil && (before.Problem == nil || before.Problem.Version != p.Version || before.Problem.Reason != p.Reason) {
		audit(ctx, d, before.ID, "device.update_blocked", p)
		say("device.update_blocked", notify.Args{"version": p.Version, "why": notify.Word("update." + p.Reason)})
	}
	for _, o := range now.OtherAgents {
		if slices.ContainsFunc(before.OtherAgents, func(b devices.OtherAgent) bool { return b.Package == o.Package && b.Off == o.Off }) {
			continue
		}
		audit(ctx, d, before.ID, "device.other_agent", o)
		event := "device.other_agent"
		if o.Off {
			event = "device.other_agent_off"
		}
		say(event, notify.Args{"app": orDefault(o.Label, o.Package)})
	}
}

// letGo ends what the apps of devices may do here, and the connections they have open.
func letGo(ctx context.Context, d *Deps, why string, devs ...string) error {
	for _, id := range devs {
		if err := d.CA.Revoke(ctx, d.DB, id, why, d.Now()); err != nil {
			return err
		}
		d.Logs.Forget(id)
		if d.Hub != nil {
			d.Hub.Drop(id)
		}
	}
	return nil
}

// release lets go of the app on a device that is to be set up again: it can't sign in any more,
// but the device keeps its settings and history. The user accounts on it must go for that, and
// leave their history to it.
func release(ctx context.Context, d *Deps, dev, why string) error {
	accounts, err := d.Devices.Release(ctx, dev)
	if err != nil {
		return err
	}
	if err := letGo(ctx, d, why, append(accounts, dev)...); err != nil {
		return err
	}
	for _, id := range accounts {
		if _, err := entity.Delete(ctx, d.DB, "device", id); err != nil {
			return err
		}
	}
	d.Changed(ctx, "device", dev)
	return nil
}

// forget revokes a device's certificate and removes it, with the user accounts on it.
func forget(ctx context.Context, d *Deps, dev, why string) error {
	accounts, err := d.Devices.UserDevices(ctx, dev)
	if err != nil {
		return err
	}
	if err := letGo(ctx, d, why, append(accounts, dev)...); err != nil {
		return err
	}
	for _, id := range append(accounts, dev) {
		if _, err := entity.Delete(ctx, d.DB, "device", id); err != nil {
			return err
		}
	}
	d.Changed(ctx, "device", dev)
	return nil
}

func deviceName(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) any {
	var name string
	_ = db.QueryRowContext(ctx, `SELECT name FROM device WHERE id = ?`, id).Scan(&name)
	return notify.NameOr(name, "a_device")
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func need(ctx context.Context) (string, error) {
	if id := FromContext(ctx); id != "" {
		return id, nil
	}
	return "", huma.Error401Unauthorized("device token required")
}

func audit(ctx context.Context, d *Deps, deviceID, action string, details any) {
	b, _ := json.Marshal(details)
	if details == nil {
		b = []byte("{}")
	}
	_, _ = d.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json, at) VALUES (?, 'device', ?, ?, ?, ?, ?)`,
		ids.New(), deviceID, action, "device/"+deviceID, string(b), entity.Timestamp(d.Now()))
}
