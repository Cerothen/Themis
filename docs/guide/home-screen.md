# The home screen

On Android the Themis app can be the device's home screen. It shows only the apps the child's rules allow, how much time is left, and buttons for calls, chores and asking for time. It is part of the same app: the app's own pages and its icon stay as they are.

![The home screen of the app](images/app-home-screen.webp)

## Turn it on

Open a policy, tab **Apps › Home screen**, and press **Set** beside *Which home screen*:

| Choice | What it does |
| --- | --- |
| **Free choice** | Whoever uses the device picks its home screen, as Android always does. The app offers its own with **Use as home screen** on its first page |
| **Always this app** | The app's home screen, and no other can be chosen |
| **Always this app, locked down** | The same, and Android opens only the apps on it. There are no quick settings. Signing in through a browser, picking files and sharing can fail in some apps, so try it before you leave it on |
| **Unset** | The next policy decides, and in the end the default policy, which starts with *Free choice* |

It works in child policies and in Android device policies. In a child policy the home screen comes and goes with the child who signs in.

**Always this app** happens by itself on a device with full control (*Device Owner*). With less control somebody has to choose the home screen once on the device, and the app comes back whenever another one is opened; the other one can be seen for a moment. **Locked down** needs full control; without it, it is the same as *Always this app*. [What works where](what-works-where.md#home-screen) has the details.

## Which apps are on it

There is no list of its own to keep. The home screen follows the [software groups](groups.md#software-groups) of the policies:

| The app is | On the home screen |
| --- | --- |
| In a group set to *On schedule* or *Limit*, or *Always* | Yes |
| In a group set to *Deny*, or suspended by you | No |
| In no group | Yes, unless *Apps not in any linked software group* is **Always blocked** |
| One Android won't let the app block, such as some system apps | Only if a software group names it |

To choose every app yourself, set [Apps not in any linked software group](settings-reference.md#software) to **Always blocked** and link one group with the apps you want.

![The Home screen tab of a policy](images/policy-home.webp)

The **preview** on the tab shows the apps of the groups linked in this policy, with time left and without. **Add an app** opens one of those groups. The other policies of the child and the device count too, so look at a real device or at **Reports › Policy** for the whole answer.

### Apps that are closed for now

When an app's time is used up, or during *No access*, it can stay in its place in grey with a lock, and a tap says why and what the child can do. Or it can disappear until it opens again. Choose with *Apps that are closed for now*.

## What else is on it

- **Time left:** a bar that slowly empties. It changes once a minute and turns red for the last 10 minutes. Without a limit there is no bar. A tap opens the bank and today's use.
- **Call** is always the first button on a device that can make calls. Your [call rules](settings-reference.md#calling) still decide which numbers work. Emergency calls always do.
- **Chores**, **Ask for time**, **Earn time** and the others appear when the rules offer them. What doesn't fit is under **More**.
- It fits any screen, upright or sideways, and keeps the same apps in view when the device is turned.

Time on the home screen doesn't use the child's time, unless [System apps use screen time](settings-reference.md#time-and-schedules) is on.

## Another home screen while the rules are off

*Home screen while the rules are paused* names a home screen that takes over during a [pause](children.md#time). Leave it empty for the device's own. The list offers the home screens your devices have reported; a package name can be typed in as well.

With *Use it in No limit windows too* it also takes over whenever the schedule gives time without a limit. All other rules still hold there: blocked apps stay blocked. When the pause or the window ends, the app's own home screen comes back.

## If something goes wrong

- If the app's home screen fails three times within 5 minutes, the device gets its own home screen back and you get a [notification](notifications.md). The other rules stay in force. The app tries again after its next update, or when you set the policy to *Free choice* and back.
- The [override PIN](on-the-device.md#admin-pages) works from here as well: tap the name at the top left, then **Admin**.
- When you stop managing the device, it gets its own home screen back.
