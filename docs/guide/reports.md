# Reports

Five views of what happened. Choose the child, the device and the dates at the top; today is shown first. How far back they go depends on [retention](server-settings.md#retention).

The child can see in the app what is collected ([What the child sees](on-the-device.md#what-parents-can-see)).

## Usage

Screen time by day and by app, and **Time totals**: used, earned, given, spent from the bank, taken away. Choose several children to see them added up.

### Timeline

One bar for each device shows which app was open when. Point at a part of the bar for the app and the exact times. Zoom in for a closer look:

- Click an app to zoom to it, or use the buttons above the bar.
- Turn the mouse wheel with Ctrl held, or pinch with two fingers.
- Drag the bar to move earlier or later.

It opens around what happened: from half an hour before the first app to half an hour after the last. **Show everything** shows the whole days.

Under the bar, from top to bottom (point at any of them for the exact times):

| Bar | Shows |
| --- | --- |
| Thin line in the colour of the text | The child's time was running. It is missing while no limit covers the time, during a pause, and in apps that are always allowed |
| Thin blue line | The screen was on and unlocked |
| Time windows | Which window decided, all day long: red is *No access*, orange *Time limited*, green *No limit*. Different windows have different shades. One that another interrupts goes on in the same colour |
| One bar for each policy | When it applied on that device. Purple ones apply only when [triggered](policies.md#triggers); point at one to see by what |

Time windows and policies are kept from the day the server was updated, as long as the times of the apps. What triggered a policy needs an up-to-date app on the device when the policy has more than one trigger.

The table below the bar lists every time an app in view was opened and closed, with its length and the **Counted time**.

Only the app in front counts, on a screen that is on and unlocked. Apps in the background, such as music with the screen off, use no time. A device that is [left alone](time-and-bank.md) stops counting, but not while a video plays: the app stays in the timeline without the line under it.

The timeline starts with the day the device's app was updated. iPhones and iPads have none.

### Totals

The bar in each row is the app's share of all the app time shown. The last row is the total; with a filter in the table's header, it is the total of the rows that are left. **Show system** adds the home screen, the settings and preinstalled apps that have no icon. While it is off, they are left out of the totals and shares too. Preinstalled apps that a child can open, such as a browser, are always shown.

![Usage](images/report-usage.webp)

The category is what the app's maker chose, and only Android tells it; many apps have none. Search the names, or show one category, with the filters in the table's header.

Per app, the device needs *Usage access* on Android; on Windows it works by itself; iPhones and iPads give no names. The policy setting [Report time per app](settings-reference.md#software) turns it off.

## Activity

![Activity](images/report-activity.webp)

- **Websites:** domains the device looked up, how often, and how many were blocked. Needs the DNS filter. These are looked up by apps too, so not every one was visited by the child.
- **Pages visited:** addresses read from the browser, with [Record web history](settings-reference.md#web) turned on. Works in the common browsers and shows what the address bar shows, private windows included on Android.
- **Calls:** number, direction, length, and calls that rules blocked, with [Upload the call log](settings-reference.md#calling) turned on.

## Learning

Questions by day and type with right, wrong and skipped answers and the time earned, and below them **every round**: the task, the child's answer and the right one.

![Learning](images/report-learning.webp)

Above the tables choose **All rounds**, only those that **earn time**, or only **free time**. The bar beside each question type shows the share of correct (green), wrong (red) and skipped (blue).

Special results: **Revoked** (time taken back after [clicking through](learning.md#children-who-click-through)) and **Game crashed** (skipping was free).

### Replay

**Replay** opens a round exactly as the child had it: the same version of the game, grade, puzzle and settings. Its tabs show what was answered and the right answer, and let you play it. That settles "but I did it right". The bottom-left corner of the child's screen shows the version, grade and seed as well.

Free-time games may play out differently each time and have no replay.

## Policy

What applies to a child on a device at a moment, and why.

![Policy](images/report-policy.webp)

- **At:** choose a moment, such as Saturday at 20:00. Empty means now.
- **Schedule at that time** shows the window that counts.
- **Effective settings** lists every setting with its value and the policy it came from. *Not applied on this device* gives the reason, such as *Needs a higher control level*.
- **Tests:** type an app, a domain, a number or a Wi-Fi network to see whether it is allowed and which group decided.

Start here when something is blocked that shouldn't be, or the other way round.

## Location

The path on a map and the list of arrivals and departures, for children with [places](places.md) or a location history.
