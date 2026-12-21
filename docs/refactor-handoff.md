# Refactor handoff (temporary; delete when the refactor PRs are merged)

Plan: condensed plan (15 phases, 4 PRs into dev).
Branch: refactor (off dev). One commit per phase. PR 1 opens after phase 5.

Done: phase 1 (a824a33) registries.
- shared/policy/settings.yaml (+schema), shared/hardware/features.yaml, shared/permissions.yaml,
  shared/notify/services.yaml, shared/games/registry.yaml; new matrix features in shared/capabilities.
- server/internal/policyspec embeds copies in data/ (go generate), strict-decodes, tests cross-check
  settings/hardware against the capability matrix. API: policyspec.Load() -> Spec; Setting.DefaultFor(os).
- Still to do from phase 1 list: nothing. Lockout settings (lockout.*) are server settings, not policy keys.

Next: phase 2 schema + entity framework: server/migrations/00001_init.sql (replaces all 40),
server/internal/store, server/internal/entity. Do not touch docs/spec until phase 12.
Window modes are unlimited | time_limited | no_access with earning_allowed and allow_bank flags.
