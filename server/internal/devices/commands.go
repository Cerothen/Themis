package devices

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Command is a queued instruction for a device.
type Command struct {
	ID          string          `json:"id"`
	DeviceID    string          `json:"deviceId"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload"`
	CreatedBy   string          `json:"createdBy"`
	CreatedAt   string          `json:"createdAt" format:"date-time"`
	DeliveredAt *string         `json:"deliveredAt,omitempty" format:"date-time"`
	AckedAt     *string         `json:"ackedAt,omitempty" format:"date-time"`
	Status      string          `json:"status" enum:"queued,delivered,done,failed,cancelled"`
	Result      json.RawMessage `json:"result"`
}

const cmdCols = `id, device_id, kind, payload_json, coalesce(created_by, ''), created_at, delivered_at, acked_at, status, result_json`

func scanCommand(r interface{ Scan(...any) error }) (Command, error) {
	var c Command
	var payload, result string
	var del, ack sql.NullString
	err := r.Scan(&c.ID, &c.DeviceID, &c.Kind, &payload, &c.CreatedBy, &c.CreatedAt, &del, &ack, &c.Status, &result)
	c.Payload, c.Result = json.RawMessage(payload), json.RawMessage(result)
	if del.Valid {
		c.DeliveredAt = &del.String
	}
	if ack.Valid {
		c.AckedAt = &ack.String
	}
	return c, err
}

// ErrExample is the answer to a command for the example device, which nobody would carry out.
var ErrExample = errors.New("example_device")

// Enqueue adds a command for a device. createdBy is empty when the server itself sends it.
func (s *Service) Enqueue(ctx context.Context, deviceID, kind string, payload json.RawMessage, createdBy string) (*Command, error) {
	if !slices.Contains(CommandKinds, kind) {
		return nil, fmt.Errorf("unknown command kind %q", kind)
	}
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	if !json.Valid(payload) {
		return nil, errors.New("payload must be JSON")
	}
	if dev, err := s.Get(ctx, deviceID); err != nil {
		return nil, err
	} else if dev.Example {
		return nil, ErrExample
	}
	id := ids.New()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO device_command (id, device_id, kind, payload_json, created_by) VALUES (?, ?, ?, ?, nullif(?, ''))`,
		id, deviceID, kind, string(payload), createdBy); err != nil {
		return nil, err
	}
	return s.Command(ctx, id)
}

// Command returns one command.
func (s *Service) Command(ctx context.Context, id string) (*Command, error) {
	c, err := scanCommand(s.DB.QueryRowContext(ctx, `SELECT `+cmdCols+` FROM device_command WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

// DeviceCommands lists the newest commands of a device and the user accounts on it.
func (s *Service) DeviceCommands(ctx context.Context, deviceID string, limit int) ([]Command, error) {
	return s.commands(ctx, `SELECT `+cmdCols+` FROM device_command WHERE device_id IN `+family+` ORDER BY id DESC LIMIT ?2`, deviceID, limit)
}

// Commands lists the commands for one agent, newest first.
func (s *Service) Commands(ctx context.Context, deviceID string, pendingOnly bool, limit int) ([]Command, error) {
	q := `SELECT ` + cmdCols + ` FROM device_command WHERE device_id = ?`
	if pendingOnly {
		q += ` AND status IN ('queued', 'delivered')`
	}
	q += ` ORDER BY id DESC LIMIT ?`
	return s.commands(ctx, q, deviceID, limit)
}

func (s *Service) commands(ctx context.Context, q string, args ...any) ([]Command, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Command{}
	for rows.Next() {
		c, err := scanCommand(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Redacted hides secrets in a command's payload from guardians (a pending screen lock password).
func Redacted(c Command) Command {
	if c.Kind != "set_lock_password" {
		return c
	}
	var p struct {
		Password *string `json:"password"`
	}
	if json.Unmarshal(c.Payload, &p) == nil && p.Password != nil {
		c.Payload = json.RawMessage(fmt.Sprintf(`{"remove":%t}`, *p.Password == ""))
	}
	return c
}

// MarkDelivered records that a command reached the device.
func (s *Service) MarkDelivered(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE device_command SET status = 'delivered', delivered_at = coalesce(delivered_at, ?) WHERE id = ? AND status = 'queued'`, ts(s.now()), id)
	return err
}

// Ack records the device's result for one of its commands.
func (s *Service) Ack(ctx context.Context, deviceID, id string, ok bool, result json.RawMessage) (*Command, error) {
	if len(result) == 0 {
		result = json.RawMessage(`{}`)
	}
	status := "done"
	if !ok {
		status = "failed"
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE device_command SET status = ?, acked_at = ?, result_json = ?, delivered_at = coalesce(delivered_at, ?)
		WHERE id = ? AND device_id = ? AND status IN ('queued', 'delivered')`, status, ts(s.now()), string(result), ts(s.now()), id, deviceID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	// A screen lock password lives only until the tablet answers.
	if _, err := s.DB.ExecContext(ctx, `UPDATE device_command SET payload_json = json_object('remove', json(CASE WHEN json_extract(payload_json, '$.password') = '' THEN 'true' ELSE 'false' END))
		WHERE id = ? AND kind = 'set_lock_password'`, id); err != nil {
		return nil, err
	}
	return s.Command(ctx, id)
}
