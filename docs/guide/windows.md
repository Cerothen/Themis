# Windows computers

The Windows app works on Windows 10 and 11 on 64-bit PCs, Home editions included. How to install it is in [Add a device](add-a-device.md#a-windows-computer).

> **Note:** The Windows app was tested by machine but not yet on many real computers. See the [beta notes](beta-notes.md).

![The app on Windows](images/windows-home.webp)

## Accounts

Give each child an account of the type **Standard user**. An administrator can remove any program, this one too. In the device's **Rules** tab, link each Windows account to a child. An account without a child uses the default child or asks who is there. Accounts of administrators have **No rules** until you change that.

**Add user** makes a standard account without a password; set one under **Actions** while it is signed in.

![Time is up](images/windows-time-up.webp)

## What it does

| | |
| --- | --- |
| Time | Counts while the account is in front and unlocked. It stops after 10 minutes without anybody there |
| Time is up | A page covers every screen. Programs stay open behind it, so nothing is lost, and their sound is off. **Lock** and **Sign out** always work |
| Programs | One that isn't allowed closes when it starts, first politely, then by force. The page says why and lets the child ask |
| Websites | With the DNS filter the app answers the computer's name lookups. Encrypted DNS in Chrome, Edge, Firefox, Brave and Vivaldi is turned off for the child |
| Web history | Read from the address bar of the browser in front; no titles |
| Private windows, Task Manager, command windows, Registry Editor | Closed to children unless a policy allows them ([settings](settings-reference.md#windows)) |
| Screen | Screenshots, live view with sound, and control |
| Games | All of them, in the app's own window |
| Updates | Installed without asking. A version that doesn't run is replaced by the one before |

Programs are named by file name, folder or publisher in a [software group](groups.md#software-groups). The **Apps** tab of the device shows what is installed.

## Install software

Your own installers are in the [software library](software.md). For package managers use the device's **Apps** tab, **Package managers**: **Get the list** asks the computer what it has; a package with a new version has an **Update** button.

- **winget** comes with Windows 11 and most of Windows 10.
- **Chocolatey** and **UniGetUI** aren't part of Windows. **Install** beside their name sets each up in one go. UniGetUI also reaches npm, pip, Scoop, PowerShell and more; packages of winget and Chocolatey are only listed once.
- A program that sits in a folder the child can change, such as one a child installed for their own account, may have to be uninstalled on the computer itself. Themis doesn't start such an uninstaller with its own rights, because a child could have swapped it.

Everything installs for all accounts of the computer. A program whose maker allows only one account goes into the account that is signed in.

## Good to know

- The computer isn't woken for a command; it gets it when it wakes up by itself.
- A standard user can change the time zone; Windows can't prevent it. The device's status shows it.
- Other browsers than those named keep their own encrypted DNS. Block them with a software group, or turn on [lockdown](settings-reference.md#web).
- WireGuard needs WireGuard for Windows to be installed.
- Windows may warn about the installer, because it doesn't know your server's key: **More info**, **Run anyway**. Smart App Control offers no such choice and has to be turned off first.

## Remove it

**Stop managing** in the web app, the PIN on the computer, or **Installed apps** in Windows as an administrator. Every change to Windows is undone first. If a computer gets stuck, start it in safe mode with an administrator account and remove the app there.
