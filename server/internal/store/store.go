// Package store opens the database, applies the schema and seeds what every
// installation needs: one Default Device Policy per OS, retention periods and
// the built-in games.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// OSes are the platforms that get a Default Device Policy.
var OSes = []string{"android", "ios", "windows", "macos"}

var osNames = map[string]string{"android": "Android", "ios": "iOS", "windows": "Windows", "macos": "macOS"}

// Open opens the database in dataDir, migrates it and seeds it.
func Open(ctx context.Context, dataDir string) (*sql.DB, error) {
	d, err := db.Open(dataDir)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, d); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := Seed(ctx, d); err != nil {
		d.Close()
		return nil, fmt.Errorf("seed: %w", err)
	}
	return d, nil
}

// DefaultSettings is the complete settings document of os's Default Device Policy.
func DefaultSettings(spec policyspec.Spec, os string) map[string]any {
	out := map[string]any{}
	for _, s := range spec.Settings {
		if v, ok := s.DefaultFor(os); ok {
			out[s.Key] = v
		}
	}
	return out
}

// Seed is idempotent: it creates missing defaults and brings existing
// Default Device Policies up to date with the registry (new keys get their
// default, removed keys go, values already set are kept).
func Seed(ctx context.Context, d *sql.DB) error {
	spec, err := policyspec.Load()
	if err != nil {
		return err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, os := range OSes {
		if err := seedDefaultPolicy(ctx, tx, spec, os); err != nil {
			return fmt.Errorf("default policy %s: %w", os, err)
		}
	}
	if err := entity.SeedRetention(ctx, tx); err != nil {
		return err
	}
	for _, g := range spec.Games {
		if _, err := tx.ExecContext(ctx, `INSERT INTO game (id, name, type, key, category, grade_min, grade_max, free_skips)
			VALUES (?, ?, 'builtin', ?, ?, ?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET category = excluded.category, grade_min = excluded.grade_min, grade_max = excluded.grade_max`,
			ids.New(), g.Name, g.Key, g.Category, g.GradeMin, g.GradeMax, g.FreeSkips); err != nil {
			return fmt.Errorf("game %s: %w", g.Key, err)
		}
	}
	return tx.Commit()
}

func seedDefaultPolicy(ctx context.Context, tx *sql.Tx, spec policyspec.Spec, os string) error {
	want := DefaultSettings(spec, os)
	var id, raw string
	err := tx.QueryRowContext(ctx, `SELECT id, settings_json FROM policy WHERE is_default = 1 AND os = ?`, os).Scan(&id, &raw)
	if err == sql.ErrNoRows {
		b, _ := json.Marshal(want)
		_, err = tx.ExecContext(ctx, `INSERT INTO policy (id, name, note, kind, os, is_default, settings_json)
			VALUES (?, ?, ?, 'device', ?, 1, ?)`, ids.New(), "Default "+osNames[os]+" policy",
			"Applies last to every "+osNames[os]+" device. Every setting has a value here.", os, string(b))
		return err
	}
	if err != nil {
		return err
	}
	have := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &have); err != nil {
		return err
	}
	merged := map[string]any{}
	for k, v := range want {
		if hv, ok := have[k]; ok {
			v = hv
		}
		merged[k] = v
	}
	b, _ := json.Marshal(merged)
	if string(b) == strings.TrimSpace(raw) {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE policy SET settings_json = ? WHERE id = ?`, string(b), id)
	return err
}
