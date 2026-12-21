package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
)

const demoPassword = "demo-demo-demo"

// demoCmd fills an empty data directory with made-up data to look around in.
func demoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Fill an empty data directory with sample data (use a separate --data-dir)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := openForCLI(cmd)
			if err != nil {
				return err
			}
			defer a.Close()
			ctx := cmd.Context()
			var n int
			if err := a.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM user) + (SELECT count(*) FROM child) + (SELECT count(*) FROM device)`).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return errors.New("this data directory already has data; point --data-dir at an empty one")
			}
			if _, err := a.Auth.CreateBuiltinUser(ctx, "demo", "Demo parent", demoPassword, true); err != nil {
				return err
			}
			tx, err := a.DB.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			exec := func(q string, args ...any) {
				if err == nil {
					_, err = tx.ExecContext(ctx, q, args...)
				}
			}
			device, place := ids.New(), ids.New()
			exec(`INSERT INTO place (id, name, lat, lon) VALUES (?, 'School', 43.6629, -79.3957)`, place)
			exec(`INSERT INTO device (id, name, os, model, public_key, last_seen_at) VALUES (?, 'Kitchen tablet', 'android', 'Sample tablet', x'00', ?)`, device, entity.Timestamp(time.Now()))
			exec(`INSERT INTO device_assignment (device_id, login_mode) VALUES (?, 'ask')`, device)
			now, seq := time.Now().UTC(), 0
			for i, c := range []struct{ name, grade, color string }{{"Alex", "3", "#2f9e44"}, {"Sam", "6", "#1971c2"}} {
				child := ids.New()
				exec(`INSERT INTO child (id, name, grade, color) VALUES (?, ?, ?, ?)`, child, c.name, c.grade, c.color)
				exec(`INSERT INTO device_assignment_child (device_id, child_id) VALUES (?, ?)`, device, child)
				for back := range 7 {
					at := now.AddDate(0, 0, -back)
					day := at.Format(time.DateOnly)
					for j, app := range []string{"org.example.video", "org.example.draw", "org.example.blocks"} {
						exec(`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, ?, ?, ?)`, device, child, day, app, 600+300*((back+i+j)%4))
					}
					exec(`INSERT INTO dns_daily (device_id, child_id, day, domain, queries, blocked) VALUES (?, ?, ?, 'example.org', ?, 0)`, device, child, day, 20+back)
					for q := range 6 {
						seq++
						outcome, credit := "correct", 60
						if (q+back+i)%3 == 0 {
							outcome, credit = "wrong", 0
						}
						exec(`INSERT INTO question_attempt (id, child_id, device_id, device_seq, type, grade, seed, prompt, expected, given, outcome, credited_seconds, answered_at)
							VALUES (?, ?, ?, ?, 'math', ?, ?, '6 + 7', '13', '13', ?, ?, ?)`, ids.New(), child, device, seq, c.grade, seq, outcome, credit, entity.Timestamp(at))
					}
					seq++
					exec(`INSERT INTO time_ledger (id, child_id, device_id, kind, seconds, occurred_at, device_seq) VALUES (?, ?, ?, 'earned', 240, ?, ?)`, ids.New(), child, device, entity.Timestamp(at), seq)
				}
			}
			start := time.Now().UTC().Add(-2 * time.Hour)
			for i := range 12 {
				exec(`INSERT INTO location_point (id, device_id, lat, lon, accuracy_m, at) VALUES (?, ?, ?, ?, 20, ?)`,
					ids.New(), device, 43.6560+float64(i)*0.00063, -79.4040+float64(i)*0.00075, entity.Timestamp(start.Add(time.Duration(i)*5*time.Minute)))
			}
			exec(`INSERT INTO place_event (id, place_id, device_id, kind, at) VALUES (?, ?, ?, 'arrive', ?)`, ids.New(), place, device, entity.Timestamp(start.Add(time.Hour)))
			exec(`INSERT INTO time_request (id, child_id, device_id, minutes, reason) SELECT ?, id, ?, 20, 'Finishing a drawing' FROM child WHERE name = 'Alex'`, ids.New(), device)
			exec(`INSERT INTO app_request (id, child_id, device_id, package_name, label) SELECT ?, id, ?, 'org.example.chess', 'Chess' FROM child WHERE name = 'Sam'`, ids.New(), device)
			if err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			fmt.Printf("Sample data added. Run `themis serve` with the same --data-dir and sign in as demo / %s\n", demoPassword)
			return nil
		},
	}
}
