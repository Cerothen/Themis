-- +goose Up
-- Browser push subscriptions (Web Push), one per browser a guardian turned notifications on in.
CREATE TABLE push_subscription (
    endpoint    TEXT PRIMARY KEY CHECK (endpoint LIKE 'https://%'),
    guardian_id TEXT NOT NULL REFERENCES guardian(id) ON DELETE CASCADE,
    p256dh      TEXT NOT NULL,
    auth        TEXT NOT NULL,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX push_subscription_guardian ON push_subscription (guardian_id);

-- +goose Down
DROP TABLE push_subscription;
