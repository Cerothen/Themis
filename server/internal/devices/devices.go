// Package devices handles enrollment, device authentication, check-ins and
// the per-device command queue.
package devices

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Durations used by the protocol.
const (
	EnrollmentTTL = 30 * time.Minute
	ChallengeTTL  = 2 * time.Minute
	TokenTTL      = time.Hour
	// Check-in cadence the device must keep (docs/spec/rules-and-time.md).
)

// Command kinds a guardian can queue.
var CommandKinds = []string{"lock", "sync", "pause_restrictions", "resume_restrictions", "screenshot", "start_live_share", "stop_live_share", "start_logs", "suspend_app", "unsuspend_app", "uninstall_app", "update_app", "rotate_pin", "unlock_screen", "offboard", "wipe", "answer_time_request", "set_lock_password", "adjust_time", "ring", "stop_ring", "set_volume", "find_nearby", "locate", "message", "allow_install", "create_user", "remove_user", "switch_user", "file_list", "file_get", "file_put", "file_delete", "file_mkdir",
	"install_app", "backup_app", "package_list", "package_search", "package_update", "package_uninstall", "install_manager", "start_terminal"}

// Errors returned to callers.
var (
	ErrInvalidToken = errors.New("invalid or expired token")
	ErrBadSignature = errors.New("signature check failed")
	ErrNotFound     = errors.New("not found")
)

// Service is the device store.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func ptr[T any](v T) *T { return &v }

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func randomToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(tok))
	return tok, sum[:]
}

func hashToken(tok string) []byte { s := sha256.Sum256([]byte(tok)); return s[:] }

// Enrollment is a newly created enrollment token. Token is shown once.
type Enrollment struct {
	ID        string          `json:"id"`
	Token     string          `json:"token"`
	ExpiresAt time.Time       `json:"expiresAt"`
	Preset    json.RawMessage `json:"preset"`
}

// CreateEnrollment issues a single-use token. preset is stored and handed to
// the device at enrollment (e.g. child assignment, control type).
// again is the device the ticket sets up again, or empty for a new one.
func (s *Service) CreateEnrollment(ctx context.Context, createdBy, os, again string, preset json.RawMessage) (*Enrollment, error) {
	if len(preset) == 0 {
		preset = json.RawMessage(`{}`)
	}
	tok, hash := randomToken()
	e := &Enrollment{ID: ids.New(), Token: tok, ExpiresAt: s.now().Add(EnrollmentTTL), Preset: preset}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO enrollment_token (id, token_hash, os, created_by, expires_at, preset_json, again_id) VALUES (?, ?, ?, nullif(?, ''), ?, ?, nullif(?, ''))`,
		e.ID, hash, os, createdBy, ts(e.ExpiresAt), string(preset), again)
	return e, err
}

// DeviceInfo is what a device reports about itself.
type DeviceInfo struct {
	Name         string `json:"name,omitempty" maxLength:"100"`
	OS           string `json:"os,omitempty" enum:"android,ios,windows,macos"`
	Model        string `json:"model,omitempty" maxLength:"100"`
	Manufacturer string `json:"manufacturer,omitempty" maxLength:"100"`
	OSVersion    string `json:"osVersion,omitempty" maxLength:"50"`
	SDK          int    `json:"sdk,omitempty" doc:"Android API level"`
	AgentVersion string `json:"agentVersion,omitempty" maxLength:"50"`
	UserKey      string `json:"userKey,omitempty" maxLength:"100" doc:"With a ticket from POST /users/ticket: the account the app runs in"`
	UserName     string `json:"userName,omitempty" maxLength:"100"`
}

// linkGroups links a new device to the groups of the person who added it, so that they can see
// it. Administrators see every device and choose the groups themselves.
const linkGroups = `INSERT OR IGNORE INTO group_device (group_id, device_id) SELECT ug.group_id, ? FROM user_group ug JOIN user u ON u.id = ug.user_id WHERE u.is_admin = 0 AND u.id = `

// LinkGroups does that for a device that user let back in.
func LinkGroups(ctx context.Context, tx execer, device, user string) error {
	_, err := tx.ExecContext(ctx, linkGroups+`?`, device, user)
	return err
}

// Enrolled is a device that was just set up.
type Enrolled struct {
	ID     string
	Preset json.RawMessage
	// Again: the device was known and keeps its record.
	Again bool
	// Gone are the devices of its user accounts from before, for the caller to remove.
	Gone []string
}

// Enroll consumes a token and registers a device with its P-256 public key
// (base64 DER SubjectPublicKeyInfo, as Android Keystore exports it).
func (s *Service) Enroll(ctx context.Context, token, publicKeyB64 string, info DeviceInfo) (*Enrolled, error) {
	der, err := base64.StdEncoding.DecodeString(publicKeyB64)
	if err != nil {
		return nil, fmt.Errorf("publicKey: %w", err)
	}
	if _, err := parseKey(der); err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var tokID, expires, preset, tokOS string
	var used, parent, again sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, expires_at, used_at, preset_json, os, parent_id, again_id FROM enrollment_token WHERE token_hash = ?`, hashToken(token)).
		Scan(&tokID, &expires, &used, &preset, &tokOS, &parent, &again)
	if errors.Is(err, sql.ErrNoRows) || used.Valid || expires < ts(s.now()) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	id := ids.New()
	if info.Name == "" {
		info.Name = info.Model
	}
	if info.OS == "" {
		info.OS = tokOS
	}
	if info.OS != tokOS {
		return nil, ErrInvalidToken
	}
	if again.Valid {
		gone, err := setUpAgain(ctx, tx, again.String, der, info, s.now())
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE enrollment_token SET used_at = ?, device_id = ? WHERE id = ?`, ts(s.now()), again.String, tokID); err != nil {
			return nil, err
		}
		return &Enrolled{ID: again.String, Preset: json.RawMessage(preset), Again: true, Gone: gone}, tx.Commit()
	}
	if parent.Valid {
		if info.UserKey == "" {
			return nil, errors.New("userKey is needed with this ticket")
		}
		if err := tx.QueryRowContext(ctx, `SELECT substr(name || ' · ' || ?, 1, 120) FROM device WHERE id = ?`, cmp.Or(info.UserName, info.UserKey), parent.String).Scan(&info.Name); err != nil {
			return nil, err
		}
		// The same account set up again replaces its earlier device.
		if _, err := tx.ExecContext(ctx, `DELETE FROM device WHERE parent_id = ? AND user_key = ?`, parent.String, info.UserKey); err != nil {
			return nil, err
		}
	} else {
		info.UserKey = ""
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO device (id, name, os, model, manufacturer, os_version, sdk, agent_version, public_key, preset_json, last_seen_at, parent_id, user_key)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, info.Name, info.OS, info.Model, info.Manufacturer, info.OSVersion, info.SDK, info.AgentVersion, der, preset, ts(s.now()), parent, info.UserKey); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE enrollment_token SET used_at = ?, device_id = ? WHERE id = ?`, ts(s.now()), id, tokID); err != nil {
		return nil, err
	}
	if parent.Valid {
		err = SyncUsers(ctx, tx, parent.String)
	} else {
		_, err = tx.ExecContext(ctx, linkGroups+`(SELECT created_by FROM enrollment_token WHERE id = ?)`, id, tokID)
	}
	if err != nil {
		return nil, err
	}
	return &Enrolled{ID: id, Preset: json.RawMessage(preset)}, tx.Commit()
}

func parseKey(der []byte) (*ecdsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("publicKey: %w", err)
	}
	ec, ok := k.(*ecdsa.PublicKey)
	if !ok || ec.Curve.Params().Name != "P-256" {
		return nil, errors.New("publicKey must be an EC P-256 key")
	}
	return ec, nil
}

// Challenge returns a nonce the device must sign.
func (s *Service) Challenge(ctx context.Context, deviceID string) (string, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM device WHERE id = ?`, deviceID).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", ErrNotFound
	}
	nonce, _ := randomToken()
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM device_challenge WHERE expires_at < ?`, ts(s.now()))
	_, err := s.DB.ExecContext(ctx, `INSERT INTO device_challenge (device_id, nonce, expires_at) VALUES (?, ?, ?)`,
		deviceID, nonce, ts(s.now().Add(ChallengeTTL)))
	return nonce, err
}

// IssueTokenForCert consumes a challenge nonce, checks it with verify (the
// certificate key's signature) and returns a short-lived bearer token.
func (s *Service) IssueTokenForCert(ctx context.Context, deviceID, nonce string, verify func(nonce string) error) (string, time.Time, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM device_challenge WHERE device_id = ? AND nonce = ? AND expires_at >= ?`, deviceID, nonce, ts(s.now()))
	if err != nil {
		return "", time.Time{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", time.Time{}, ErrInvalidToken
	}
	if err := verify(nonce); err != nil {
		return "", time.Time{}, ErrBadSignature
	}
	tok, hash := randomToken()
	exp := s.now().Add(TokenTTL)
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM device_token WHERE expires_at < ?`, ts(s.now()))
	_, err = s.DB.ExecContext(ctx, `INSERT INTO device_token (token_hash, device_id, expires_at) VALUES (?, ?, ?)`, hash, deviceID, ts(exp))
	return tok, exp, err
}

// Authenticate returns the device for a bearer token.
func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT device_id FROM device_token WHERE token_hash = ? AND expires_at >= ?`, hashToken(token), ts(s.now())).Scan(&id)
	if err != nil {
		return "", ErrInvalidToken
	}
	return id, nil
}

// Capability is one feature's availability on a device.
type Capability struct {
	Feature   string `json:"feature"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty" doc:"Why it isn't available, e.g. needs Device Owner or Android 11"`
}

// Status is what a device sends at check-in.
type Status struct {
	ControlTier  string         `json:"controlTier" enum:"notify,usage_access,accessibility,device_admin,device_owner"`
	Timezone     string         `json:"timezone,omitempty" doc:"IANA zone, e.g. America/Toronto"`
	Battery      *int           `json:"battery,omitempty" minimum:"0" maximum:"100"`
	AgentVersion string         `json:"agentVersion,omitempty"`
	OSVersion    string         `json:"osVersion,omitempty"`
	SDK          int            `json:"sdk,omitempty"`
	PhoneNumber  *string        `json:"phoneNumber,omitempty" maxLength:"40" doc:"The device's own number, when it has a SIM and the number is known; empty clears it"`
	Debug        bool           `json:"debug,omitempty" doc:"The app is a debug build"`
	Logs         bool           `json:"logs,omitempty" doc:"The app keeps a log that it can send (start_logs)"`
	SignedBy     string         `json:"signedBy,omitempty" maxLength:"64" doc:"Hex SHA-256 of the certificate the installed app is signed with"`
	WebEngine    int            `json:"webEngine,omitempty" minimum:"0" doc:"Chrome version (major) of the web view that runs games"`
	PackageName  string         `json:"packageName,omitempty" maxLength:"255" doc:"The app's id on Android, which each server chooses. The device only gets updates when this server gave it out"`
	Root         bool           `json:"root,omitempty" doc:"The app was given root access"`
	OtherAgents  []OtherAgent   `json:"otherAgents,omitempty" maxItems:"20" doc:"Other apps of this kind on the device"`
	Problem      *UpdateProblem `json:"updateProblem,omitempty" doc:"Why the newest app could not be installed; missing when nothing is wrong"`
	Capabilities []Capability   `json:"capabilities,omitempty"`
	PushApp      *PushApp       `json:"pushApp,omitempty" doc:"The app through which a push reaches the device"`
	Users        []ReportedUser `json:"users,omitempty" doc:"Every user account the app can see, from the account it was set up in"`
	NextCheckin  int            `json:"nextCheckinMinutes,omitempty" minimum:"0" maximum:"1440" doc:"Minutes until the device plans to check in again. A sleeping device waits longer each time"`
}

// OtherAgent is a second app that manages devices, such as another server's.
type OtherAgent struct {
	Package string `json:"package" minLength:"1" maxLength:"255"`
	Label   string `json:"label,omitempty" maxLength:"200"`
	Off     bool   `json:"off" doc:"The app on the device could switch it off"`
}

// UpdateProblem is why a device still runs an older app than this server offers.
type UpdateProblem struct {
	Version string `json:"version" maxLength:"50" doc:"The version it tried to install"`
	Reason  string `json:"reason" enum:"verification,tap,key,other" doc:"Why the normal way failed. verification: Android refuses apps whose developer it doesn't know; tap: Android wants a person to confirm on the device; key: the app is signed with a key the installed one doesn't accept, so the device must be set up again"`
	Adb     string `json:"adb,omitempty" enum:"old_android,not_paired,no_wifi,untrusted_wifi,failed" doc:"Why the device's own wireless debugging didn't help. old_android: it needs Android 11; not_paired: never trusted, or no longer; untrusted_wifi: not allowed in the Wi-Fi in use"`
	Message string `json:"message,omitempty" maxLength:"500" doc:"What Android said"`
}

// PushApp is what a device says about the app that receives its wake-ups.
type PushApp struct {
	Name    string `json:"name" maxLength:"200"`
	Limited bool   `json:"limited,omitempty" doc:"Android's battery saving may cut it off while the device sleeps"`
}

// Wakeups is how well waking a device works.
type Wakeups struct {
	SentAt   *string `json:"sentAt,omitempty" format:"date-time" doc:"The last wake-up"`
	Answered *bool   `json:"answered,omitempty" doc:"Whether the device got in touch after it; missing while the server waits"`
	Missed   int     `json:"missed" doc:"How many wake-ups in a row got no answer, each sent twice"`
	Error    string  `json:"error,omitempty" doc:"What the push service answered, if it refused the last one"`
	App      string  `json:"app,omitempty" doc:"The push app on the device"`
	Limited  bool    `json:"limited,omitempty" doc:"Android's battery saving may cut the push app off while the device sleeps"`
}

// tierRank orders control tiers from least to most control.
var tierRank = map[string]int{"notify": 0, "usage_access": 1, "accessibility": 2, "device_admin": 3, "device_owner": 4}

// TierDropped reports whether a device lost control, e.g. the child turned accessibility off.
func TierDropped(prev, next string) bool {
	p, ok1 := tierRank[prev]
	n, ok2 := tierRank[next]
	return ok1 && ok2 && n < p
}

// Checkin records status and returns the number of queued commands, and the devices of user
// accounts that no longer exist, for the caller to remove.
func (s *Service) Checkin(ctx context.Context, deviceID string, st Status) (int, []string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	// An unknown one would keep the rules from being worked out; the last good one stays.
	if _, err := time.LoadLocation(st.Timezone); err != nil {
		st.Timezone = ""
	}
	others, err := json.Marshal(append([]OtherAgent{}, st.OtherAgents...))
	if err != nil {
		return 0, nil, err
	}
	var problem *string
	if st.Problem != nil {
		b, err := json.Marshal(st.Problem)
		if err != nil {
			return 0, nil, err
		}
		problem = ptr(string(b))
	}
	var next *string
	if st.NextCheckin > 0 {
		at := ts(s.now().Add(time.Duration(st.NextCheckin) * time.Minute))
		next = &at
	}
	_, err = tx.ExecContext(ctx, `UPDATE device SET control_tier = coalesce(nullif(?, ''), control_tier), timezone = coalesce(nullif(?, ''), timezone),
		battery = ?, agent_version = coalesce(nullif(?, ''), agent_version), os_version = coalesce(nullif(?, ''), os_version),
		debug_build = ?, keeps_log = ?, signed_by = ?, web_engine = ?, sdk = CASE WHEN ? > 0 THEN ? ELSE sdk END, phone_number = coalesce(?, phone_number), last_seen_at = ?, next_checkin_at = ?,
		package_name = ?, root = ?, other_agents_json = ?, update_problem_json = ? WHERE id = ?`,
		st.ControlTier, st.Timezone, st.Battery, st.AgentVersion, st.OSVersion, st.Debug, st.Logs || st.Debug, st.SignedBy, st.WebEngine, st.SDK, st.SDK, st.PhoneNumber, ts(s.now()), next, st.PackageName, st.Root, string(others), problem, deviceID)
	if err != nil {
		return 0, nil, err
	}
	if p := st.PushApp; p != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE device_wake SET app = ?, app_limited = ? WHERE device_id = ?`, p.Name, p.Limited, deviceID); err != nil {
			return 0, nil, err
		}
	}
	if st.Capabilities != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM device_capability WHERE device_id = ?`, deviceID); err != nil {
			return 0, nil, err
		}
		for _, c := range st.Capabilities {
			if _, err := tx.ExecContext(ctx, `INSERT INTO device_capability (device_id, feature_id, available, reason) VALUES (?, ?, ?, ?)`,
				deviceID, c.Feature, c.Available, c.Reason); err != nil {
				return 0, nil, err
			}
		}
	}
	var gone []string
	if st.Users != nil {
		if gone, err = reportUsers(ctx, tx, deviceID, st.Users, s.now()); err != nil {
			return 0, nil, err
		}
	}
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM device_command WHERE device_id = ? AND status IN ('queued', 'delivered')`, deviceID).Scan(&pending); err != nil {
		return 0, nil, err
	}
	return pending, gone, tx.Commit()
}

// Touch updates last_seen_at (WebSocket traffic).
func (s *Service) Touch(ctx context.Context, deviceID string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE device SET last_seen_at = ? WHERE id = ?`, ts(s.now()), deviceID)
}

// RulesFetched records that a device fetched (or confirmed) its rules at revision rev.
func (s *Service) RulesFetched(ctx context.Context, deviceID string, rev int64) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE device SET last_rules_at = ?, rules_revision = ? WHERE id = ?`, ts(s.now()), rev, deviceID)
}

// Uploaded records that a device uploaded events.
func (s *Service) Uploaded(ctx context.Context, deviceID string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE device SET last_upload_at = ? WHERE id = ?`, ts(s.now()), deviceID)
}

// Device is the guardian-facing view of a device.
type Device struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	OS           string         `json:"os"`
	ParentID     string         `json:"parentId,omitempty" doc:"Set for a user account of another device"`
	Model        string         `json:"model"`
	Manufacturer string         `json:"manufacturer"`
	OSVersion    string         `json:"osVersion"`
	SDK          int            `json:"sdk"`
	AgentVersion string         `json:"agentVersion"`
	DebugBuild   bool           `json:"debugBuild" doc:"The app is a debug build"`
	KeepsLog     bool           `json:"keepsLog" doc:"The app keeps a log (GET /devices/{id}/logs); false for release builds from before they did"`
	SignedBy     string         `json:"signedBy,omitempty" doc:"Certificate (hex SHA-256) the installed app is signed with. It accepts updates signed with the same one, or with one that it vouches for: compare with GET /signing-key"`
	PackageName  string         `json:"packageName,omitempty" doc:"The app's id on Android. When GET /app-id doesn't list it, this server can't update the app: it comes from a store, or from before the server gave the app its own name"`
	Root         bool           `json:"root,omitempty" doc:"The app has root access, through which it can install its updates"`
	OtherAgents  []OtherAgent   `json:"otherAgents,omitempty" doc:"Other apps of this kind on the device, which work against this one"`
	Problem      *UpdateProblem `json:"updateProblem,omitempty" doc:"Why the device couldn't install the newest app"`
	ReleasedAt   *string        `json:"releasedAt,omitempty" format:"date-time" doc:"The app was let go to be set up again under this record (POST /enrollments with deviceId)"`
	WebEngine    int            `json:"webEngine,omitempty" doc:"Chrome version (major) of the web view that runs games. Games whose minChrome is higher aren't offered"`
	ControlTier  string         `json:"controlTier"`
	Timezone     string         `json:"timezone"`
	Battery      *int           `json:"battery,omitempty"`
	PhoneNumber  string         `json:"phoneNumber,omitempty" doc:"The device's own number, if known"`
	LastSeenAt   *string        `json:"lastSeenAt,omitempty" format:"date-time"`
	NextCheckin  *string        `json:"nextCheckinAt,omitempty" format:"date-time" doc:"When the device plans to check in again, unless it is woken or used before"`
	EnrolledAt   string         `json:"enrolledAt" format:"date-time"`
	LastRulesAt  *string        `json:"lastRulesAt,omitempty" format:"date-time" doc:"Last time the device fetched its rules"`
	RulesRev     *int64         `json:"rulesRevision,omitempty" doc:"Rules revision the device holds"`
	LastUploadAt *string        `json:"lastUploadAt,omitempty" format:"date-time" doc:"Last time the device uploaded time, usage or history"`
	SilentSince  *string        `json:"silentSince,omitempty" format:"date-time" doc:"Set when admins were told the tablet went quiet; cleared when it is heard from"`
	Location     *Location      `json:"location,omitempty" doc:"Latest location the tablet reported"`
	Online       bool           `json:"online" doc:"Has an open live connection right now"`
	Connection   string         `json:"connection" enum:"online,asleep,offline" doc:"online: live connection; asleep: no connection, but its next check-in is not long overdue (normal when the screen is off); offline: longer"`
	State        string         `json:"state" enum:"awake,waking,asleep,no_answer,quiet,missing,new,example" doc:"What to tell a person: awake: live connection; waking: a wake-up was sent and may still be answered; asleep: next check-in not long overdue; no_answer: asleep, and did not answer the last wake-up; quiet: overdue; missing: overdue and not heard from for a day; new: never heard from; example: made up by the setup, takes no commands"`
	Example      bool           `json:"example,omitempty" doc:"Made up by the setup to look around with. It takes no commands"`
	Wake         string         `json:"wake,omitempty" enum:"fcm,unifiedpush" doc:"How the server can wake it between check-ins, if at all"`
	Wakeups      *Wakeups       `json:"wakeups,omitempty" doc:"Whether it answers when it is woken"`
	Capabilities []Capability   `json:"capabilities,omitempty"`
	Now          *DeviceNow     `json:"now,omitempty" doc:"Latest report of who uses it and the time left"`
	InUse        *AccountInUse  `json:"inUse,omitempty" doc:"On a device with several user accounts that each run the app: the one on its screen, or that was last. Who uses it, the battery and what it can do are that account's"`
}

const deviceCols = `id, name, os, coalesce(parent_id, ''), model, manufacturer, os_version, sdk, agent_version, debug_build, keeps_log, signed_by, web_engine, control_tier, timezone, battery, phone_number, last_seen_at, next_checkin_at, enrolled_at, last_rules_at, rules_revision, last_upload_at, silent_since,
	device_location.lat, device_location.lon, device_location.accuracy_m, device_location.provider, device_location.located_at, coalesce(device_wake.kind, ''),
	device_wake.sent_at, device_wake.answered, coalesce(device_wake.missed, 0), coalesce(device_wake.last_error, ''), coalesce(device_wake.app, ''), coalesce(device_wake.app_limited, 0),
	package_name, root, other_agents_json, update_problem_json, released_at, example`

// deviceFrom joins each device to its latest location.
const deviceFrom = ` FROM device LEFT JOIN device_location ON device_location.device_id = device.id LEFT JOIN device_wake ON device_wake.device_id = device.id`

func scanDevice(r interface{ Scan(...any) error }) (Device, error) {
	var d Device
	var bat sql.NullInt64
	var seen, rulesAt, uploadAt, silent sql.NullString
	var rev sql.NullInt64
	var lat, lon, acc sql.NullFloat64
	var provider, locAt sql.NullString
	var w Wakeups
	var others string
	var problem sql.NullString
	err := r.Scan(&d.ID, &d.Name, &d.OS, &d.ParentID, &d.Model, &d.Manufacturer, &d.OSVersion, &d.SDK, &d.AgentVersion, &d.DebugBuild, &d.KeepsLog, &d.SignedBy, &d.WebEngine, &d.ControlTier, &d.Timezone, &bat, &d.PhoneNumber, &seen, &d.NextCheckin, &d.EnrolledAt,
		&rulesAt, &rev, &uploadAt, &silent, &lat, &lon, &acc, &provider, &locAt, &d.Wake,
		&w.SentAt, &w.Answered, &w.Missed, &w.Error, &w.App, &w.Limited,
		&d.PackageName, &d.Root, &others, &problem, &d.ReleasedAt, &d.Example)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal([]byte(others), &d.OtherAgents); err != nil {
		return d, err
	}
	if problem.Valid {
		if err := json.Unmarshal([]byte(problem.String), &d.Problem); err != nil {
			return d, err
		}
	}
	if d.Wake != "" {
		d.Wakeups = &w
	}
	d.Location = scanLocation(lat, lon, acc, provider, locAt)
	if silent.Valid {
		d.SilentSince = &silent.String
	}
	if rulesAt.Valid {
		d.LastRulesAt = &rulesAt.String
	}
	if rev.Valid {
		d.RulesRev = &rev.Int64
	}
	if uploadAt.Valid {
		d.LastUploadAt = &uploadAt.String
	}
	if bat.Valid {
		b := int(bat.Int64)
		d.Battery = &b
	}
	if seen.Valid {
		d.LastSeenAt = &seen.String
	}
	return d, err
}

// List returns all devices.
func (s *Service) List(ctx context.Context) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+deviceCols+deviceFrom+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.attachNow(ctx, out)
}

// Get returns one device with its capability snapshot.
func (s *Service) Get(ctx context.Context, id string) (*Device, error) {
	d, err := scanDevice(s.DB.QueryRowContext(ctx, `SELECT `+deviceCols+deviceFrom+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT feature_id, available, reason FROM device_capability WHERE device_id = ? ORDER BY feature_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d.Capabilities = []Capability{}
	for rows.Next() {
		var c Capability
		if err := rows.Scan(&c.Feature, &c.Available, &c.Reason); err != nil {
			return nil, err
		}
		d.Capabilities = append(d.Capabilities, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	one := []Device{d}
	if err := s.attachNow(ctx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// RemovesDevice reports whether a finished command of this kind ends the device's enrollment:
// once the device confirms an offboard or wipe, the caller revokes and deletes it.
func RemovesDevice(kind string) bool { return kind == "offboard" || kind == "wipe" }

// KeepsRecord reports whether an offboard command only lets go of the app, because the device is
// to be set up again under the same record.
func (c *Command) KeepsRecord() bool {
	var p struct {
		Keep bool `json:"keepRecord"`
	}
	return c.Kind == "offboard" && json.Unmarshal(c.Payload, &p) == nil && p.Keep
}

// AsleepFor is how long after its last contact, or after the check-in it announced, a tablet
// counts as asleep rather than offline.
const AsleepFor = 65 * time.Minute

// SetConnection fills Online and Connection from whether the device has a live socket now.
func (d *Device) SetConnection(online bool, now time.Time) {
	d.Online = online
	switch {
	case online:
		d.Connection = "online"
	case d.LastSeenAt != nil && seenWithin(*d.LastSeenAt, now, AsleepFor), d.NextCheckin != nil && seenWithin(*d.NextCheckin, now, AsleepFor):
		d.Connection = "asleep"
	default:
		d.Connection = "offline"
	}
}

// MissingAfter is how long after its last contact an overdue device counts as missing.
const MissingAfter = 24 * time.Hour

// SetState fills State from everything else; call it last.
func (d *Device) SetState(now time.Time) {
	w := d.Wakeups
	// A check-in after the wake-up settles it, whatever brought it about.
	open := w != nil && w.SentAt != nil && d.LastSeenAt != nil && *d.LastSeenAt < *w.SentAt
	switch {
	case d.Example:
		d.State = "example"
	case d.Connection == "online":
		d.State = "awake"
	case d.LastSeenAt == nil:
		d.State = "new"
	case open && w.Answered == nil && seenWithin(*w.SentAt, now, wakeTime):
		d.State = "waking"
	case d.Connection == "offline" && seenWithin(*d.LastSeenAt, now, MissingAfter):
		d.State = "quiet"
	case d.Connection == "offline":
		d.State = "missing"
	case open && w.Missed > 0:
		d.State = "no_answer"
	default:
		d.State = "asleep"
	}
}

// wakeTime is how long a wake-up can take: it is sent twice, with 75 seconds after each.
const wakeTime = 3 * time.Minute

func seenWithin(iso string, now time.Time, d time.Duration) bool {
	t, err := time.Parse(time.RFC3339Nano, iso)
	return err == nil && now.Sub(t) <= d
}
