package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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
			// Empty in a server built without its games.
			var arithmetic string
			_ = a.DB.QueryRowContext(ctx, `SELECT coalesce(custom_game_id, '') FROM game WHERE key = 'arithmetic'`).Scan(&arithmetic)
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
			exec(`INSERT INTO setting (key, value_json) VALUES ('setup', '{"state":"done"}')`)
			device, place := ids.New(), ids.New()
			exec(`INSERT INTO place (id, name, lat, lon) VALUES (?, 'School', 43.6629, -79.3957)`, place)
			exec(`INSERT INTO device (id, name, os, model, public_key, last_seen_at) VALUES (?, 'Kitchen tablet', 'android', 'Sample tablet', x'00', ?)`, device, entity.Timestamp(time.Now()))
			exec(`INSERT INTO device_assignment (device_id, login_mode) VALUES (?, 'ask')`, device)
			exec(`INSERT INTO device_user (device_id, key, name, kind, managed) VALUES (?1, '0', '', 'main', 1), (?1, '10', 'Homework', 'user', 1), (?1, '11', '', 'user', 0)`, device)
			exec(`INSERT INTO device (id, name, os, model, public_key, last_seen_at, parent_id, user_key) VALUES (?, 'Kitchen tablet · Homework', 'android', 'Sample tablet', x'02', ?, ?, '10')`, ids.New(), entity.Timestamp(time.Now()), device)
			pc := ids.New()
			exec(`INSERT INTO device (id, name, os, model, public_key, last_seen_at) VALUES (?, 'Study computer', 'windows', 'Sample computer', x'01', ?)`, pc, entity.Timestamp(time.Now()))
			exec(`INSERT INTO device_assignment (device_id, login_mode) VALUES (?, 'ask')`, pc)
			exec(`INSERT INTO device_user (device_id, key, name, kind, managed, exempt) VALUES (?1, 'S-1-5-21-1-2-3-1001', 'Parent', 'admin', 1, 1), (?1, 'S-1-5-21-1-2-3-1002', 'Kids', 'user', 1, 0)`, pc)
			exec(`INSERT INTO app (package_name, label, is_system) VALUES ('org.example.home', 'Home screen', 1)`)
			exec(`INSERT INTO device_app (device_id, package_name, version, launchable) VALUES (?, 'org.example.home', '1.0', 0)`, device)
			now, seq := time.Now().UTC(), 0
			for i, c := range []struct {
				name, grade, color string
				asked              [6][2]string
			}{
				{"Alex", "3", "#2f9e44", [6][2]string{{"4 × 5 = ?", "20"}, {"190 + 169 + 160 = ?", "519"}, {"2 ÷ 2 = ?", "1"}, {"Half of 120 = ?", "60"}, {"924 − 143 = ?", "781"}, {"274 + 1 − 68 = ?", "207"}}},
				{"Sam", "6", "#1971c2", [6][2]string{{"8 × 11 = ?", "88"}, {"(8 + 12) × 7 = ?", "140"}, {"10% of 160 = ?", "16"}, {"72 ÷ 8 = ?", "9"}, {"36 ÷ 3 + 8 = ?", "20"}, {"9 × 20 = ?", "180"}}},
			} {
				child := ids.New()
				exec(`INSERT INTO child (id, name, grade, color) VALUES (?, ?, ?, ?)`, child, c.name, c.grade, c.color)
				exec(`INSERT INTO device_assignment_child (device_id, child_id) VALUES (?, ?)`, device, child)
				for back := range 7 {
					at := now.AddDate(0, 0, -back)
					day := at.Format(time.DateOnly)
					for j, app := range []string{"org.example.video", "org.example.draw", "org.example.blocks"} {
						exec(`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, ?, ?, ?)`, device, child, day, app, 600+300*((back+i+j)%4))
					}
					exec(`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, ?, 'org.example.home', ?)`, device, child, day, 120+60*(back%3))
					// The last three hours, with short looks at the home screen and a break.
					from := at.Add(-3 * time.Hour).Truncate(time.Minute)
					for j, s := range []struct {
						app     string
						seconds int
						counted bool
						pause   int
					}{
						{"org.example.home", 25, false, 0}, {"org.example.video", 1510, true, 4}, {"org.example.home", 12, false, 0}, {"org.example.draw", 640, true, 2},
						{"org.example.video", 95, true, 0}, {"org.example.home", 8, false, 0}, {"org.example.blocks", 1330, true, 2400}, {"org.example.home", 15, false, 0},
						{"org.example.blocks", 720, true, 0}, {"org.example.blocks", 260, false, 6}, {"org.example.draw", 410, false, 0},
					} {
						to := from.Add(time.Duration(s.seconds+7*((back+i+j)%5)) * time.Second)
						exec(`INSERT INTO app_time (device_id, child_id, package_name, started_at, ended_at, counted) VALUES (?, ?, ?, ?, ?, ?)`, device, child, s.app, entity.Timestamp(from), entity.Timestamp(to), s.counted)
						from = to.Add(time.Duration(s.pause) * time.Second)
					}
					// The rules of that time: a window over another one, and a policy that a trigger brought.
					begin := at.Add(-3 * time.Hour).Truncate(time.Minute)
					rule := func(kind, ref, name string, place int, triggers any, mode string, from, to time.Duration) {
						exec(`INSERT INTO rule_time (device_id, child_id, kind, ref, name, position, triggers_json, mode, started_at, ended_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
							device, child, kind, ref, name, place, triggers, mode, entity.Timestamp(begin.Add(from)), entity.Timestamp(begin.Add(to)))
					}
					const m = time.Minute
					rule("policy", "demo-kids", "Kids", 1, nil, "", -4*time.Hour, 5*time.Hour)
					rule("policy", "demo-car", "In the car", 0, `[{"kind":"bluetooth_connected","name":"Car"}]`, "", 95*m, 140*m)
					rule("window", "outside/"+day, "", 0, nil, "no_access", -4*time.Hour, -40*m)
					rule("window", "demo-week/0/"+day, "Weekdays", 0, nil, "time_limited", -40*m, 30*m)
					rule("window", "demo-homework/0/"+day, "Homework", 0, nil, "time_limited", 30*m, 60*m)
					rule("window", "demo-week/0/"+day, "Weekdays", 0, nil, "time_limited", 60*m, 95*m)
					rule("window", "demo-trips/0/"+day, "Trips", 0, nil, "unlimited", 95*m, 140*m)
					rule("window", "demo-week/0/"+day, "Weekdays", 0, nil, "time_limited", 140*m, 170*m)
					exec(`INSERT INTO dns_daily (device_id, child_id, day, domain, queries, blocked) VALUES (?, ?, ?, 'example.org', ?, 0)`, device, child, day, 20+back)
					for q := range 6 {
						outcome, credit := "correct", 60
						if (q+back+i)%3 == 0 {
							outcome, credit = "wrong", 0
						}
						if arithmetic == "" {
							continue
						}
						// What the arithmetic game asks for these seeds at this grade.
						task := c.asked[q]
						given := task[1]
						if outcome == "wrong" {
							given += "0"
						}
						state, _ := json.Marshal(map[string]string{"prompt": task[0], "answer": task[1], "given": given, "state": given})
						exec(`INSERT INTO custom_game_session (id, child_id, device_id, game_id, version, package_hash, grade, seed, settings_json, replay_state_json, passed, awarded_seconds, played_at, received_at)
							SELECT ?, ?, ?, game_id, version, package_hash, ?, ?, '{}', ?, ?, ?, ?, ? FROM custom_game_version WHERE game_id = ?`,
							ids.New(), child, device, "G"+c.grade, strconv.Itoa([]int{2, 3, 5, 6, 8, 9}[q]), string(state), outcome == "correct", credit, entity.Timestamp(at.Add(-time.Duration(q)*time.Minute)), entity.Timestamp(at), arithmetic)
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
