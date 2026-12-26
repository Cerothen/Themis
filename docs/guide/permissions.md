<!-- Made from shared/permissions.yaml by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# Every permission

What a [permission group](users.md#permission-groups) can allow or deny. *Applies to* says what a choice is about: only the children or the devices linked to the same group, or the whole server. A person can do only what a group allows; administrators can do everything. The name in the last column is what an [access token](personal-settings.md#access-tokens) and the [API](api.md) use.

## Children

| Permission | Applies to | Name in the API |
| --- | --- | --- |
| View children, their time and activity | Children | `children.view` |
| Create, edit and delete children and link their policies | Children | `children.edit` |
| Start temporary windows, adjust time and time banks | Children | `children.time` |
| Create chores and approve ticked chores | Children | `chores.manage` |
| Approve or deny requests for more time | Children | `requests.decide` |

## Devices

| Permission | Applies to | Name in the API |
| --- | --- | --- |
| View devices and their status | Devices | `devices.view` |
| Rename devices, assign children and link device policies | Devices | `devices.edit` |
| Enroll new devices | Whole server | `devices.enroll` |
| Sync, lock, unlock, ring and update devices | Devices | `devices.command` |
| Upload apps and install, update or remove software on devices | Devices | `devices.install` |
| Open a terminal on devices | Devices | `devices.terminal` |
| View and rotate override PINs | Devices | `devices.pin` |
| Take screenshots and view the live screen | Devices | `devices.screen` |
| Control the live screen remotely | Devices | `devices.control` |
| Read the app log of devices on a debug build | Devices | `devices.logs` |
| Offboard devices and force delete them from the server | Devices | `devices.remove` |
| Erase devices | Devices | `devices.erase` |
| Browse and download files on devices | Devices | `devices.files` |
| Upload, delete and create folders on devices | Devices | `devices.files.write` |

## Policies

| Permission | Applies to | Name in the API |
| --- | --- | --- |
| View policies and policy groups | Whole server | `policies.view` |
| Create, edit and delete child and device policies | Whole server | `policies.edit` |
| Edit the Default Device Policies | Whole server | `defaults.edit` |
| Create, edit and delete software, schedule, holiday, domain and phone groups | Whole server | `primitives.edit` |
| Manage mini-games, game groups and earning | Whole server | `learning.edit` |
| Upload agent packages and choose the active one | Whole server | `agents.manage` |

## Reports

| Permission | Applies to | Name in the API |
| --- | --- | --- |
| View reports for their children | Children | `reports.view` |
| Delete screenshots | Devices | `screenshots.delete` |

## Administration

| Permission | Applies to | Name in the API |
| --- | --- | --- |
| Manage users and permission groups | Whole server | `users.manage` |
| View the activity log | Whole server | `audit.view` |
| Manage global notification targets | Whole server | `notify.global` |
| Change server settings, branding and backups | Whole server | `settings.server` |
