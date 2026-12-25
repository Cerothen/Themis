# Agents

The **agent** is the app on the devices. **Settings › Agents** holds the app files that devices install and update from.

![Agents](images/agents.webp)

- The list starts with the newest. [Versions](versions.md) explains the numbers. The **latest** version of each system is in **bold**, and the highlighted row is the **default**: the one devices get.
- **Upload** a file from the release: the `.apk` for Android, the `.exe` for Windows, or the `.zip` it came in. If it is newer than the default, you are asked whether it should become the default.
- **Make default** in the row menu changes it later, also back to an older one for devices you add from now on. Devices never go back to an older version.
- The default of each system is what `https://<your server>/app` offers.
- To clear out old versions, tick them, or the box at the top for all, and press **Delete**. The default of each system can't be ticked, so devices always have something to install.

If an upload is refused although the file is right, update the server first: an older one may not know a new kind of version.

> **Warning:** Use the release files. A debug build also accepts the test PIN 123456 and keeps a log. The list shows **(DEBUG)** after its name.

## Updating devices

A device looks for a new default version at every check-in when its policy has [Install agent updates automatically](settings-reference.md#device). **Update the app** in the device's [actions](devices.md#actions) does it now.

The list of devices and a device's **Status** show its version. **Update needed** means it is older than the default; **Other version** means it is newer, for example because an older one was made the default again.

- Android with full control and Windows install it without asking.
- Android without full control shows a message to tap.

## App signing

![App signing](images/agents-signing.webp)

The apps in the GitHub releases are not signed, on purpose: Android refuses them until your server has signed them. Every app this server hands out is signed with one key, which the server makes by itself and nobody else has. Devices only accept updates signed with the key they were set up with. Backups contain it.

- **Use your own key** takes a keystore (`.p12`, `.pfx`, `.jks`) or a PEM file. **Make a new key** goes back to one made here.
- **Download certificate** saves the public part, for example to make Windows computers trust the installer.

> **Warning:** After a change of key, Android devices that are already set up keep working but can't be updated until you set them up again. Windows computers should change to the new key with their next update. The page counts both.
