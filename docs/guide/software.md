# Software

**Software** in the menu is your library of installers and store apps, with a tab for each system. From here software goes on one device or on many at once, and devices whose [software groups](groups.md#software-groups) ask for it fetch it by themselves. Seeing the page needs the permission *Upload apps and install, update or remove software on devices*.

![The software library](images/software.webp)

## Add software

Press **Upload software**, or **New** beside the software field in a device's **Apps** tab. Choose where devices get it from:

| Source | For | What to give |
| --- | --- | --- |
| File on this server | Android, Windows, macOS | An installer of up to 2 GB: `.apk`, `.apks`, `.apkm`, `.xapk`, `.exe`, `.msi`, `.msix`, `.appx`, `.pkg` or `.dmg` |
| Google Play | Android | The link of the app or its package ID |
| App Store | iPhone and iPad | The link of the app or the number in it |
| winget, Chocolatey | Windows | The package's ID |

An app that is already on an Android device can be saved here too, with **Back up to the server** in the device's **Apps** tab. See [Devices](devices.md#back-up-an-app).

An Android file says itself what it is called, its package name and version. For other systems fill in:

- **Program** or **Bundle ID:** how devices list the software once it is installed, such as `vlc.exe`. Without it the software can't be chosen in software groups, and the server can't tell whether a device has it.
- **Version:** read from an `.exe` when you leave it empty.
- **Arguments:** what keeps an `.exe` from asking questions, often `/S`; the maker's site names them. `.msi` and `.msix` need none.

**Edit** changes these later. A new file is always a new entry.

## Versions

Several versions of the same software can be kept. One is **active**: that is what devices get when a software group asks for the software. When you upload a newer one you are asked whether it becomes the active one; **Make active** in the row's menu changes it at any time. Devices that always have this software then update to it. They don't go back to an older version by themselves.

The newest version is in **bold** and marked *Latest*; the one devices get is marked *Active*. To see all versions of one software, choose it in the filter of the **Name** column. The active version can only be deleted last. Deleting takes nothing off a device.

## Install on many devices

Tick one or more rows and press **Install on devices**, or use the row's menu. Tick the devices or **All devices**, then install. The list that follows says for each device whether the command went out, or why not, such as a version of Android that is too old. A device that isn't connected starts when it next connects. The [activity log](activity-log.md) has what came of it.

If you tick several versions of one software, only one is sent: the active one, or else the newest.

## Keep software installed

To have a set of apps on a device at all times, link a software group under **Always installed** in the device's **Apps** tab. See [Devices](devices.md#always-installed).

## Windows

`.msi` and `.msix` install by themselves, an `.exe` with the right arguments too. For winget and Chocolatey the package manager has to be on the computer; see [Windows computers](windows.md#install-software). A package manager always installs the newest version, so these entries have no version of their own.

## macOS

There is no app for macOS yet. You can store installers here already, but nothing can be sent to a Mac.

## iPhone and iPad

Apple lets only a person install apps. Sending an app shows a notification on the device, and a tap opens its page in the App Store.
