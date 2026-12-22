# The iPhone and iPad app

It can only be built on a Mac, and **nobody has built or tried it yet**: it was written without one. What runs on other systems is tested: the agent against a real server (`bridge/`) and the rules that hold while the app is closed (`Rules/`). `make test-ios` runs both. Expect small fixes at the first build in Xcode. How it works and what it can't do: [platforms.md](../../docs/spec/platforms.md#ios-and-ipados).

## Build

1. An Apple developer account in the paid program. A free one may not use Family Controls. For your own devices, connected to the Mac or registered with the team, the development permission is enough; Xcode sets it up. For TestFlight or the App Store ask Apple for [Family Controls (distribution)](https://developer.apple.com/contact/request/family-controls-distribution), once for the app and once for each of its three extensions.
2. A Mac with Xcode 26.5 or newer, Go, Node, and XcodeGen (`brew install xcodegen`).
3. `TEAM_ID=ABCDE12345 BUNDLE_ID=org.example.family APP_NAME="Family" ./build.sh d26.12.220900 project`, then open `Agent.xcodeproj`, choose the device and run. Without `project` it makes an archive for Xcode's Organizer.

A build for registered devices runs for a year, then it has to be installed again.

## Folders

| Folder | What |
|---|---|
| `bridge/` | Go: the agent of the Windows app (`../windows/core`) with a surface that gomobile turns into `Bridge.xcframework` |
| `Rules/` | Plain Swift: works through the plan and counts time while the app is closed |
| `Shared/` | For the app and its extensions: files, Screen Time, texts |
| `App/` | The app: the child's pages in a web view, permission, choosing apps |
| `Monitor/` | Extension the system starts when a rule begins or use passes a mark |
| `ShieldText/`, `ShieldTap/` | Extensions for the page over a blocked app and its buttons |
