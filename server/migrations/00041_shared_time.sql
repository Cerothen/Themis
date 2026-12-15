-- +goose Up
-- Time is shared across a child's devices: devices read each other's ledger per window.
CREATE INDEX time_ledger_child_ref ON time_ledger(child_id, window_ref, kind);

-- +goose Down
DROP INDEX time_ledger_child_ref;
