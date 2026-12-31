# Data model

SQLite in one file. The schema is `server/migrations/00001_init.sql` and the numbered files after it, which goose applies at the start; a published file never changes, a change of the schema is a new file; this page explains how the tables fit together. Ids are ULIDs and times are UTC text. The database has **one connection**, so code never runs a query on it while a transaction or result set is open.

Every table a parent edits has `name`, `note`, `color`, and when and by whom it was created and changed. `server/internal/entity` declares each kind once (table, permission, what refers to it), and list, delete, usage and locks work from that.

## People

`user` › `user_identity` (provider and subject), `user_group` (ordered) › `perm_group` › `perm_group_rule` (allow or deny, one permission), `group_child` and `group_device` (what its child and device permissions are about, and all that its members see). `user_session` and `sessions`, `personal_token` (hashed), `login_attempt`. The second step at sign-in: `user_totp` (sealed), `user_passkey`, `user_recovery_code` (hashed), and `user.second_step` while there is one.

## Children and devices

- `child`: grade, sign-in look, accessibility, `earning_override`. With `child_avatar`, `child_credential` (kind and salted hash), `child_arcade` (free-time games, ordered).
- `device`: system, model, versions, tier. With `device_assignment` and `device_assignment_child` (who uses it), `device_capability`, `device_now`, `device_location` (newest only), `device_app` (`home`: it can be the home screen), `device_user` (the accounts of the device, each with its child and app list), `device_override_pin` and `device_network` (both sealed), `device_software` (software groups whose apps it always has), `device_wake`, `device_command`, `file_transfer`.
- The app in another account of a device is a `device` too, with `parent_id` and `user_key`. Its assignment is a copy that the server makes from the parent's `device_user`; it is never listed or edited itself.
- `device.example`: made up by the first setup. It has no key, so nothing can sign in as it; its state is `example`, commands for it are refused (409 `example_device`), nothing is installed on it and it is never reported as quiet.
- Identity: `enrollment_token`, `device_cert`, `device_challenge`, `device_token`, `reconnect_request`.

## Policies

- `policy`: `kind` (`child` or `device`), `os` for device policies, `settings_json` with only the settings that are set, `triggers_json` (when it applies, `null` for always; [rules-and-time.md](rules-and-time.md#triggers)), `is_default`. Database triggers keep the defaults from being deleted.
- `policy_link`: a policy on a child **or** a device, ordered.
- `policy_item`: a group in a policy, ordered, with its action (allow, block, limit with minutes, arrive, leave).

Groups: `software_group`, `hardware_group`, `wifi_group` › `wifi_network` (password sealed), `domain_group`, `phone_group`, `schedule` › `schedule_window` and `schedule_holiday` (ordered), `holiday`, `place`.

Learning: `game` (built-in and custom; `arcade` is the kind of the active version; `settings_json` holds a custom game's settings that differ from its defaults), `game_group` (`auto_add_education`, `auto_add_arcade`: a trigger on `game` adds every game of that kind that is new to the server, uploaded or built in; new versions keep their row and change nothing), `earning` › `earning_item` (game or group; weight, level shift and time multiplier, NULL where the next entry with the game decides), `custom_game` › `custom_game_version`, `custom_game_preview` (a parent's picture), `custom_game_state`, `custom_game_session`. Chores: `chore`, `chore_child`, `chore_done`.

## Time

`time_ledger` holds every change of a child's time: `used`, `earned`, `banked`, `bank_spent`, `withdrawn`, `returned`, `granted`, `expired`, `taken`, `chore`, `revoked`, `revoked_window`, the window it belongs to, and the device with its sequence number (none for rows the server writes). `temp_window`, `time_request`, `app_request`.

## What was collected

| Kind | Table |
| --- | --- |
| Rules in force | `rule_time`: which policies (with the triggers that were met) and windows applied to a child on a device and when. Written when the rules change; windows as far ahead as they are known, policies with an open end. Kept as long as `app_time` |
| App time | `usage_daily` (totals, also `arcade:<key>`), `app_time` (from when to when each app was in front, and whether time was counted) |
| Web pages, domains | `web_visit`, `dns_daily`, `dns_hidden` |
| Calls | `call_log` |
| Rounds played | `custom_game_session` |
| Screenshots | `screenshot`, files in `media/` |
| Positions | `location_point`, `place_event` |
| Changes by parents | `audit_log` |

`retention` has the days to keep for each kind (0 keeps it for good). The server deletes older rows every day, and shortening a period asks first.

## Server

`setting`, `edit_lock`, `rules_revision`, `notify_target` (a browser is one too), `agent_package`, `backup_run`, `app` and `app_icon` (every app seen anywhere).

The setting `setup` has the state of the first setup and the ids of what a start with examples made. A server that had users, children or devices before the setup existed is `done`.
