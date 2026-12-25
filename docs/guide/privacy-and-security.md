# Privacy and security

## Where the data is

Everything is on your server, in one folder. Nothing goes to the makers of Themis, and there is no account with anyone. These parts reach outside, only when used:

| What | Where to | Turn it off |
| --- | --- | --- |
| Map pictures and address search | OpenStreetMap | [Maps](configuration.md#maps) |
| Looking for updates | The project's release page | [Updates](updates.md) |
| Notifications | The service you chose; it sees the text | Remove the target |
| Block lists | The address you typed | Remove the list |
| Waking devices | The push service. It learns only that a device should wake up | [Waking devices](configuration.md#waking-devices) |

## What is collected

Only what a policy turns on. Each kind is kept for [as long as you say](server-settings.md#retention), 30 days for most.

| Kind | Turned on by |
| --- | --- |
| Screen time | Always; limits depend on it |
| Time per app | Policy setting *Report time per app* |
| Websites looked up | The DNS filter |
| Pages visited | *Record web history* |
| Calls | *Upload the call log* |
| Position, path | *Report location*, *Keep a location history* |
| Screenshots, files | Only when a parent asks; the child sees a notice |
| Learning rounds | Playing a game |

The child can read the same list in the app ([What parents can see](on-the-device.md#what-parents-can-see)). Talk about it: rules that a child knows and understands work better than hidden ones. The law may give older children a say, too.

A child's data can be downloaded and deleted under [Data](children.md#data).

## How it is protected

- **Between device and server:** each device has a certificate from the server's own authority. The device also checks every answer's signature, so nobody in between can send it other rules, even with a certificate the device would trust.
- **Secrets**, such as Wi-Fi passwords, notification tokens and the signing key, are encrypted in the database with a key in the data folder. Whoever has the whole folder, or a backup without a passphrase, has everything.
- **Passwords** are stored as argon2id hashes; children's PINs and passwords reach the device only as a salted hash.
- **Adults** see only the children and devices linked to their groups ([Users](users.md)). What they do is in the [activity log](activity-log.md).
- **Lost device:** press **Lock** or **Erase** in its window. **Force delete** alone leaves its data on it.

## Your part

1. Use HTTPS, with a real certificate if the server is reachable from the internet.
2. Set a passphrase for backups and keep a copy elsewhere.
3. Install updates.
4. Give each adult an account of their own, with a [second step](personal-settings.md#second-step).
5. Use release builds of the app, never debug builds, on a child's device.

## Ways around it

No parental control is perfect. On Android, *full control* can't be removed by the child; *standard* can be, and you are told when it happens. On Windows a child with an administrator account can remove anything. A second device that isn't managed knows no rules.
