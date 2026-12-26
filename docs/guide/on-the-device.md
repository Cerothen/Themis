# What the child sees

The app on the device shows the child where they stand, and gives a parent the most important tools with a PIN. The pages look the same on Android and Windows.

## Home

![The home page of the app](images/app-home.webp)

- **Time left**, until when, and what changes next. When apps are locked it says why.
- **In your bank**, what was **added to this session** from it, and a bar for how much can still be earned. A piggy bank beside the time left says that it holds banked time.
- Time used today on every device, and what was earned or given.
- Buttons for what is possible now: **Earn time**, **Use banked time**, **Put time back**, **Ask for more time**, **Free-time games**, **Chores**.
- **That's not me** or **Switch child** lets another child sign in.

The app can also be the device's home screen, with only the allowed apps on it: see [The home screen](home-screen.md).

## When something is blocked

![A blocked app](images/app-blocked.webp)

The page says that the app isn't available and why: not at this time, time used up, or turned off by a parent. The policy setting [Show why something is blocked](settings-reference.md#device) also names the rule. From here the child can earn time or ask for more, if the rules allow that. The phone and emergency calls always work.

Warnings come 10, 5 and 1 minutes before the time is up. In the last minutes (5, unless a parent changed it) a small bar counts down on top of every app (not on iPhone and iPad). Drag it to where it doesn't bother you. A pause sign in it means that the app in front doesn't use time.

## When it gets too loud

If a parent [limits the volume](settings-reference.md#loudest-volume-on-speakers), music, videos and games go back to the limit by themselves as soon as somebody turns them up further. Below it the volume buttons work as always. Speakers and headphones each have their own limit.

## Asking, chores, the bank

| Asking for time | Chores | The bank |
| --- | --- | --- |
| ![Asking for time](images/app-ask.webp) | ![Chores](images/app-chores.webp) | ![The bank](images/app-bank.webp) |

- **Ask for more time:** a slider, and a reason if the child wants to give one. The answer arrives on the device.
- **Chores:** *I did it* sends it to you ([Chores](chores-and-requests.md#chores)).
- **The bank:** how much of the savings to add to this session, or to put back. It is taken as it is used ([The bank](time-and-bank.md#the-bank)).
- To ask for an **app**, the child opens its page in the store, presses Share and chooses the Themis app.

## Games

![Free-time games](images/app-games.webp)

**Free-time games** shows a picture of each game. Tapping one asks for a grade, with the child's own outlined, and the grade starts the game. These games use screen time. **Earn time** starts [learning games](learning.md). Each right answer says what it earned.

## Signing in

![Who is using this device](images/app-sign-in.webp)

On a shared device each child taps their name and signs in the way you set ([Sign-in and display](children.md#sign-in-and-display)). After the next screen lock the device is back to its usual child, or asks again. If the device doesn't recognise what was typed it asks the server, in case you changed it a moment ago; a small wheel turns meanwhile. After five wrong tries within a minute everybody has to wait, whoever's sign-in it was.

To make every device ask, also one that belongs to a single child, set [With no child signed in](settings-reference.md#device) to **Must sign in** in a device policy. Android then shows no home screen and no quick settings until a child signs in or you enter the device PIN. That needs full control (*Device Owner*); with less, the sign-in page keeps coming back.

## What parents can see

![What parents can see](images/app-privacy.webp)

The app tells the child openly what is collected and for how long. Android shows one permanent notice that the device is managed. Its text changes while somebody looks at the screen or files. On Windows the icon beside the clock does the same. Other notices tell about something that happened, such as your answer to a request, and can be swiped away. Themis doesn't hide itself.

## Admin pages

Tap **Admin** at the top left and enter the **override PIN**. It is shown in the web app in the device's [Actions](devices.md#actions) tab and works without internet. It never expires: it opens the admin pages however long the device has been offline, also when [anti-lockout](server-settings.md#anti-lockout) has set in. Five wrong tries within a minute make the device wait. On a device that must sign in, the PIN opens it for 10 minutes or until the screen goes off. Temporary windows started there are in the [activity log](activity-log.md).

![Admin pages](images/app-admin.webp)

| Page | What for |
| --- | --- |
| Pause or change the rules | Pause everything for a while or until tomorrow, turn the rules back on, or start a temporary window with its own limit. During a pause everything can be used and changed, except that the app can't be removed |
| Status and sync | The server, each step of the last sync with any error, what is waiting to be sent, the rules in force, settings this device can't apply |
| Control | The control level, setting up full control, and a button for each missing permission |
| Reconnect | Change the server's address after it moved. It must be the same server |
| Stop managing this device | Ends all rules and removes the app |
| Licenses | The software the app is made with |
