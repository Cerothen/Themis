-- +goose Up
-- How the server can wake a sleeping tablet: an FCM registration token or a UnifiedPush
-- endpoint (Web Push, RFC 8030/8291). One per tablet; check-ins remain the fallback.
CREATE TABLE device_wake (
    device_id  TEXT PRIMARY KEY REFERENCES device (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('fcm', 'unifiedpush')),
    target     TEXT NOT NULL CHECK (length(target) BETWEEN 1 AND 4096),
    p256dh     TEXT NOT NULL DEFAULT '',
    auth       TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    last_ok_at TEXT,
    last_error TEXT NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE device_wake;
