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
| Time | Counts while the account is in front and unlocked. It stops when nobody has been there for as long as the screen timeout (at least 5 minutes), and most of that wait is given back ([more](time-and-bank.md)) |
| Time is up | A page covers every screen. Programs stay open behind it, so nothing is lost, and their sound is off. After a minute they are [suspended](#suspended-programs). **Lock** and **Sign out** always work |
| Programs | One that isn't allowed closes when it starts, first politely, then by force. The page says why and lets the child ask |
| Websites | With the DNS filter the app answers the computer's name lookups. Encrypted DNS in Chrome, Edge, Firefox, Brave and Vivaldi is turned off for the child |
| Web history | Read from the address bar of the browser in front; no titles |
| Private windows, Task Manager, command windows, Registry Editor | Closed to children unless a policy allows them ([settings](settings-reference.md#windows)) |
| Screen | Screenshots, live view with sound, and control |
| Games | All of them, in the app's own window |
| Updates | Installed without asking. A version that doesn't run is replaced by the one before |

Programs are named by file name, folder or publisher in a [software group](groups.md#software-groups). The **Apps** tab of the device shows what is installed.

## Suspended programs

A minute after time is up, the programs behind the page are suspended: they stand still with everything in them, use no processor time and send nothing. When they are allowed again, they go on where they stopped.

- **Online games** lose their connection, because their server stops hearing from them. How soon depends on the game.
- **Launchers** such as Steam stand still too, and their downloads with them.
- Programs that are still allowed, such as music in an always allowed app, go on.
- A game that can't be suspended, usually because of its protection against cheating, loses its internet access instead until it is allowed again.
- A suspended program keeps its memory. In rare cases one crashes when it goes on.

The [settings](settings-reference.md#windows) are in a policy's **Windows** tab: turn it off, change the minute, or name programs that are never suspended.

## Install software

Your own installers are in the [software library](software.md). For package managers use the device's **Apps** tab, **Package managers**: search there and install.

The table on the same tab has every program once, whether it came from an installer or a package manager. **Source** says which:

| Source | Meaning |
| --- | --- |
| winget, Chocolatey | The package manager knows the program and can update and remove it. winget also recognizes many programs that were installed by hand |
| npm (UniGetUI) and the like | The package manager behind UniGetUI |
| Manual | Installed another way, such as with a downloaded installer |
| Microsoft Store, Windows | An app of the Store; a part of Windows |

A program with a new version has an **Update** button. The computer is asked when you open the tab, which can take a minute; **Get it again** asks once more.

- **winget** comes with Windows 11 and most of Windows 10.
- **Chocolatey** and **UniGetUI** aren't part of Windows. **Install** beside their name sets each up in one go. UniGetUI also reaches npm, pip, Scoop, PowerShell and more, mostly tools for programmers. For ordinary programs and games winget and Chocolatey are enough. It works in the background by itself; nobody has to open it.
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
