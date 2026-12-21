# Refactor handoff (temporary; delete when the refactor PRs are merged)

Plan: condensed plan (15 phases, 4 PRs into dev).
Branch: refactor (off dev). One commit per phase. PR 1 opens after phase 5.

Done: phase 1 (a824a33) registries.
- shared/policy/settings.yaml (+schema), shared/hardware/features.yaml, shared/permissions.yaml,
  shared/notify/services.yaml, shared/games/registry.yaml; new matrix features in shared/capabilities.
- server/internal/policyspec embeds copies in data/ (go generate), strict-decodes, tests cross-check
  settings/hardware against the capability matrix. API: policyspec.Load() -> Spec; Setting.DefaultFor(os).
- Still to do from phase 1 list: nothing. Lockout settings (lockout.*) are server settings, not policy keys.

Done: phase 2 schema + entity framework.
- server/migrations/00001_init.sql is the only migration (old 2-43 deleted); window modes
  unlimited|time_limited|no_access + earning_allowed/earning_id/allow_bank; triggers keep defaults
  undeletable, check policy_link owner kind/OS, turn earning off when an Earning is deleted.
- internal/entity: Meta (+MetaColumns, Stamp), Kind declarations (ID, Table, Permission, Refs, Protect),
  Usage, Delete (returns uses; ErrProtected/ErrNotFound), AcquireLock/CheckLock/ReleaseLock/LockHolder,
  DataKinds + SeedRetention/CountExpired/Prune.
- internal/store: Open(ctx, dataDir) = db.Open + migrate + Seed (default policy per OS merged with the
  registry, retention defaults, built-in games). DefaultSettings(spec, os).
- Old packages (internal/api, internal/rules, ...) still compile but their DB tests fail against the new
  schema until phase 5 deletes them. Gate: go test ./internal/{policyspec,store,entity}.

Done: phase 3 policy engine (internal/policy, pure Go).
- Resolve(spec, Input) -> Effective (settings with Source, first-match Software/Domains/Phones rules,
  Hardware map with "*" = unmatched, Wifi decisions, Places, Segments, Earnings, Arcade).
  MatchApp/MatchDomain/MatchNumber/MatchWifi; At(t). Emergency numbers always allowed.
- Segments: 8 days from local midnight, refs <schedule>/<idx>/<date>, <schedule>/h:<holiday>/<date>,
  temp/<id>, outside/<date>; temp windows outrank; child earning override replaces window earning.
- NotAppliedFor(e, spec, matrix, DeviceCaps) with the 7 reason codes; Preview(...) with Tests.
- BuildBundle(spec, matrix, BundleInput) -> Bundle v2 (device, noChild, children; notApplied counts).
- Fixtures: shared/fixtures/bundle-v2/*.json ({description, bundle, expect[]}); regenerate with
  go test ./internal/policy -run TestFixtures -update. Starter templates: shared/policy/templates
  (policyspec.Templates()).

Next: phase 4 identity and access: internal/auth (users, perm groups, first-match permissions, child
scoping, OIDC, throttling, sessions, personal tokens), internal/ca (CA, device certs, renew, revoke,
server identity + signed responses), internal/guard (outbound request guard), version handshake.
