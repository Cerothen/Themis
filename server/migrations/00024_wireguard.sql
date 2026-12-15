-- +goose Up
-- A WireGuard tunnel pushed to the device (wg-quick text, AES-GCM sealed with the rules key, as
-- it holds a private key). Android runs one VPN at a time, so it and the DNS filter exclude each other.
ALTER TABLE device_network ADD COLUMN wireguard INTEGER NOT NULL DEFAULT 0 CHECK (wireguard IN (0, 1));
ALTER TABLE device_network ADD COLUMN wireguard_sealed BLOB;

-- +goose Down
ALTER TABLE device_network DROP COLUMN wireguard_sealed;
ALTER TABLE device_network DROP COLUMN wireguard;
