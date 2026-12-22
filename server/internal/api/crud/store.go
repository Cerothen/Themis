package crud

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/Cerothen/themis/server/internal/entity"
)

// List reads rows of table into []T with their child rows.
func List[T any](ctx context.Context, q entity.Querier, table, where string, args ...any) ([]T, error) {
	s := shapeOf(reflect.TypeFor[T]())
	query := "SELECT " + names(s.cols) + " FROM " + table
	if where != "" {
		query += " WHERE " + where
	}
	query += " ORDER BY " + orderBy(s)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := []T{}
	for rows.Next() {
		var item T
		dst, finish := scanTargets(reflect.ValueOf(&item).Elem(), s.cols)
		if err := rows.Scan(dst...); err != nil {
			rows.Close()
			return nil, err
		}
		if err := finish(); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := loadChildren(ctx, q, s, reflect.ValueOf(&out[i]).Elem()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func orderBy(s *shape) string {
	for _, c := range s.cols {
		if c.name == "name" {
			return "name COLLATE NOCASE, id"
		}
	}
	for _, c := range s.cols {
		if c.isID {
			return "id"
		}
	}
	return "rowid"
}

// Get reads one row by id; entity.ErrNotFound if missing.
func Get[T any](ctx context.Context, q entity.Querier, table, id string) (*T, error) {
	list, err := List[T](ctx, q, table, "id = ?", id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, entity.ErrNotFound
	}
	return &list[0], nil
}

func loadChildren(ctx context.Context, q entity.Querier, s *shape, v reflect.Value) error {
	if len(s.children) == 0 {
		return nil
	}
	id, err := field(v, "id", s.cols)
	if err != nil {
		return err
	}
	for _, c := range s.children {
		order := c.cols[0].name
		switch {
		case c.group != "" && c.order != "":
			order = c.group + ", " + c.order
		case c.order != "":
			order = c.order
		}
		rows, err := q.QueryContext(ctx, "SELECT "+names(c.cols)+" FROM "+c.table+" WHERE "+c.fk+" = ? ORDER BY "+order, id.Interface())
		if err != nil {
			return err
		}
		slice := reflect.MakeSlice(reflect.SliceOf(c.elem), 0, 4)
		for rows.Next() {
			e := reflect.New(c.elem).Elem()
			dst, finish := scanTargets(e, c.cols)
			if err := rows.Scan(dst...); err != nil {
				rows.Close()
				return err
			}
			if err := finish(); err != nil {
				rows.Close()
				return err
			}
			slice = reflect.Append(slice, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		v.FieldByIndex(c.index).Set(slice)
	}
	return nil
}

// Insert writes a new row and its children.
func Insert[T any](ctx context.Context, tx *sql.Tx, table string, item *T) error {
	s := shapeOf(reflect.TypeFor[T]())
	v := reflect.ValueOf(item).Elem()
	var cols []string
	var vals []any
	for _, c := range s.cols {
		if c.ro && !c.isID {
			continue
		}
		x, err := value(v, c)
		if err != nil {
			return err
		}
		cols, vals = append(cols, c.name), append(vals, x)
	}
	q := "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
	if _, err := tx.ExecContext(ctx, q, vals...); err != nil {
		return err
	}
	return writeChildren(ctx, tx, s, v)
}

// Update rewrites a row's writable columns and replaces its children.
func Update[T any](ctx context.Context, tx *sql.Tx, table, id string, item *T) error {
	s := shapeOf(reflect.TypeFor[T]())
	v := reflect.ValueOf(item).Elem()
	var sets []string
	var vals []any
	for _, c := range s.cols {
		if c.ro || c.create || c.isID {
			continue
		}
		x, err := value(v, c)
		if err != nil {
			return err
		}
		sets, vals = append(sets, c.name+" = ?"), append(vals, x)
	}
	res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+strings.Join(sets, ", ")+" WHERE id = ?", append(vals, id)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return entity.ErrNotFound
	}
	return writeChildren(ctx, tx, s, v)
}

func writeChildren(ctx context.Context, tx *sql.Tx, s *shape, v reflect.Value) error {
	if len(s.children) == 0 {
		return nil
	}
	idv, err := field(v, "id", s.cols)
	if err != nil {
		return err
	}
	id := idv.Interface()
	for _, c := range s.children {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+c.table+" WHERE "+c.fk+" = ?", id); err != nil {
			return err
		}
		list := v.FieldByIndex(c.index)
		counters := map[any]int{}
		for i := 0; i < list.Len(); i++ {
			e := list.Index(i)
			cols, vals := []string{c.fk}, []any{id}
			for _, col := range c.cols {
				if col.ro || col.name == c.fk {
					continue
				}
				x, err := value(e, col)
				if err != nil {
					return err
				}
				if col.name == c.order {
					var g any
					if c.group != "" {
						gv, err := field(e, c.group, c.cols)
						if err != nil {
							return err
						}
						g = gv.Interface()
					}
					x = counters[g]
					counters[g]++
					e.FieldByIndex(col.index).SetInt(int64(x.(int)))
				}
				cols, vals = append(cols, col.name), append(vals, x)
			}
			q := "INSERT INTO " + c.table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
			if _, err := tx.ExecContext(ctx, q, vals...); err != nil {
				return &RowError{Field: fmt.Sprintf("%s[%d]", c.json, i), Err: err}
			}
		}
	}
	return nil
}

// RowError is a list entry the database refused.
type RowError struct {
	Field string // JSON path, e.g. items[2]
	Err   error
}

func (e *RowError) Error() string { return e.Field + ": " + e.Err.Error() }
func (e *RowError) Unwrap() error { return e.Err }

// Patch sets a few scalar fields (by JSON name) on rows ids, for bulk edit.
// Only writable columns of T may be named.
func Patch[T any](ctx context.Context, tx *sql.Tx, table string, ids []string, fields map[string]any) error {
	s := shapeOf(reflect.TypeFor[T]())
	t := reflect.TypeFor[T]()
	var sets []string
	var vals []any
	for k, x := range fields {
		col, ok := columnByJSON(t, s, k)
		if !ok {
			return fmt.Errorf("%w: %s cannot be bulk edited", ErrBadField, k)
		}
		if b, isBool := x.(bool); isBool {
			x = b
		}
		sets, vals = append(sets, col+" = ?"), append(vals, x)
	}
	if len(sets) == 0 || len(ids) == 0 {
		return nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
	for _, id := range ids {
		vals = append(vals, id)
	}
	_, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+strings.Join(sets, ", ")+" WHERE id IN ("+ph+")", vals...)
	return err
}

// ErrBadField is wrapped when a bulk edit names an unknown or read-only field.
var ErrBadField = errors.New("bad field")

func columnByJSON(t reflect.Type, s *shape, name string) (string, bool) {
	for _, c := range s.cols {
		if c.ro || c.create || c.isID || c.js {
			continue
		}
		f := t.FieldByIndex(c.index)
		j, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if j == name && !strings.Contains(f.Tag.Get("readOnly"), "true") {
			return c.name, true
		}
	}
	return "", false
}
