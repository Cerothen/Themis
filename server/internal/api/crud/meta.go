package crud

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// Struct tags understood here:
//
//	db:"col"          a column, read and written
//	db:"col,ro"       read only (the server sets it)
//	db:"col,create"   written on create only (e.g. os, created_at)
//	db:"col,json"     a JSON text column decoded into the field
//	db:"-"            not a column
//	child:"table,fk"  a slice of rows in a link table owned through fk,
//	                  replaced whole on save; options after fk:
//	                  order=position (numbered on save), group=kind (numbered per group)
type column struct {
	index          []int
	name           string
	ro, create, js bool
	isID           bool
}

type childDef struct {
	index     []int
	table, fk string
	json      string // name of the list in the API
	order     string
	group     string
	elem      reflect.Type
	cols      []column
}

type shape struct {
	cols     []column
	children []childDef
	usedBy   []int // index of a UsedBy field, if any
}

var shapes sync.Map

func shapeOf(t reflect.Type) *shape {
	if s, ok := shapes.Load(t); ok {
		return s.(*shape)
	}
	s := &shape{}
	walk(t, nil, s)
	shapes.Store(t, s)
	return s
}

func walk(t reflect.Type, prefix []int, s *shape) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		idx := append(append([]int{}, prefix...), i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct && f.Tag.Get("db") == "" {
			walk(f.Type, idx, s)
			continue
		}
		if f.Name == "UsedBy" {
			s.usedBy = idx
			continue
		}
		if c := f.Tag.Get("child"); c != "" {
			parts := strings.Split(c, ",")
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			cd := childDef{index: idx, table: parts[0], fk: parts[1], json: name, elem: f.Type.Elem()}
			for _, o := range parts[2:] {
				k, v, _ := strings.Cut(o, "=")
				switch k {
				case "order":
					cd.order = v
				case "group":
					cd.group = v
				}
			}
			cs := &shape{}
			walk(cd.elem, nil, cs)
			cd.cols = cs.cols
			s.children = append(s.children, cd)
			continue
		}
		if col, ok := parseColumn(f, idx); ok {
			s.cols = append(s.cols, col)
		}
	}
}

func parseColumn(f reflect.StructField, idx []int) (column, bool) {
	tag := f.Tag.Get("db")
	if tag == "" || tag == "-" {
		return column{}, false
	}
	parts := strings.Split(tag, ",")
	c := column{index: idx, name: parts[0], isID: parts[0] == "id"}
	for _, o := range parts[1:] {
		switch o {
		case "ro":
			c.ro = true
		case "create":
			c.create = true
		case "json":
			c.js = true
		}
	}
	return c, true
}

func names(cols []column) string {
	n := make([]string, len(cols))
	for i, c := range cols {
		n[i] = c.name
	}
	return strings.Join(n, ", ")
}

// scanTargets returns Scan destinations for cols in v, plus a finisher that
// decodes JSON columns.
func scanTargets(v reflect.Value, cols []column) ([]any, func() error) {
	dst := make([]any, len(cols))
	var post []func() error
	for i, c := range cols {
		f := v.FieldByIndex(c.index)
		if c.js {
			var raw sql.NullString
			dst[i] = &raw
			post = append(post, func() error {
				if !raw.Valid || raw.String == "" {
					return nil
				}
				return json.Unmarshal([]byte(raw.String), f.Addr().Interface())
			})
			continue
		}
		dst[i] = f.Addr().Interface()
	}
	return dst, func() error {
		for _, p := range post {
			if err := p(); err != nil {
				return err
			}
		}
		return nil
	}
}

func value(v reflect.Value, c column) (any, error) {
	f := v.FieldByIndex(c.index)
	if c.js {
		if f.Kind() == reflect.Map && f.IsNil() {
			return "{}", nil
		}
		if f.Kind() == reflect.Slice && f.IsNil() {
			return "[]", nil
		}
		b, err := json.Marshal(f.Interface())
		return string(b), err
	}
	if f.Kind() == reflect.Pointer && f.IsNil() {
		return nil, nil
	}
	return f.Interface(), nil
}

func field(v reflect.Value, name string, cols []column) (reflect.Value, error) {
	for _, c := range cols {
		if c.name == name {
			return v.FieldByIndex(c.index), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("crud: no column %q", name)
}
