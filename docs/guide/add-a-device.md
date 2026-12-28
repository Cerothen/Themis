# Add a device

A tablet or phone: read on. A Windows computer: [below](#a-windows-computer).

The Android app works on Android 8 and later; most features want Android 11 or later. The web app shows which features work on each device and why others don't.

## 1. Get the app onto the device

Open **Devices › Android › Add device**. Four ways, all ending in the same place:

- **Code:** install the app from `https://<your server>/app`, then scan the QR code with it.
- **Preconfigured app:** a download that already knows your server.
- **USB:** plug the device into this computer (Chrome or Edge) and the page installs and sets up the app.
- **Commands:** copy-ready `adb` commands.

A code works once, for 30 minutes. The app package comes from **Settings › Agents**; upload the one from the [GitHub releases](https://github.com/Cerothen/themis/releases) there first. Don't install that file on a device directly: it isn't signed until your server [signs it](agents.md#app-signing).

![Adding a device](images/add-device.webp)

## 2. Choose how much control

| Choice | What it can do | Setup |
| --- | --- | --- |
| **Full** (recommended) | Blocks apps reliably, can't be removed by the child, silent updates, call blocking, files, lockdowns | The app becomes "Device Owner". No factory reset, but every account (Google, Samsung) must be removed first; add them back afterwards |
| **Standard** | Sends the child out of blocked apps, screenshots and live view, web history | Turn on Accessibility, Usage access and Device admin when the app asks |
| **Light** | Reports only; it can't block | Usage access and notifications |

For **Full** on Android 11 and later the app walks you through wireless debugging and sets itself up with no computer. Otherwise use USB or the commands. Connect the device to your home Wi-Fi before the USB setup: on Android 11 and later it then also approves wireless debugging on that network for the app, which the [terminal](devices.md#terminal) and removing the app from afar need. It is on only for the moments when it is used.

If Android says "there are already some accounts" after you removed them all, restart the device, wait two minutes and try again. Android 14 and later count accounts in the background and refuse until that is done.

**Rooted devices:** if the device has Magisk, KernelSU or APatch, the USB setup also offers the app root. You give it once, there: in Magisk choose **Forever** when it asks; in KernelSU and APatch switch the app on in their list, then press **Ask for root again**. From then on the app installs its updates with root and nobody is ever asked again. If root is refused later, the app stops using it and goes on without. A child who can open the root manager can also take the app off, so protect that app with its own password or lock.

## 3. Say who uses it

Open the device and its **Rules** tab: one child by default, or "ask" for a shared device, where each child taps their name and signs in the way set for them (nothing, PIN, password, symbol or pattern).

A device with no policies of its own follows **Policies › Defaults** for Android.

## 4. Let the server wake it

A sleeping device saves its battery and contacts the server rarely. So that a new rule, a message or "ring" reaches it at once, give it one of these:

- **Firebase** (used first when set up): fill in `wake.fcm` in the server's configuration with your own Firebase project. The device needs Google Play services and no push app.
- **UnifiedPush**: a push app such as [ntfy](https://ntfy.sh). While a device has none, its **Status** tab has the button **Install ntfy from Google Play**. Open it once on the device and let it run without battery limits. Themis finds it by itself at the next check-in, and from then on [no rule stops it](how-rules-work.md#what-is-never-blocked).

The device's **Status** tab shows which one is used under **Push wake-up**. With a push, the device checks in 20, 40 and 80 minutes after the screen went off, then every 160 minutes. Without one it checks in every 30 minutes, and commands wait until then. If two wake-ups in a row get no answer, the device checks in every 30 minutes until one works again, and the Status tab tells you ([what to do](troubleshooting.md#a-device-is-offline-or-slow-to-react)). It looks for a push app again whenever an app is installed or removed. Blocking works from the rules on the device either way, and turning the screen on connects at once.

## On the device

Tap **Admin** at the top left of the app and enter the override PIN, which is shown in the device's **Actions** tab. From there you can pause the rules, start a temporary window, see the sync state, or stop managing the device. It works offline ([What the child sees](on-the-device.md#admin-pages)).

## Moving a device to the new app

Every server gives the Android app [a name of its own](agents.md#name-of-the-android-app). A device whose app has another name, for example from another server or from before servers did this, can't be updated from here. Android lets only one app have full control, so the old one has to go first. The USB setup does that, and the device keeps its name, rules, PIN and history.

1. Upload the current Android app under **Settings › Agents**.
2. On the device, write down which accounts (Google, Samsung) it has, and remove them. If the rules don't let you, pause them first. Other Android users have to go too, with everything in them; the setup can remove them for you.
3. Turn on USB debugging, plug the device into a computer, and open its **Status** tab in Chrome or Edge: **Set up again by cable**. Or use **Add device › Set up over USB** and choose which device it is.
4. Press **Connect device**, then **Replace the app and set up full control**. The old app lets go, is removed, and the new one is installed and set up.
5. Add the accounts back, and the users in the device's **Rules** tab.

The old app lets go when the server tells it, so it needs a connection. Without one, open its **Admin** pages on the device, **Set up control**, **Release full control**, and go on with step 4.

## A Windows computer

Windows 10 or 11 on a 64-bit PC, Home included. The page needs Microsoft's WebView2 runtime; Windows 11 has it, and the installer fetches it otherwise.

1. Give each child a Windows account of the type **Standard user**. An administrator can remove any program, this one too.
2. Upload the Windows app of the release under **Settings › Agents** once. The server signs it with its own key.
3. Open **Devices › Windows › Add device** and press **Download installer**. It knows your server and works once, for 30 minutes.
4. Run it on the computer. Windows doesn't know your server's key, so it may say it protected your PC: **More info**, then **Run anyway**. With Smart App Control on there is no such choice; it has to be turned off first.
5. Open the computer in the web app, tab **Rules**. It lists the Windows accounts. Choose the child for each; an account without one uses the default child or asks who is there. Accounts of administrators have **No rules** until you change that.

![Typing the code by hand](images/windows-setup.webp)

What a child sees:

- An icon beside the clock and an entry in the Start menu open the pages: time left, the bank, games, asking for time, chores, and what parents can see.
- When time is up a page covers the whole screen. Programs stay open behind it, so nothing is lost, and are [suspended](windows.md#suspended-programs) after a minute. **Lock** and **Sign out** always work.
- A program that isn't allowed closes when it starts, and the page says why.

More about it: [Windows computers](windows.md). Good to know:

- Programs go into a **software group** by file name (`minecraft.exe`), as a folder (`C:\Games\*`) or as `publisher:Name`. The device's **Apps** tab shows what is installed.
- Command windows, the Registry Editor, Task Manager and private browser windows are closed to children unless a policy allows them.
- A standard user can change the time zone; Windows can't prevent it.
- To remove the app: **Stop managing** in the web app, the PIN on the computer, or **Installed apps** in Windows as an administrator. Every rule is undone first.

## Taking a device out

- **Stop managing** lifts every rule and removes the app. The device keeps its data.
- **Erase** resets the device to factory settings.
- **Force delete** only removes it from the server, for a device that is lost or broken. If it turns up again it asks to reconnect.
- If the server disappears for good, the rules lift by themselves after 90 days. Change that in **Settings › Server**.
