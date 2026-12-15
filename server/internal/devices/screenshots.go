package devices

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Screenshot is one captured screen. The image lives in <dataDir>/media/screenshots/<id>.
type Screenshot struct {
	ID          string `json:"id"`
	DeviceID    string `json:"deviceId"`
	CommandID   string `json:"commandId,omitempty"`
	RequestedBy string `json:"requestedBy,omitempty"`
	TakenAt     string `json:"takenAt" format:"date-time"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
}

// Retention is how long screenshots are kept.
const Retention = 30 * 24 * time.Hour

// MaxScreenshotSize bounds one upload.
const MaxScreenshotSize = 8 << 20

func shotPath(dataDir, id string) string { return filepath.Join(dataDir, "media", "screenshots", id) }

// SaveScreenshot stores an image a device uploaded. commandID ties it to the request.
func (s *Service) SaveScreenshot(ctx context.Context, dataDir, deviceID, commandID, contentType string, img []byte) (*Screenshot, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "media", "screenshots"), 0o700); err != nil {
		return nil, err
	}
	sh := &Screenshot{ID: ids.New(), DeviceID: deviceID, CommandID: commandID, TakenAt: ts(s.now()), ContentType: contentType, Size: len(img)}
	// Only a command for this device links the shot; anything else is stored unlinked.
	var by sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT created_by FROM device_command WHERE id = ? AND device_id = ?`, commandID, deviceID).Scan(&by)
	if errors.Is(err, sql.ErrNoRows) {
		sh.CommandID = ""
	} else if err != nil {
		return nil, err
	}
	sh.RequestedBy = by.String
	if err := os.WriteFile(shotPath(dataDir, sh.ID), img, 0o600); err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO screenshot (id, device_id, command_id, requested_by, taken_at, content_type, size) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sh.ID, deviceID, nullStr(sh.CommandID), nullStr(sh.RequestedBy), sh.TakenAt, contentType, len(img))
	if err != nil {
		os.Remove(shotPath(dataDir, sh.ID))
		return nil, err
	}
	return sh, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Screenshots lists the newest screenshots, of one device when deviceID is set.
func (s *Service) Screenshots(ctx context.Context, deviceID string, limit int) ([]Screenshot, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, device_id, coalesce(command_id, ''), coalesce(requested_by, ''), taken_at, content_type, size
		FROM screenshot WHERE ? = '' OR device_id = ? ORDER BY taken_at DESC LIMIT ?`, deviceID, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Screenshot{}
	for rows.Next() {
		var sh Screenshot
		if err := rows.Scan(&sh.ID, &sh.DeviceID, &sh.CommandID, &sh.RequestedBy, &sh.TakenAt, &sh.ContentType, &sh.Size); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// ScreenshotImage returns a screenshot's metadata and bytes.
func (s *Service) ScreenshotImage(ctx context.Context, dataDir, id string) (*Screenshot, []byte, error) {
	var sh Screenshot
	err := s.DB.QueryRowContext(ctx, `SELECT id, device_id, taken_at, content_type, size FROM screenshot WHERE id = ?`, id).
		Scan(&sh.ID, &sh.DeviceID, &sh.TakenAt, &sh.ContentType, &sh.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	b, err := os.ReadFile(shotPath(dataDir, id))
	return &sh, b, err
}

// PruneScreenshots deletes screenshots older than the retention period, rows and files.
func (s *Service) PruneScreenshots(ctx context.Context, dataDir string) (int, error) {
	cutoff := ts(s.now().Add(-Retention))
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM screenshot WHERE taken_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	var old []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			old = append(old, id)
		}
	}
	rows.Close()
	for _, id := range old {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM screenshot WHERE id = ?`, id); err != nil {
			return 0, err
		}
		os.Remove(shotPath(dataDir, id))
	}
	// Files whose row went with a removed device.
	entries, _ := os.ReadDir(filepath.Join(dataDir, "media", "screenshots"))
	for _, e := range entries {
		var one int
		if err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM screenshot WHERE id = ?`, e.Name()).Scan(&one); errors.Is(err, sql.ErrNoRows) {
			os.Remove(shotPath(dataDir, e.Name()))
		}
	}
	return len(old), nil
}
