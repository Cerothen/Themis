# Agents

The **agent** is the app on the devices. **Settings › Agents** holds the app files that devices install and update from.

![Agents](images/agents.webp)

- The list starts with the newest. [Versions](versions.md) explains the numbers. The **latest** version of each system is in **bold** and marked *Latest*. The one devices get is marked *Active*. The filter of the **Name** column shows one app only.
- **[Settings › Updates](updates.md#the-agents)** can get the newest apps from the release for you.
- **Upload** a file from the release: the `.apk` for Android, the `.exe` for Windows, or the `.zip` it came in. The server sees which system it is for. If it is newer than the active one, you are asked whether it should become the active one.
- **Make active** in the row menu changes it later, also back to an older one for devices you add from now on. Devices never go back to an older version.
- The active version of each system is what `https://<your server>/app` offers.
- To clear out old versions, tick them, or the box at the top for all, and press **Delete**. The active version of each system can't be ticked, so devices always have something to install.

If an upload is refused although the file is right, update the server first: an older one may not know a new kind of version.

> **Warning:** Use the release files. A debug build also accepts the test PIN 123456. The list shows **(DEBUG)** after its name.

## Updating devices

A device looks for a new active version at every check-in when its policy has [Install agent updates automatically](settings-reference.md#device). **Update the app** in the device's [actions](devices.md#actions) does it now.

The list of devices and a device's **Status** show its version. **Update needed** means it is older than the active one; **Other version** means it is newer, for example because an older one was made active again.

- Windows installs it without asking, and so does Android with full control.
- Where Android refuses the app or wants somebody to tap, the app tries other ways by itself: with root, if you gave it [during setup](add-a-device.md#2-choose-how-much-control), or over the device's own wireless debugging. That needs Android 11, the USB setup, and a Wi-Fi you allowed there, usually the one at home.
- If nothing works, a message to tap waits on the device. The device's **Status** says why, and you get a [notification](notifications.md#events). The app tries again every day, and every few hours if only the Wi-Fi was missing.

## Name of the Android app

Android and Google know an app by its package name. Every server makes one of its own, such as `app.themis.uid0f8b…`, and gives it to each Android app you upload. It also shows which server an app belongs to. **Settings › Agents** shows the name and the fingerprint of the certificate.

**Google's developer check.** From 2027 Google wants to know who made an app before Android installs it, country by country. What that means for you:

- **You set devices up over USB:** nothing to do. Installs over a cable and over wireless debugging are not checked.
- **You have a developer account with Google,** free or paid: register the package name and the fingerprint there. Devices then install and update the app like any other. A free account may limit how many devices can use it.
- **Neither:** Android has a setting for apps by unknown developers, with a waiting time of a day.

> **Warning:** Leave the name as it is. **Change the name** makes a new one, and to Android and Google that is another app: registrations and a Firebase app no longer fit, and every device has to be [moved by cable](add-a-device.md#moving-a-device-to-the-new-app) to get it. You have to type the current UUID by hand and sign in again. Devices that keep the old name go on getting updates under it, and **Go back to this name** undoes the change.

## App signing

![App signing](images/agents-signing.webp)

The apps in the GitHub releases are not signed, on purpose: Android refuses them until your server has signed them. Every app this server hands out is signed with one key, which the server makes by itself and nobody else has. Devices only accept updates signed with a key they know, or with one that such a key vouches for. Backups contain all of them.

- **Use your own key** takes a keystore (`.p12`, `.pfx`, `.jks`) or a PEM file. **Make a new key** goes back to one made here.
- **Download certificate** saves the public part, for example to make Windows computers trust the installer.

After a change of key, the old one is kept and vouches for the new one. Android 9 and later and Windows change over with their next update; Android 8 stays with the first key this server had. The page counts devices that accept neither; those have to be set up again.

> **Warning:** If you registered the app with Google, register the new fingerprint there before devices update. If somebody stole the old key, changing it isn't enough, because it still vouches: change the name as well and move your devices by cable.
