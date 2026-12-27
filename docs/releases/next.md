### New

- **Policies that apply only when triggered:** while a device is connected to the car's Bluetooth, sees a Bluetooth device, is on a certain Wi-Fi or has it in range, charges, or has no internet. Combine triggers with AND and OR in the policy's new **Triggers** tab. The policy keeps its place in the order, a bolt marks it there, and used time carries over. It works without internet, on Android and Windows; iPhones and iPads check only while the app is open. Update the server first, then the apps on the devices: older apps leave such policies out.
- **Timeline in the usage report:** a bar shows which app was open when, and a line under it when the child's time was running. Zoom in down to seconds; the table below lists when each app was opened and closed. Update the server first, then the apps on the devices: the timeline starts with the update. Not on iPhones and iPads.
- **Turn the screen off when nobody touches it** (policy, **Time** tab, Android and Windows): games keep the screen on whatever the device's screen timeout says. Now it can go off anyway, after the device's screen timeout or after a time you set, at least 5 minutes. Videos and calls keep it on. Off at first.
- **Screen timeout by policy** (**Device** tab): sets how long the screen stays on, and the child can't change it. Android 9 and newer with full control, and Windows.
- **Get the latest agents with an update:** a new box under Settings, Updates and in the question before an installation. The server then downloads the Android and Windows apps of the release, signs them and makes them the active versions. The page also offers them when only the agents are newer, also in Docker.
- **Keep Wi-Fi on:** a policy setting for Android with full control and for Windows. Android 13 and newer lock the switch; older Android and Windows turn Wi-Fi back on within seconds. Android blocks airplane mode as well. It is in the policy's **Wi-Fi** tab.
- **Bluetooth on or off:** the same for Bluetooth, which a policy can keep on or keep off. It is in the **Hardware** tab. Update the server first, then the apps on the devices.

### Improved

- **The app's log is always there.** Every app keeps a log of what it does and why, not only debug builds: read it live in the device's **Logs** tab, or on Android in the admin pages under **App log**. It holds names of apps and websites, but no PINs or passwords. Update the server first, then the apps on the devices.
- **Reports open on today** instead of the last 7 days.
- **Live view needs much less data.** Android and Windows devices send only the parts of the screen that changed instead of the whole picture. Videos, games and scrolling still need about as much as before. A screen on which little moves gets sharp even on a slower connection. Update the server first, then the apps on the devices; older apps go on sending whole pictures.
- **Windows: one table for all programs.** A computer's Apps tab lists programs from Windows' own list and from winget, Chocolatey and UniGetUI together, each once, with its **Source**, the new version and an **Update** button. Programs without a Start menu entry are there too. Update the server first, then the app on the computers.
- **One bar for each child on the dashboard:** yellow is the part of the limited time already used, all red means no access or no time left, and an empty bar with a green frame means no limit. The time left and the time in the bank stand beside it, also while the child uses no device.
- **Files of a device:** type or paste a path to go straight to a folder. On Windows `C:/Users`, `/C:/Users` and `C:\Users` all work.

### Fixed

- **A tablet that was put down with a game open used up the child's time**, because games keep the screen on. Android now stops counting when nobody has touched the screen for as long as the device's own screen timeout (at least 5 minutes), and gives three quarters of that wait back. Videos that play keep counting. Needs the Accessibility permission. Windows does the same, instead of always waiting 10 minutes and giving nothing back.
- **Two devices used at the same moment count once.** A child on the tablet and the computer at the same time used up twice the time.
- **Android: time could go on while the device wasn't used.** A lock screen lit by a notification or the charger counted for the app that was open before, and so did sleep when the screen went off during a check-in. Both no longer count. Time also counts again right after the notifications were pulled down.
- **Windows:** UniGetUI failed with "The IPC API token is not available", also after opening it by hand. The app now starts its own in the background.
- **Windows:** the app could lose Windows' answer to who is signed in, or break. The page then went back to "One moment", and the computer looked signed out or disconnected on the server.
- **Windows:** the bar with the last minutes stands still on the desktop, where time isn't used. It counted down a few seconds and jumped back.
- **Windows:** the Files tab of a computer opens in `C:/Users`. It asked for a folder that only Android has. Going up to the top of a drive (`C:/`) works now; it ended in an error.
- **Web app:** a device's Actions tab offers only what its system can do. Unlock the screen and Locate were offered for Windows and always failed.
