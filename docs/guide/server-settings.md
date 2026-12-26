# Server settings and backups

**Settings › Server.** Things that must be known before the server starts, such as its address, are in the [configuration file](configuration.md) instead.

![Server settings](images/server-settings.webp)

## Health

Version, running time, size of the database and of screenshots and files, the data folder, how many devices are online, and the last backup. A warning appears when a scheduled backup is overdue.

## Backups

- **Back up on a schedule**, daily or weekly, and choose how many to keep (0 keeps all). **Back up now** makes one at once.
- **Passphrase** encrypts new backups. Without one, anybody who has the file can read everything in it, including the keys your devices trust.
- **Include screenshots and files** makes backups much larger.
- **Delete** old ones by hand: in the ⋯ menu of a backup, or tick several. Administrators only; the files are gone for good. If you delete the newest scheduled one, the schedule soon makes another.
- **Download** a backup and keep a copy somewhere else. A backup on the same disk doesn't help when the disk breaks.

> **Warning:** Write the passphrase down outside the server. Without it an encrypted backup can't be opened by anyone.

To put one back, see [`themis restore`](command-line.md#restore). Devices reconnect by themselves afterwards.

## Retention

How many days each kind of data is kept. Everything starts at 30 days, except the activity log (365) and time records (kept forever). 0 keeps forever. Making a period shorter says how many records will be deleted before you confirm. Settings, such as policies, are never deleted this way.

## Anti-lockout

What a device does when it can't reach the server for a long time.

- **Lift restrictions after (days):** 90 to begin with. The device then drops its rules and offers to reconnect or to stop being managed. 0 never lifts.
- **Offer erase instead of lifting:** the device stays locked and offers only to reconnect or to be erased. Nothing is erased without somebody confirming it on the device. Emergency calls always work. **Admin** with the device PIN works too: pause the rules there to use the device without erasing it.
- **Time server:** Android devices ask it for the real time, so that changing the clock can't cheat this countdown.

You are told 30, 14, 7 and 1 days before.

## Edit locks

How long an item stays reserved for the person editing it, without activity. 10 minutes to begin with.

## Certificate authority

The server has its own certificate authority. Devices only accept answers signed by it, and the server only accepts devices it certified.

- The **fingerprint** is what you compare when you type the server's address into a device by hand.
- It renews itself; **Rotate CA now** does it early, for example after a backup without a passphrase got into the wrong hands. Devices follow by themselves at their next check-in.
- A warning is shown while the configuration allows untrusted certificates.
