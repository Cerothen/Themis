<!-- Made from shared/permissions.yaml by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# Every permission

What the rules of a [permission group](users.md#permission-groups) can allow or deny. A person can do only what a group allows; administrators can do everything. The name in the last column is what an [access token](personal-settings.md#access-tokens) and the [API](api.md) use.

## Children

| Permission | Name in the API |
| --- | --- |
| View children, their time and activity | `children.view` |
| Create, edit and delete children and link their policies | `children.edit` |
| Start temporary windows, adjust time and time banks | `children.time` |
| Create chores and approve ticked chores | `chores.manage` |
| Approve or deny requests for more time | `requests.decide` |

## Devices

| Permission | Name in the API |
| --- | --- |
| View devices and their status | `devices.view` |
| Rename devices, assign children and link device policies | `devices.edit` |
| Enroll new devices | `devices.enroll` |
| Sync, lock, unlock, ring and update devices | `devices.command` |
| Upload apps and install, update or remove software on devices | `devices.install` |
| Open a terminal on devices | `devices.terminal` |
| View and rotate override PINs | `devices.pin` |
| Take screenshots and view the live screen | `devices.screen` |
| Control the live screen remotely | `devices.control` |
| Read the app log of devices on a debug build | `devices.logs` |
| Offboard devices and force delete them from the server | `devices.remove` |
| Erase devices | `devices.erase` |
| Browse and download files on devices | `devices.files` |
| Upload, delete and create folders on devices | `devices.files.write` |

## Policies

| Permission | Name in the API |
| --- | --- |
| View policies and policy groups | `policies.view` |
| Create, edit and delete child and device policies | `policies.edit` |
| Edit the Default Device Policies | `defaults.edit` |
| Create, edit and delete software, schedule, holiday, domain and phone groups | `primitives.edit` |
| Manage mini-games, game groups and earning | `learning.edit` |
| Upload agent packages and choose the default | `agents.manage` |

## Reports

| Permission | Name in the API |
| --- | --- |
| View reports for their children | `reports.view` |
| Delete screenshots | `screenshots.delete` |

## Administration

| Permission | Name in the API |
| --- | --- |
| Manage users and permission groups | `users.manage` |
| View the activity log | `audit.view` |
| Manage global notification targets | `notify.global` |
| Change server settings, branding and backups | `settings.server` |
