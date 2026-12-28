# Other platforms: Windows, macOS, iOS

Android is the first and primary target; Windows is the second and is built; the iOS app is written but was never built on a Mac. This file explains how the Windows and iOS apps work and keeps the plan for macOS. Per-feature support is in `shared/capabilities/capabilities.yaml` (`ios`, `windows`, `macos`).

## Phones as well as tablets

The agent may run on Android phones and iPhones, not just tablets. Every screen in the app, the earning games included, lays itself out for the space it gets, from a small portrait phone to a large landscape tablet, without scrolling inside a game.

## What stays the same everywhere

- One child, one time pool, whichever device or computer they use. A user account of the computer or tablet can have a child linked to it; another child can always sign in instead.
- Devices enroll with the same token flow, key and certificate, and talk to the same `/api/device/v1` API and WebSocket.
- Every agent reports the accounts of its device (`users` in the status: a key that is never reused, name, kind, whether it is managed). The web app links a child and an app list to each. On Android each account is enrolled as a device of its own under its parent ([device-onboarding.md](device-onboarding.md#user-accounts-on-a-device)); on Windows and macOS one privileged agent serves every account and gets the links in its bundle (`device.accounts`).
- Rules bundles, ledger events and check-in intervals are platform-neutral JSON. The device's `os` field picks which capability column applies.
- Rules behaviour is pinned by shared conformance fixtures (`shared/fixtures/bundle-v2/`, inputs and expected decisions as JSON) that every agent implementation must pass.

## Windows

`agents/windows` is one Go program, `app-setup.exe`, for Windows 10 and later on 64-bit PCs.

| Part | What it does |
| --- | --- |
| `rules` | The rules engine: windows, limits, bank, apps, domains. Tested against the shared fixtures |
| `api` | The device protocol: enrolment, signed answers, sessions, the live connection |
| `tiles` | What changed on the screen since the last picture of a live view |
| `core` | Everything that isn't Windows: counting time, check-ins, commands, games, the DNS filter and the child's pages. It reaches the system through the `Platform` interface only, so it runs and is tested on any computer |
| `ui` | The child's pages (Preact). Their texts come from the Android app's `strings.xml` at build time, plus `texts.yaml` for what only Windows needs |
| `win` | `Platform` for Windows: service, helper, installer |
| `fake` | `Platform` for tests, and the real server run for them |

### Service and helper

- The **service** runs as SYSTEM and holds the rules, the keys and the server connection. Its folder `%ProgramData%\Themis` opens for SYSTEM and administrators only. Every change to Windows is written down there (`changes.json`) before it is made, so that the next start or the uninstaller can undo it. Windows starts it again when it stops, and in safe mode too.
- In each signed-in account the service starts a **helper** as that user, the same program, which shows the pages, sees which program is in front, and takes screenshots. A standard user can't end it: its process only allows that to SYSTEM and administrators. (Should WebView2 refuse to start that way, the account also gets the right to share handles with it, which weakens this.) If it goes away anyway, the service starts it again within a second or two.
- Both talk over a named pipe with a random name, open to that user only; the service checks that the process at the other end is the one it started. The helper never decides anything. A child who controlled it could hide which program is in front, so the service also looks at the running programs itself.
- The pages are served on `127.0.0.1` by the service. A window only gets answers with the key it was opened with, any other host name is refused, and every game has an origin of its own.

### Accounts

One service serves every account of the computer, unlike Android. It reports them (key: the SID) and gets a list back in its bundle: the child linked to each, an app list, and whether the account is exempt from rules. Accounts of administrators are exempt when they are first reported, because an administrator can remove any program, this one included; the web app says so. A child needs a standard account. An account without a link uses the device's default child, or asks who is there. Another child can always sign in on the page; the account goes back to its usual child when the screen is locked.

### Time and apps

- Time counts while the account is in front, unlocked and somebody uses it: without a key, the mouse or a program that keeps the screen on, it stops after the power plan's screen timeout (5 minutes at least), and three quarters of that wait are given back, as on Android ([Counting](rules-and-time.md)). A computer that sleeps doesn't count.
- When time is up, a **full-screen page** covers every monitor, on top of everything. It says why, offers earning, asking and the bank, lists the programs that are still allowed, and always has **Lock** and **Sign out**. Programs aren't closed, so nothing unsaved is lost; their sound is silenced, and after a while they are [suspended](#suspended-programs). A game that earns time stays on that page, with sound.
- A program that a parent turned off, that used up its own limit, or that isn't on the account's app list, is closed when it starts: first politely, then by force after a few seconds. The page says what was closed and lets the child ask for it.
- Programs are named by file name or the name in their version details (renaming doesn't help), Store apps by their package family name. The agent reports the Start menu programs, the Store apps, and every program under Installed apps as its folder (`C:\Program Files\Paint\*`), because it often has more program files than the one its icon opens. A software group may also hold a folder (`C:\Games\*`) or `publisher:Name`. Windows itself, sign-in, accessibility tools and Themis always run.
- Command windows and tools like the Registry Editor are closed when the child opens them. One that a game starts in passing stays.
- When the page can't come up for 20 seconds, the computer goes to its lock screen instead. Without the WebView2 runtime the page is a plain text.
- AppLocker isn't used: it needs a service that Home editions only have since version 2004, and a mistake in its rules can lock everyone out.

### Suspended programs

With `windows.suspend_covered` (on in the Default Device Policy) programs stand still `windows.suspend_after_seconds` (60) after the rules began to keep them closed, so that a game doesn't stay connected behind the page. The core decides (`Plan.Shut`, `Plan.Suspend`), `win/suspend_windows.go` does it with every sweep over the running programs.

- **Which:** programs of the account with a window of the kind that stands in the taskbar, and what they started (`toSuspend`). Not parts of Windows, what is still allowed, and what `windows.suspend_never` names. A web view goes with the program that shows it. It also happens while an allowed program is in front, but not before the page is seen when the page is wanted.
- **How:** on Windows 11 a process state change object (`NtCreateProcessStateChange`), which Windows undoes when the service ends in any way. Elsewhere `NtSuspendProcess`; what was suspended is written to `suspended.json` first, and the next start or the uninstaller resumes it. A program that uses processor time all the same is suspended again, up to five times.
- **Refused:** a program that can't be opened or keeps running, such as a game with an anti-cheat driver, loses the network through a firewall rule for its file and account (`cut` in `changes.json`) until it may run again.
- **Waking** comes before the page goes away. Everything wakes when the service stops, at an update and when the rules are lifted. Another account's programs wait until it is in front again. Before Windows signs an account out, its helper, which is asked first, has them woken so that they can save.
- **The helper** hears which programs are suspended before they are: joining the input queue of one, or reading its address bar, would stop the helper too.

### Triggers

The agent looks for what [policies with triggers](rules-and-time.md#triggers) need (`core/triggers.go`); a platform that can notice something implements `core.Senser`. On Windows the service does it all (`win/around_windows.go`). Every 5 seconds it asks what costs nothing (power, Wi-Fi, connected devices, internet), so a change makes a check at once. The Wi-Fi search is `WlanScan`, read after the 4 seconds Windows gives it; Windows 11 answers "access denied" while location is off, which the agent reports as a missing capability. The Bluetooth search is a Bluetooth LE scan, and for a device whose address is known a service lookup without cache, which a car or speaker answers without being paired or in pairing mode. Windows 11 refuses to tell the Wi-Fi's name while location is off; the name of the network from the Network List Manager stands in, without the router's address. Never tried with real Bluetooth or Wi-Fi.

### Web

- With **DNS filter**, the service answers the computer's DNS and points the network adapters to itself, whatever network they join. With the lockdown setting, the firewall also stops the child's account from asking other DNS servers.
- Browser policies in the child's account turn off encrypted DNS inside Chrome, Edge, Firefox, Brave and Vivaldi, and private windows unless allowed. Other browsers, Opera included, can be blocked with a software group.
- Web history comes from the address bar of the browser in front, read through UI Automation. It has addresses, no titles, and misses pages in the background.
- **WireGuard** uses WireGuard for Windows when it is installed; Themis doesn't bring it.

### Setting up, signing, updating

- A parent downloads the program under Add device. The server puts its address, its CA's fingerprint and a single-use ticket into it and signs it (`internal/exestamp`); or it is downloaded plain from `/app/windows` and the address and code are typed in.
- Running it asks for administrator rights once, copies it to `%ProgramFiles%\Themis`, registers the service and enrols.
- Signed with the server's own key, it is unknown to Windows, so SmartScreen says "unrecognised app" once: More info, Run anyway. Smart App Control (some new Windows 11 installs) refuses such programs until it is turned off. After setup the certificate is added to the computer's trusted publishers.
- An update is downloaded, checked against the SHA-256 and the signing certificate the server announced, and must have a valid signature by it. The new file must start (`check`) before it takes the old one's place; the service then ends with an error, so that Windows starts it again. A version that doesn't stay up for two minutes, five times, is replaced by the one before and refused from then on.
- **Removing:** from the web app, with the PIN on the computer, or by an administrator under Installed apps. A copy of the program in Windows' temporary folder ends the service, undoes all restrictions and deletes the files; Windows deletes the copy at the next restart.

### Building and trying it

- `agents/windows/build.sh <version> <file.exe> [debug]` builds it on any system. The version goes into the program as `themis-agent-version:<version>;`, where the server finds it. An upload may be the program or a `.zip` with it; the server doesn't check the version's letter, so that a new one needs no new server.
- `make test-windows` runs the engine, the agent against a real server on a computer that is only pretended, and the pages in a browser.
- A build with the tag `wine` replaces the named pipes, which Wine can't do, by local connections. With it the service, the full-screen page (as text), closing programs, policies, screenshots, updates and removal run in Wine. DNS, the firewall, WebView2, Store apps and accounts need a real Windows, and so does suspending by a state change.

- Functions that pass pointers on to Windows as numbers carry `//go:uintptrescapes`, and the pointer is written as `uintptr(unsafe.Pointer(…))` in the call itself. Otherwise Go may move or free the memory during the call, and answers get lost. `win/native_windows_test.go` proves it, in Wine too: `GOOS=windows go test -c -tags wine ./win`.
- What the service and the helpers print when they break is kept: in `%ProgramData%\Themis\agent.log`, and in `%LocalAppData%\Themis\helper.log`, with the one before as `helper.log.1`.

### Known gaps

- A standard account can change the time zone. Windows has no per-user switch for that; a change shows in the device's status.
- The computer isn't woken for a command; it gets it when it wakes. PCs with ARM processors run the program in emulation, which wasn't tried.
- A child who knows an administrator's password can remove everything.

### Installing software and the terminal

- The service runs winget from its Store package's folder, with the C++ runtime's folder in front of `PATH`, because the system account has no `winget` of its own. A package that has only an installer for one account is installed again as the signed-in user.
- Chocolatey and UniGetUI are used when they are there. `uniget.exe` needs its program running, and finds the key to it in the files of its own account, so the service can't use a UniGetUI that a person opened. It starts one of its own (`--headless`) on a pipe with a random name, in a job that ends with the service, and ends it after 10 idle minutes. Its lists of Windows' own installers and of the Store are left out. One click sets each up: winget through `Repair-WinGetPackageManager`, Chocolatey with its own script, UniGetUI through winget or Chocolatey. Packages that winget or Chocolatey list themselves are left out of UniGetUI's list.
- Where a program came from: Chocolatey notes the entries under Installed apps that a package made (`.chocolatey\<package>\.registry`), and that counts first. winget prints the name of the entry, also for programs that something else installed. Entries that neither knows are "manual". (`sources` in `win/managers.go`)
- `.msi` runs quietly, `.msix` is provisioned for all accounts, `.exe` gets the arguments given at the upload. All of it is limited to an hour and one at a time.
- The service never starts, as the system, a program that an ordinary account could have put there or changed: an uninstaller or a Chocolatey in such a place is left alone, and the parent removes the program on the computer. The same check decides whether a program counts as part of Windows. Icons, shortcuts and package descriptions are read up to a size and only from local drives, and file management doesn't go through links. (`win/guarded*.go`, `core/files.go`)
- The helper in a child's session has the child's own rights. It drops the environment variables with which its web view could be steered; closing programs and counting time are the service's work.
- The terminal is PowerShell in a pseudo console (ConPTY) as the system.

## macOS (planned)

Software: the App Store through `mas`, which installs apps the signed-in Apple account already has, and Homebrew for the rest, behind the same commands as the Windows package managers; `.pkg` files with `installer`. The terminal is a login shell in a pty.

The same Go program with another `Platform`: a launchd daemon as root, a LaunchAgent in each session, a notarised .pkg. `rules`, `api`, `core` and `ui` stay as they are. Safari history needs a Safari Web Extension signed with an Apple developer account. Screenshots need the Screen Recording permission, approved once by an administrator.

## iOS and iPadOS

`agents/ios`. Written, but never built or tried: that needs a Mac, a paid Apple developer account and a device. Its [README](../../agents/ios/README.md) has the build steps.

The app holds the same Go agent as the Windows app (`agents/windows/core`), turned into a framework by gomobile through `agents/ios/bridge`. So enrolling, certificates, the bundle, the ledger, sign-in, games and the child's pages are the same code. The pages run in a web view under a scheme of their own (`agent://`), each game under its own origin, and nothing listens on the network. iPhones and iPads have one user, so there are no accounts to report or link; a child who signs in stays signed in for the day.

**iOS stops the app soon after it leaves the screen.** Apple's Screen Time holds the rules meanwhile:

1. Whenever the agent has worked out the rules it writes a plan (`core/ahead.go`): up to 16 steps over the next four days, each with what is open or blocked and the seconds left. The last step stays in force.
2. `Shared/Enforcer.swift` puts the step of now in force (ManagedSettings) and asks to be called at each later step and after each stretch of use (DeviceActivity).
3. The `Monitor` extension is started for those moments. It counts, ends the time when it is used up and tells the child 10, 5 and 1 minutes before. `Rules/` holds this logic without any Apple framework, so its tests run on Linux.
4. When the app next runs it hands over the time that was measured, talks to the server and writes a new plan. The system also wakes it in the background when it sees fit, often a few times a day.

What follows from that:

- Changes made in the web app (more time, a pause, new rules, a message) arrive when the app next runs. A child who asked for time opens the app and gets the answer. Time used on another device counts here from then on too.
- Time is counted in steps of a minute while there is a limit of up to an hour, else up to five minutes. iOS 26 sometimes reports a mark at once; a mark that comes sooner than that much time can have passed is ignored and counting starts anew.
- **Which apps:** iOS tells no app what is installed. A parent picks the apps of each software group on the device (Admin, Choose the apps for the rules); they stay on the device as meaningless tokens. Entries of a software group are bundle IDs, which hide the app while the group is blocked. Only 50 apps and 50 websites can be named this way.
- **Permission:** with a child's Apple Account in Family Sharing a parent approves, and only a parent can undo it (reported as full control). On any other account the device's passcode is enough to undo it (reported as device admin). The agent reports a missing permission like any other.
- Not possible: names of the apps used, browsing history, screenshots, live view, remote lock, install or uninstall, calls, location while closed.
- Supervised devices with an MDM of their own could do more (single app mode, installing apps). Not planned.

**Triggers:** the Swift side (`App/Surroundings.swift`) tells the charger, the internet, the Wi-Fi (needs the entitlement *Access Wi-Fi Information* and the location permission), the name of the car or speaker that plays the sound, and Bluetooth LE devices by name. It can't list the networks in range, so `wifi_seen` is met only by the one it is on. Only while the app is in front, see [Triggers](rules-and-time.md#triggers).

## Next

The macOS agent, from the same Go code as Windows.

## Live control on Windows

Pictures come from the helper in the account, about 12 a second at most. The helper keeps the last one and gives the service only the tiles that changed ([Pictures in parts](api.md#live-view)). Each one counts as activity (`SetThreadExecutionState`), so the display stays on as long as somebody watches. The helper in the account plays mouse and keyboard with `mouse_event`, `keybd_event` and `SendInput` (Unicode, whatever the keyboard's language). `Ctrl+Alt+Del` comes from the service with `SendSAS`; Windows accepts that only while the policy value `SoftwareSASGeneration` allows it, so the service sets it for that moment and puts it back. What Windows shows on its protected desktop (the page behind `Ctrl+Alt+Del`, the question before a program gets administrator rights) no program of an account can see. The service then starts a second helper as the system on that desktop. It knows only pictures and input, takes orders from the service alone, and ends a minute after it was last needed. The lock screen stays out of reach.
