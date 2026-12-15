package devices

import (
	"context"
	"database/sql"
	"time"
)

// Location is the latest position a device reported. Tablets send one whenever the system
// already has a new fix (passive updates) or when asked with the locate command; they never
// keep GPS on for it.
type Location struct {
	Lat       float64  `json:"lat" minimum:"-90" maximum:"90"`
	Lon       float64  `json:"lon" minimum:"-180" maximum:"180"`
	AccuracyM *float64 `json:"accuracyM,omitempty" required:"false" minimum:"0" doc:"Radius in metres, 68% confidence"`
	Provider  string   `json:"provider,omitempty" required:"false" maxLength:"32" doc:"gps, network, fused or passive"`
	At        string   `json:"at" format:"date-time" doc:"When the fix was taken"`
}

// SetLocation stores a device's newest location. An older fix than the stored one is ignored.
func (s *Service) SetLocation(ctx context.Context, deviceID string, l Location) (bool, error) {
	at, err := time.Parse(time.RFC3339, l.At)
	if err != nil {
		return false, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO device_location (device_id, lat, lon, accuracy_m, provider, located_at, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET lat = excluded.lat, lon = excluded.lon, accuracy_m = excluded.accuracy_m,
		provider = excluded.provider, located_at = excluded.located_at, received_at = excluded.received_at
		WHERE excluded.located_at >= device_location.located_at`,
		deviceID, l.Lat, l.Lon, l.AccuracyM, l.Provider, ts(at), ts(s.now()))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func scanLocation(lat, lon, acc sql.NullFloat64, provider, at sql.NullString) *Location {
	if !lat.Valid || !lon.Valid || !at.Valid {
		return nil
	}
	l := &Location{Lat: lat.Float64, Lon: lon.Float64, Provider: provider.String, At: at.String}
	if acc.Valid {
		l.AccuracyM = &acc.Float64
	}
	return l
}
