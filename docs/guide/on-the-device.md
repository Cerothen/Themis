# What the child sees

The app on the device shows the child where they stand, and gives a parent the most important tools with a PIN. The pages look the same on Android and Windows.

## Home

![The home page of the app](images/app-home.webp)

- **Time left**, until when, and what changes next. When apps are locked it says why.
- **In the bank**, time used today on every device, and what was earned or given.
- Buttons for what is possible now: **Earn time**, **Use banked time**, **Ask for more time**, **Free-time games**, **Chores**.
- **That's not me** or **Switch child** lets another child sign in.

## When something is blocked

![A blocked app](images/app-blocked.webp)

The page says that the app isn't available and why: not at this time, time used up, or turned off by a parent. The policy setting [Show why something is blocked](settings-reference.md#device) also names the rule. From here the child can earn time or ask for more, if the rules allow that. The phone and emergency calls always work.

Warnings come 10, 5 and 1 minutes before the time is up.

## Asking, chores, the bank

| Asking for time | Chores | The bank |
| --- | --- | --- |
| ![Asking for time](images/app-ask.webp) | ![Chores](images/app-chores.webp) | ![The bank](images/app-bank.webp) |

- **Ask for more time:** a slider, and a reason if the child wants to give one. The answer arrives on the device.
- **Chores:** *I did it* sends it to you ([Chores](chores-and-requests.md#chores)).
- **The bank:** how much of the savings to set aside. It is taken as it is used ([The bank](time-and-bank.md#the-bank)).
- To ask for an **app**, the child opens its page in the store, presses Share and chooses the Themis app.

## Games

![Free-time games](images/app-games.webp)

**Free-time games** use screen time. **Earn time** starts [learning games](learning.md). Each right answer says what it earned.

## Signing in

![Who is using this device](images/app-sign-in.webp)

On a shared device each child taps their name and signs in the way you set ([Sign-in and display](children.md#sign-in-and-display)). After the next screen lock the device is back to its usual child, or asks again. Too many wrong tries make it wait.

## What parents can see

![What parents can see](images/app-privacy.webp)

The app tells the child openly what is collected and for how long. Android shows a permanent notice that the device is managed, and another one whenever somebody looks at the screen or files. Themis doesn't hide itself.

## Admin pages

Tap **Admin** at the top left and enter the **override PIN**. It is shown in the web app in the device's [Actions](devices.md#actions) tab and works without internet. Every fifth wrong try locks the entry, for 30 seconds at first and up to an hour. Temporary windows started there are in the [activity log](activity-log.md).

![Admin pages](images/app-admin.webp)

| Page | What for |
| --- | --- |
| Pause or change the rules | Pause everything for a while or until tomorrow, turn the rules back on, or start a temporary window with its own limit |
| Status and sync | The server, each step of the last sync with any error, what is waiting to be sent, the rules in force, settings this device can't apply |
| Control | The control level, setting up full control, and a button for each missing permission |
| Reconnect | Change the server's address after it moved. It must be the same server |
| Stop managing this device | Ends all rules and removes the app |
| Licenses | The software the app is made with |
