# Data model

SQLite tables, one per entity unless noted. All ids are ULIDs (sortable, generated offline by devices too). Relationships are foreign keys with `PRAGMA foreign_keys` on: owned rows cascade with their owner (a child's schedules, windows, groups and time; a device's tokens, commands and capabilities), while history keeps its rows and loses only the link (`created_by` of commands and enrollment tokens, `device_id` of ledger entries are set to NULL). `audit_log.actor_id` is deliberately not a foreign key: the log must outlive the guardian or device it names. Times are UTC instants; local wall-clock times in schedules are stored as `HH:MM` and evaluated in the device's current time zone.

## People

| Entity | Key fields | Notes |
| --- | --- | --- |
| `guardian` | id, display_name, email, role, disabled, color | Parents and admins. `color` is `#rrggbb` or empty (automatic) |
| `guardian_child` | guardian_id (cascade), child_id (cascade) | Which children a non-admin looks after; they see only those |
| `guardian_identity` | guardian_id, provider (`builtin`/`oidc`/`forward`), subject, password_hash, totp_secret | One guardian, many identities |
| `passkey` | guardian_id, credential_id, public_key | WebAuthn |
| `child` | id, name, grade (JK..8), birth_year, color, reduced_motion, colorblind_mode, high_contrast (passed to games) | Limits belong here. `color` is `#rrggbb` or empty (automatic) |
| `child_credential` | child_id, kind (`none`/`pin`/`password`), secret_hash | Used when a device asks who is using it |

## Devices

| Entity | Key fields | Notes |
| --- | --- | --- |
| `device` | id, name, model, manufacturer, android_sdk, app_version, control_tier, public_key, last_seen_at, last_rules_at, rules_revision, last_upload_at, silent_since (set when admins were told it went quiet), online, battery, timezone | `control_tier` is the tier reached, from the capability matrix; the three sync columns feed the device window's Status tab |
| `device_capability` | device_id, feature_id, available, reason | Snapshot reported by the device: supported at all, and active in the current state |
| `device_assignment` | device_id, login_mode (`default_child`/`ask`), default_child_id, require_child_credential (planned) | Shared devices |
| `device_assignment_child` | device_id, child_id | Children who may use the device; none listed means every child |
| `device_session` | id, device_id, child_id, started_at, ended_at | Which child is using it now |
| `device_override_pin` | device_id, pin_encrypted, pin_hash, rotated_at | AES-256-GCM with the key in `<dataDir>/secret.key`, so guardians can view it; `pin_hash` (PBKDF2) goes in the bundle. Created on first use |
| `enrollment_token` | id, token_hash, expires_at, used_at, preset_json | preset = settings baked into a stamped APK |
| `device_command` | id, device_id, kind, payload_json, created_at, delivered_at, acked_at, result_json | Queue; survives offline periods |

## Apps

| Entity | Key fields | Notes |
| --- | --- | --- |
| `app` | package_name, label, is_system, updated_at (icon and category planned) | Global catalogue built from device reports |
| `device_app` | device_id, package_name, version, launchable | Replaced on every report |
| `device_now` | device_id (PK, → device, cascade), child_id (→ child, set null), state, remaining_seconds, package_name, reported_at | Latest live report only; no history |
| `apk` | id, package_name, label, version_code, version_name, min_sdk, sha256, size, uploaded_by (→ guardian, set null), uploaded_at | UNIQUE (package_name, version_code). File at `media/apks/<id>.apk` |
| `app_icon` | package_name (→ app, cascade), png, updated_at | One icon per app, from the first device that has it |
| `app_group` | id, child_id (nullable = shared), name | e.g. "Games", "Video" |
| `app_group_member` | group_id, package_name | |
| `always_allowed` | child_id (NULL = everyone), package_name | Never blocked, never counted. Unique on (child, package) |
| `day_exception` | id, child_id (NULL = everyone, cascade), name, start_date, end_date, kind (`as_day`, `unlimited`, `no_access`), weekday (1–7 for `as_day`) | Holidays and exception day ranges, local dates. Sent per child as `day_exceptions` (every child's first, then the child's, ending no earlier than two days ago) |
| `app_limit` | child_id (NULL = everyone, cascade), package_name or group_id (cascade, exactly one), minutes (0–1440) | Daily limit on an app or an app group (its apps count together), on the device's local day. Unique on (child, package, group). A child's own limit on the same app or group replaces everyone's |
| `global_setting` | kind (`earning`, `network`; PK), value_json | Settings for everyone. Earning applies to a child with no `earning_config` row; network to a device with no `device_network` row. Each setting has one owner: Everyone → child for child settings, Everyone → device for device settings |
| `always_blocked` | child_id (NULL = everyone), package_name | Never allowed, even inside a window; wins over `always_allowed`, never applies to essential apps. Unique on (child, package) |

## Rules and time

| Entity | Key fields | Notes |
| --- | --- | --- |
| `schedule` | id, name, priority, enabled | |
| `schedule_child` | schedule_id (cascade), child_id (cascade) | A schedule applies to one or more children; each child's time is still counted separately. A trigger deletes a schedule when its last child goes |
| `schedule_window` | schedule_id, position, days_mask, start_local, end_local, mode, limit_minutes, scope (`device`/`group`), group_id, allow_earning, allow_bank, lock_status_bar | mode: `unlimited`, `fixed`, `flexible`, `no_access`. A group in use by a window can't be deleted |
| `rules_revision` | revision | One counter, bumped by every rules change; the bundle carries it |
| `child_avatar` | child_id (PK, cascade), png, sha256, updated_at | 256 x 256 PNG; the hash goes in the child record and the rules bundle |
| `custom_game`, `custom_game_version` | id; (game_id, version) PK, package_hash (SHA-256 of the stored .tar), size, unpacked_size, files, manifest_json, uploaded_at, uploaded_by (guardian, set null) | Custom game packages; see custom-games.md |
| `child_custom_game` | (child_id, game_id) PK, both cascade; weight (deprecated: the weight is now `custom:<id>` in `earning_question_type`), min_seconds 3..600, settings_json | A child's settings per custom game |
| `custom_game_session` | id PK; child_id (cascade), device_id (set null), (game_id, version) RESTRICT, package_hash, grade, seed (64-bit decimal string), settings_json, replay_state_json, passed, awarded_seconds, played_at; spec 2.0 score, max_score, stars (0..5), duration_ms, telemetry_json | The replay tuple; RESTRICT keeps referenced versions |
| `custom_game_state` | (child_id, game_id) PK, both cascade; state_json (≤64 KB), updated_at, device_id (set null) | A child's saved game progress, shared by their devices |
| `device_wake` | device_id (PK, cascade), kind (fcm, unifiedpush), target, p256dh, auth, updated_at, last_ok_at, last_error | One wake target per tablet; deleted when the push service says it is gone |
| `device_location` | device_id (PK, cascade), lat, lon, accuracy_m, provider, located_at, received_at | Newest fix only, no history; an older fix never replaces a newer one |
| `game_grade` | (type, grade) PK, enabled, weight (1 to 10), level_shift (−2 to 2) | Grades page; applies to every child in that grade. No row means on, weight 1, no shift |
| `earning_config` | child_id (PK, cascade), seconds_per_correct (15 to 3600, 15 s steps; API shows minutes in 0.25 steps), max_minutes_per_block, skips_per_window, skip_window_minutes, min_seconds_per_question, bankable, read_aloud (NULL: by grade) | Grade comes from `child.grade`. No row means defaults (1, 30, 3 per 60, 3 s, not bankable, every type) |
| `earning_question_type` | child_id (→ earning_config, cascade), type, weight | PK (child_id, type). Types: every built-in game type, plus `custom:<id>` for an uploaded custom game |
| `question_attempt` | id, child_id (cascade), device_id (set null), device_seq, type, grade, seed, prompt, expected, given, outcome (`correct`/`wrong`/`skipped`), credited_seconds, answer_ms, answered_at | Unique (device_id, device_seq). Uploaded with ledger entries; pruned after 30 days |
| `time_ledger` | id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq | kind: `used`, `earned`, `banked`, `bank_spent`, `granted`, `expired`, `taken` (a guardian's penalty on one window; a bonus is `granted`). Balances are sums over the ledger. Amounts are seconds so usage needs no rounding. `window_ref` is `<schedule_id>/<window_index>/<start_date>`. Balances are per child across all devices; device_id is NULL for a guardian's bank change made on the server. Index (child_id, window_ref, kind) for shared time |
| `temp_window` | id (PK; tablet-made ids are kept), child_id (cascade), mode (`unlimited`, `fixed`, `flexible`, `no_access`, `pause`), limit_minutes, allow_earning, starts_at, ends_at (> starts_at), created_at, guardian_id (set null), device_id (set null, the tablet it was started on) | Temporary override window; see rules-and-time.md |
| `call_policy` | child_id (NULL = everyone; unique), restrict_incoming, restrict_outgoing, all_calls, unknown_calls (`both`/`incoming`/`outgoing`/`none`) | Call rules; no child row means everyone's |
| `call_number` | child_id (NULL = everyone, cascade), number (digits, leading +), label, allow; unique (child, number) | Call lists; both levels apply, the child's entry wins |
| `call_log` | id, device_id (cascade), device_call_id (unique per device), child_id (set null), number, direction (`incoming`, `outgoing`, `missed`, `rejected`, `blocked`), started_at, duration_s, emergency | Pruned after 30 days. `device.phone_number` holds the SIM's number |
| `push_subscription` | endpoint (PK), guardian_id (cascade), p256dh, auth, created_at | Web Push; removed when the push service answers 404/410. VAPID keys in `<dataDir>/vapid.json` |
| `chore` | id, child_id (cascade), name, seconds (15 to 14400, multiple of 15), days (weekday bitmask, bit 0 = Monday; 0 = every day), position, created_at | In the bundle per child as `chores` |
| `chore_done` | id, chore_id (cascade), device_id (set null), day (tablet's local date), status (`pending`/`approved`/`denied`), decided_by (→ guardian, set null), decided_at, created_at; unique (chore_id, day) | Approval queues an `adjust_time` command with the bonus |
| `time_request` | id, child_id (cascade), device_id (cascade), minutes, reason, status (`pending`/`approved`/`denied`), granted_minutes, decided_by (→ guardian, set null), decided_at, created_at | "Ask for more time". Pending requests go stale after 30 minutes. A decision queues an `answer_time_request` command to the tablet |

## Network

| Table | Columns | Notes |
|---|---|---|
| `device_network` | device_id (PK, cascade), dns_filter, lockdown, wireguard, wireguard_sealed | Missing row = all off. `wireguard_sealed` is the wg-quick text, AES-GCM sealed with the rules key; the DNS filter and WireGuard exclude each other. Sent in the bundle as `network` (the tunnel text only while it is on) |
| `domain_rule` | child_id (NULL = everyone, cascade), domain, action (`block`/`allow`) | Unique on (child, domain). Sent as `blocked_domains` / `allowed_domains`, globally and per child |

## Activity

| Entity | Key fields | Notes |
| --- | --- | --- |
| `usage_daily` | device_id (cascade), child_id (cascade), day (tablet's local date), package_name, seconds | PK (device_id, child_id, day, package_name). The tablet sums foreground time per app from its enforcement ticks and re-sends absolute totals for the last 3 days with each upload; the server keeps the larger value. Pruned after 30 days |
| `dns_daily` | device_id (cascade), child_id (cascade), day, domain, app, queries, blocked | PK (device, child, day, domain, app); `app` is the asking app's package name, '' when unknown (Android 9 and older). Absolute totals from the DNS filter, only ever raised. Pruned after 30 days |
| `dns_hidden` | pattern (PK) | Domain patterns left out of the domain report only (`*` wildcard; `*.x` also matches x) |
| `web_visit` | id, child_id (cascade), device_id (set null), device_seq, url (as the address bar shows it, without scheme), host, browser (package), visited_at | UNIQUE (device_id, device_seq). Recorded by the accessibility service when a supported browser's address bar changes, not while the child is typing in it; the same page again only after 30 minutes. Pruned after 30 days |
| `screenshot` | id, device_id (cascade), command_id (→ device_command, set null), requested_by (→ guardian, set null), taken_at, content_type, size | Image in `media/screenshots/<id>`; rows and files older than 30 days are pruned hourly |
| `question_attempt` | id, child_id, device_id, type, grade, strand, seed, correct, skipped, duration_ms, at | Seed lets a disputed question be replayed exactly |
| `audit_log` | id, actor (guardian/device), action, target, at, details_json | Every guardian change (operation id or a specific action), PIN and screenshot views, tier drops. Pruned after 365 days. Shown in Settings › Activity log |

## Settings and branding

| Entity | Key fields | Notes |
| --- | --- | --- |
| `setting` | key, value_json, updated_by, updated_at | Server-wide settings edited from the UI, keyed by the same keys the settings tree uses |
| `branding` | product_name, logo_blob, primary_color, theme_default | Applied to web UI and stamped APKs |
| `push_subscription` | guardian_id, endpoint, p256dh, auth | Web Push |
