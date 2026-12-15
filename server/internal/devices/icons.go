package devices

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
)

// MaxIconSize is the largest app icon a device may upload.
const MaxIconSize = 64 << 10

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// MissingIcons lists the launchable apps on a device that have no icon yet.
func (s *Service) MissingIcons(ctx context.Context, deviceID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.package_name FROM device_app d LEFT JOIN app_icon i ON i.package_name = d.package_name
		WHERE d.device_id = ? AND d.launchable = 1 AND i.package_name IS NULL ORDER BY d.package_name`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetIcon stores an app's icon. The device must have the app installed.
func (s *Service) SetIcon(ctx context.Context, deviceID, pkg string, png []byte) error {
	if !bytes.HasPrefix(png, pngMagic) {
		return errors.New("icon must be a PNG")
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO app_icon (package_name, png, updated_at)
		SELECT ?, ?, ? WHERE EXISTS (SELECT 1 FROM device_app WHERE device_id = ? AND package_name = ?)
		ON CONFLICT (package_name) DO UPDATE SET png = excluded.png, updated_at = excluded.updated_at`,
		pkg, png, ts(s.now()), deviceID, pkg)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Icon returns an app's icon as PNG.
func (s *Service) Icon(ctx context.Context, pkg string) ([]byte, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, `SELECT png FROM app_icon WHERE package_name = ?`, pkg).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}
