# Screen time and the time bank

## What counts

- Time belongs to the **child**. Limits and the bank are shared by all their devices: 40 minutes on the tablet and 20 on the computer make one hour.
- Time runs while the screen is on and an app is in front. Apps allowed during no access, essential apps such as the phone, and the earning screen don't count.
- The home screen, the system's settings and other parts of the system don't count, and the child doesn't see time in them on the device. The policy setting [System apps use screen time](settings-reference.md#time-and-schedules) changes both. System apps you put in a software group with *On schedule* or *Limit* always count. An iPhone or iPad can't tell them apart.
- Free-time games count like any other app.
- **Two devices at the same moment count once.** Ten minutes with a game on the tablet and a video on the computer, both at the same time, use ten minutes, not twenty. The time left on a device can go up a little when it hears from the other one. Limits for a group of apps, and the times per app in the reports, still add up both.
- **A device nobody touches stops counting,** for example a tablet that was put down with a game open:
  - It waits as long as the device's own **screen timeout**, but at least 5 minutes, and 10 minutes when the screen is set to stay on for more than 30.
  - Three quarters of the wait are given back: with 10 minutes the child loses 2½. Time goes on with the next touch.
  - A video keeps counting, a game doesn't. Android goes by sound, Windows by programs that keep the screen on.
  - It doesn't apply while a game controller is connected, on Android also with a mouse or keyboard. Android needs the *Accessibility* permission. iPhones and iPads can't tell.
  - The policy setting [Turn the screen off when nobody touches it](settings-reference.md#time-and-schedules) also turns the screen off then, or after a time you choose. **Screen timeout** in the policy's **Device** tab sets the device's own.
- Time follows the device's time zone. Changing the clock doesn't help: the device measures with a clock that can't be set.

## Limits

Three limits can apply together, and the one that is used up first wins:

| Limit | Where |
| --- | --- |
| For a window, such as 60 minutes between 15:30 and 19:00 | [Schedule](schedules.md), window *Time limited* |
| For the whole day | Policy setting [Whole-device daily limit](settings-reference.md#time-and-schedules) |
| For a group of apps each day | Policy, tab **Apps › Software**, group with *Limit* |

The child is warned 10, 5 and 1 minutes before the end. On Android and Windows a small bar on top of every app also counts the last 5 minutes down and flashes in the last one. The child can move it out of the way. In the policy under Time, **Last minutes**, you choose when it appears and when it flashes, or turn it off.

## What is used first

| Order | Time | When it ends |
| --- | --- | --- |
| 1 | **Temporary window** you started | At the time you set. Until then only its own rules count |
| 2 | **Window time** from the schedule | With the window |
| 3 | **Extra time** you gave | When it is used up, or after 30 minutes without use. It can go on past the end of the window |
| 4 | **Banked time** the child saved | With the window. What isn't used stays in the bank |

### Examples

Sam may use the tablet for 60 minutes between 16:00 and 19:00. Bedtime follows.

- **Extra time past the end.** At 18:50 the hour is used up and you give 30 minutes. Sam can go on until about 19:20, then the tablet closes.
- **Walking away.** You give 30 minutes. Sam plays for 20 and leaves. After half an hour the other 10 are gone.
- **A new window begins.** Sam has 40 extra minutes left when an evening window with 30 minutes begins. Its 30 come off the extra time: Sam gets the 30 minutes of the window and then 10 extra. With only 20 extra minutes left, Sam just gets the 30 of the window.
- **Saved time.** The hour is used up at 18:00 and Sam takes 20 minutes from the bank. They work until 19:00. What is left then stays in the bank.

To stop extra time early, start a temporary window with *No access*.

> On iPhone and iPad, extra time goes on past the end of a window only once the app has been opened after it.

## The bank

Time from learning games goes into the **bank**, and you can add time there as well.

![Using banked time on the device](images/app-bank.webp)

- It works in windows with **Banked time may be spent here**. [Changing the rules for a while](children.md#time) has the same choice, off unless you turn it on.
- When 2 minutes or less are left, the child is asked how much to use. Nothing is taken without asking, and only what is used comes off.
- Time the child adds counts as time left right away, with a piggy bank beside it. *In your bank* shows only what is still saved.
- **Put time back** returns what isn't used yet to the bank. Time that was used can't go back.
- A window can allow earning but not the bank: the child then saves for later.

## Giving and taking time

| What you do | What happens |
| --- | --- |
| **+** on the dashboard, *Give now*, or approve a request | In a time-limited window: extra time. Otherwise: opens the device for that long, also past the daily limit |
| *Add to bank* | Goes into the bank |
| Approve a chore | Extra time if a time-limited window is running, or else the bank |

## Without internet

Each device keeps counting by itself and sends its records later. Two devices that were both offline can go past a shared limit together. Nothing goes below 0, and you get an *Overuse warning*.

Time can only be taken from today while a time-limited window is running; the bank can be reduced at any time.

Every change is kept as a record, and **Reports › Usage** adds them up by kind ([Reports](reports.md#usage)).
