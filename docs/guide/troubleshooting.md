# Troubleshooting

## A rule doesn't do what it should

1. Open **Reports › Policy**, choose the child and the device, and look at the setting or test the app or website. It names the policy that decided.
2. *Not applied on this device* says what is missing: a permission, more control, or a newer system.
3. Look at *Rules fetched* in the device's **Status**. If it is older than your change, press **Wake** or **Sync**.
4. Is a temporary window or a pause running? The dashboard shows it on the child's card.

| What you see | Usual reason |
| --- | --- |
| The child's policy seems ignored | Nobody is signed in on a shared device, or another policy higher in the list answers first |
| An app is blocked though its group is *Always* | A group above it decides first, you suspended it, or the account has an app list |
| An app stays open during *No access* | Its group is set to [Always](groups.md#software-groups); choose *On schedule* |
| A limit counts too much | Time from the child's other devices belongs to it |
| Websites aren't blocked | *Network filtering* isn't *DNS filter*, or the VPN permission is missing |
| No time per app | *Usage access* is off on the device |
| Nothing can be blocked | The app has *Light* control ([levels](add-a-device.md#2-choose-how-much-control)) |

## A device is offline or slow to react

- **Asleep** is normal. Without a push service it answers only at its next check-in ([Let the server wake it](add-a-device.md#4-let-the-server-wake-it)).
- **Wake-ups get no answer:** the **Status** tab says so, and why if it is known. The usual reason is battery saving, which cuts a push app off while the device sleeps: on the device open Settings, Apps, ntfy, Battery and choose **Unrestricted**. In ntfy itself, *Instant delivery* must be on. Until a wake-up works again the device checks in every 30 minutes.
- **The push app "hasn't been connected to its server for a day" (ntfy answers 507):** ntfy on the device has no connection to its server, so nothing can reach it. Open ntfy on the device and wait until it no longer says that it is reconnecting, set its battery use to **Unrestricted**, and press **Wake** again. Themis registers with ntfy again by itself at the device's next check-in. With a ntfy server of your own, ntfy also needs read and write access to topics that start with `up`.
- **Quiet or Missing:** is it charged and on the internet? Can it open the server's address in a browser? Behind a proxy, `/api/device/` must be reachable without a sign-in.
- Some makers stop apps in the background. On the device, **Admin**, **Control** has a button *Keep running in the background*.
- **Admin**, **Status and sync** on the device shows each step of the last sync with its error.

## Setting up

| Message | What to do |
| --- | --- |
| There are already some accounts on the device | Remove every account, restart, wait two minutes, try again |
| The device has several users or a work profile | Remove them first; add users afterwards in the web app |
| The browser can't use USB devices | Use Chrome or Edge on a computer, or the commands |
| The device is busy or not found over USB | Run `adb kill-server` on the computer; accept *Allow USB debugging* on the device |
| The code has expired | Each works once, for 30 minutes. Make a new one |
| Android won't install the app from the GitHub release | It isn't signed. Upload it under [Agents](agents.md) and install it from your server |
| No Android app has been uploaded | Upload it under [Agents](agents.md) |
| Windows protected your PC | **More info**, **Run anyway** |

## The device says it can't verify its server

Something else answered in the server's place: a hotel or school sign-in page, another server at the same address, or a server restored from an old backup. The rules stay as they are. If you moved the server, take its data folder along; the address can be changed on the device under **Admin**, **Reconnect**.

## The app doesn't update

The device's **Status** says why.

- **Android refuses it, because Google doesn't know who made this app:** register the app's name with Google, or let the app use the device's own wireless debugging ([Name of the Android app](agents.md#name-of-the-android-app)).
- **The app may not use the device's own wireless debugging:** connect the device by cable in your home Wi-Fi, open **Add device › Set up over USB** and choose **Turn on everything else**.
- **Wireless debugging isn't allowed in the Wi-Fi:** the same, in the Wi-Fi the device is mostly in.
- **Signed with a key the app doesn't accept,** or **This server can't update the app on this device:** the app came from somewhere else. [Set it up again by cable](add-a-device.md#moving-a-device-to-the-new-app).
- **A second app like this one is on this device:** another server's app, or an old one. The app with full control switches it off by itself; uninstall it if you don't need it.

## I can't sign in

- Forgotten password: another administrator resets it, or on the server `sudo -u themis themis user reset-password <name>`.
- *Too many attempts*: wait some minutes.
- Single sign-on fails: sign in with a password and look at **Settings › Sign-in**, which says what is wrong.

## I forgot the PIN of a device

It is in the web app: the device's **Actions** tab, **Show PIN**.

## No notifications arrive

Press **Send test** in the target. A target that failed shows the reason. Check its events, quiet hours and lowest urgency. A browser must be allowed to show notifications in the system's settings, too. For an address on your own network see [`security.allowPrivateFetch`](configuration.md#security).

## A game doesn't load or looks wrong

The device's **Status** names games that its *Android System WebView* is too old for; update that in Google Play. A game that crashes can be skipped for free.

Under **Try** or **Replay** a game that stays on *Loading* usually means that you opened the web app at another address than the server's `publicUrl`. Use that address ([Configuration](configuration.md#address-and-tls)).

## The server doesn't start

Read its log: `journalctl -u themis -n 50`, or `docker compose logs themis`. It names the key or file that is wrong. If the data folder is broken, [restore a backup](command-line.md#restore).

## Report a problem

Open an issue on the project's GitHub page with the versions from **Settings › Updates** and the device's **Status**. Remove names and addresses first.
