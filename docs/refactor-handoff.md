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

Done: phase 4 identity and access.
- internal/seal: AES-256-GCM with <dataDir>/secret.key (Load, Seal, Open).
- internal/guard: outbound client (dialer Control blocks private/loopback unless AllowPrivate, http(s)
  only, redirects re-checked, ReadAll/Get size caps). Use it for OIDC, domain lists, notify targets.
- internal/version/handshake.go: MinAgent + Check -> Handshake{UpdateAgent, UpdateServer}.
- internal/ca: LoadOrCreate(dataDir/ca; keys sealed), Rotate (cross-signed), Info, CACertPEM,
  ServerChain; Issue(CSR)/Verify(Status{Renew,Lapsed})/Renew/Revoke record device_cert;
  NewChallenge/VerifyChallenge (app-layer key proof); SignResponse/VerifyResponse (pinned CA cert);
  HandleUnknown/Approve/Reject for reconnect_request (Reject revokes).
- internal/auth: Principal.Can (first-match over ordered groups, admin bypass, token narrowing),
  CanSeeChild/ChildIDs/AllChildren, Require -> ErrUnauthenticated/ErrForbidden; Load(userID);
  LoginBuiltin (argon2id, login_attempt throttling), CreateBuiltinUser, SetPassword; StartSession/
  Logout/ListSessions/RevokeSessions (user_session rows); CreateToken/RevokeToken (thm_ bearer);
  SignInExternal (link by verified email, autoCreate, idp_claim group sync); forward-auth (trusted
  proxies only, cached 1 min); OIDC NewOIDC(cfg, publicURL, guard client)/StartOIDC/FinishOIDC/LogoutOIDC.
- config: auth.roles removed; OIDC usernameClaim/emailClaim/buttonLabel/autoCreateUsers/linkByEmail/
  allowedEmailDomains/endSessionLogout; security.allowUntrustedCerts/allowPrivateFetch/loginMaxFailures.
- internal/api and internal/app no longer compile (old roles API); phase 5 deletes and rewires them.
  Gate: go test ./internal/{auth,ca,guard,version,store,entity,policy,policyspec,config}.

Done: phase 5 API + OpenAPI (PR 1 opened into dev after this phase).
- Old internal/api, internal/rules, release/library.go and the old app integration tests deleted.
- internal/api/crud: Register[T](api, env, Def[T]) from tagged structs (db:"col[,ro|create|json]",
  child:"table,fk[,order=position][,group=kind]"): list (os/kind/q filters, usedBy), get, usage, create,
  update (needs edit lock; tokens only need nobody else to hold it), bulk PATCH ?ids=, delete, bulk DELETE.
  Hooks: Scope (child scoping), Prepare (validate/fill, old=nil on create), Saved, Loaded. Err() maps errors.
  The DB has ONE connection: never query env.DB while a tx is open.
- internal/api/v1: entities.go (every entity struct), v1.go (registrations + policy/wifi/domain/user/group
  checks, Audit, Changed bumps rules_revision), authroutes.go (auth/config, login, first-run, logout, OIDC
  start/callback, me, password, sessions, tokens, users/builtin, permissions), links.go (child/device
  policies, assignment, credential pbkdf2, temp windows, preview), system.go (registry, templates, locks,
  server settings, retention, audit, CA, reconnect requests), devices.go (enrolments, status, commands,
  PIN, force delete), load.go (DB -> policy.Input / BundleInput; Wi-Fi passwords only in bundles).
- internal/api/device: enroll (CSR -> cert), session (challenge -> bearer; 403 revoked, 409 reconnect),
  cert/renew, checkin (handshake), bundle, commands, command result (offboard/wipe done -> revoke+forget),
  server-identity; Middleware signs every response (X-Themis-Time/Nonce/Signature).
- internal/app: wiring + Router (/healthz, ws routes); app_test.go is the end-to-end smoke test.
- Not built yet (later phases): policy export/import, child avatar upload, reports/*, notify/*, agents
  + /app, app-requests, games/custom game uploads, device events/shared-time/transfers, Web Push targeting
  (internal/push still queries the old guardian tables in SendAboutChild/SendToRoles).
- Gate: go vet ./... && go test ./... (all pass); go run ./cmd/themis openapi > openapi/openapi.yaml.
  Web types (npm run gen:api) are regenerated in phase 6 with the web rebuild.

Phase 5 is done (see above).

## Phase 6: web kit + shell (PR 2 starts)
Done: old pages/components/tree removed (adbSetup moved to src/lib). New: src/api/{client,errors,hooks}.ts (typed client, ApiError.code,
useMe/useCan/useRegistry/useCapabilities); i18n.ts + src/locales/{en,fr,de,it}.json (fr/de/it still `{}`: translate whole files once,
phase 9; src/i18n.test.ts fails on missing/unused keys via literal t()/tk() scan, dynamic `t(`prefix.${x}`)` counts as prefix use).
- Kit: KtDataTable (KtColumn: key/title/value/render/filter text|select/card role; onOpen, actions, onBulkEdit/onBulkDelete, csvName),
  KtColorBadge/Dot, KtFieldset, KtConfirm (useConfirm promise; list of affected, typed confirm), KtSettingField, KtOrderedLinks,
  KtEditorStack (registerEditor(kind, Component); useEditor().open(kind,id,onSaved); max depth 3, popstate), KtEditorShell
  (lock + dirty guard; children(readOnly)), KtSupportBadge (useCapabilities). Lock hook: src/lib/useEditLock.ts (409 "locked" = held by other).
- App: src/app/{Root,Shell,router,LoginPage,PersonalSettings,SearchPalette,live,themes}.tsx; tree in src/tree/appTree.tsx
  (placeholders; replace tab `render` with real cards in phases 7-9). Search: push to `searchSources` for entity hits.
- Server: added GET /api/v1/capabilities. Lint: `npm run lint -- --quiet` (eslint-plugin-i18next scoped to JSX text + title/aria-label/placeholder/label).
- Gates passed: tsc --noEmit, lint, vitest (13), vite build; Playwright check of sign-in, shell, Ctrl+K at 390 and 1440.
- Personal settings: General works (PUT /me); notifications/sessions/tokens tabs are placeholders (phase 9). Dashboard is a placeholder.

Next: phase 7 entity pages (Children, devices, Policy Groups, Learning, policy editor from registry). Recommended Sonnet L.

## Phase 7: entity pages
Done: src/entities/{rest,define}.tsx + forms/{ui,people,groups,learning,policy}.tsx + index.tsx. `defineEntity({kind,path,one,many,viewPerm,editPerm,
columns(t),blank,Form,related?,serverKeys?})` registers the editor (KtEditorStack) and returns `.Tab` (KtDataTable list, New, delete with usage list,
bulk delete, bulk colour). Editor = KtEditorShell + Name/Colour/Note + Form + Details line; `related` = data saved by its own PUT (child/device policy
links, device assignment); a new item takes a short lock for that. Generic calls use `rest()` (plain fetch, ApiError codes), not the typed client.
- Wired in src/tree/appTree.tsx: Children (children, chores), Devices (per-OS tabs), Policies (child, device, defaults), Policy groups (8 kinds), Learning (games, game groups, earning).
- Policy editor: tabs/sections/fields from /settings/registry (device policies filter by OS), linked groups on their tab (first match wins, Allow/Deny/Limit or arrive/leave).
- Checked live: create child, schedule, policy through the UI. Not done (later): "Locked by" column (no list endpoint for locks), avatar upload, device
  window tabs (status, files, ...), map for Places, request tab, dashboard. Apps picker for software groups is a plain package-name list for now.
Next: phase 8 reports, dashboard, settings pages (recommended Sonnet M).

## Phase 8: dashboard, settings (reports deferred)
Done: src/pages/{Dashboard,ServerSettings,UsersTab,AuditLog,ReconnectCard}.tsx; entities user + group (Settings > Users and groups, New user via POST /users/builtin);
Settings > Server (edit lock minutes, anti-lockout, retention table, certificate authority: download + rotate); Activity log (CSV); reconnect approve/reject card on Devices and Dashboard.
NOT done: Reports tabs (usage, activity, learning, policy) stay placeholders: the server has no /reports/* endpoints yet (deferred in phase 5; build them with the services in phase 10-11, then the report pages).
Also still placeholders: Settings > Notifications and Agents (phase 10), user password reset UI, personal sessions/tokens (phase 9), dashboard live widgets.
Next: phase 9 (Haiku H): translate fr/de/it, personal settings tabs (sessions, tokens, notification targets), first-run wizard, polish.

## Phase 9: translations, personal settings, getting started
Done: fr/de/it catalogues complete (every en key; the i18n test checks missing and extra keys). Personal settings: Sessions (sign out others),
Access tokens (create once-shown secret, revoke), password change. Notification targets tab is a note until phase 10.
Dashboard "Getting started" card shows while there are no children and no devices (links to Children, Devices, default policies).
First-run wizard is the sign-in form for the first admin plus this card; no separate multi-step wizard yet.
Gates: tsc, lint, vitest (13), vite build.
Next: phase 10 services (notify targets, Web Push, reports endpoints). Recommended Sonnet M.

## Phase 10: notifications, agents, ops, reports
Done (server): internal/notify (23 services, quiet hours, Web Push) + v1/notify.go; device POST /api/device/v1/events; internal/agents + public
/app, /app/{os}; scheduled age-encrypted backups (backup.WriteFile/Prune/Decrypt, THEMIS_BACKUP_PASSPHRASE for restore); v1/ops.go (agents,
backups, health, child export/delete); v1/reports.go (usage, activity, learning, weekly summary); storage.maxGB; `themis demo`; app/ops_test.go.
Done (web): Settings > Notifications/Agents, Health + Backups cards, four Reports tabs, child data export/delete, retention shorten confirm.
Not done: event senders for place.* and lockout/server_untrusted (phase 11); live sends never tried against a real service (webhook tested locally).
Docs (README, guides, spec: storage.maxGB, backups passphrase, /app, demo) wait for phase 12.
Next: phase 11 (geofence events, location history, domain-list refresh, file relay, app requests, lockout notifications). Recommended Sonnet M.

## Phase 11: places, location, lists, files, requests, lock-out notices
Done: internal/domainlist + v1/lists.go (hourly + "Fetch now"; list saved as <dataDir>/lists/<hash>, bundle rule `lists:[hash]`,
device GET /lists/{hash}); device events location/place/server_untrusted; v1/places.go (location history, /maps, address search);
v1/lockout.go (server warns parents at 30/14/7/1/0 days); v1/files.go + device/files.go (transfers, 1 MiB chunks, 24 h);
v1/requests.go (time, app, chore decisions); web: Requests tab, Reports > Location, place map, device Files, list state.
Agent contract for phases 13-15: commands file_list/delete/mkdir {path} (list result {entries:[{name,dir,size,modified}]}),
file_get {transferId,path}, file_put {transferId,path,size,sha256}, allow_install {childId,package,minutes},
answer_time_request {requestId,childId,approved,minutes}, adjust_time {childId,seconds}.
Config: transfers.maxMB, maps.tileUrl, maps.searchUrl.
Next: phase 12 (docs sweep: spec, README, guides; make test). Recommended Haiku H.

## Phases 13-15: Android app; web gaps; tests
Done: `domain` rebuilt on bundle v2 (time, matching, ledger, sign-in, lockout, passes the shared fixtures); app on the new device API with signed
answers; Home, chores, requests, what parents can see, admin pages, sign-in kinds, temporary windows; all commands, files, live view, places,
updates, leaving; en/fr/de/it. Web: Add device (code, app, USB, commands), device window, child sign-in/picture/time, custom games.
Tests: `make test-agent` (Robolectric draws every page), `make test-agent-live` (app network code against a running server).

## Phase 12: docs
README, guides and spec rewritten in one pass. From here on, spec changes go in the same commit as the code again.

## Left for later
Everything listed as untested on real devices in docs/guide/alpha-notes.md.

## Second check, 2026-12-21
Notification texts in four languages (`shared/notify/texts.yaml`), a browser as a normal target, detailed app log with a Logs tab for debug
builds, and wider tests: every API route for permissions and bad input (`internal/app/routes_test.go`), live connections, sign-in with a
provider, upkeep, Playwright (`web/e2e`), Robolectric enforcement tests, and the app on an emulator (`agents/android/e2e`).
Bugs these found and fixed: devices could not enrol on a `self-signed` server; the answer to `offboard` and `wipe` failed, so a device
stayed locked down; uploads to an unknown device answered 500.
