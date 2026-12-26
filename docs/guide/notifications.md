# Notifications

A **target** is one place where messages go: a browser, an email address, a chat. There are two kinds, set up the same way:

- **For the whole household**, under **Settings › Notifications**. Everyone who manages notifications can change these.
- **Your own**, under your name, **Personal settings › Notifications**. Only you see them.

![Notification targets](images/notifications.webp)

You are only told about children you may see.

## This browser

**Notify this browser** makes the browser you are using a target. Messages arrive while the page is closed, and those about requests have buttons to answer at once. On an iPhone or iPad, add the web app to the home screen first and open it from there. Do it once on each computer or phone.

## Targets

![Adding a target](images/notify-target.webp)

- **Service:** 24 of them, from email and ntfy to Discord, Telegram and Matrix. [Notification services](notification-services.md) says what each asks for and where to find it.
- **Send these:** the events below.
- **Quiet hours:** nothing is sent between these times.
- **Lowest urgency:** leaves out what matters less. *High* is only emergencies and safety warnings.
- **Language:** messages come in the language you choose. What people typed, such as a reason, isn't translated.
- **Send test** tries it. If a message couldn't be delivered, the list shows the reason.

## Events

| Event | When | Urgency |
| --- | --- | --- |
| Time request, App install request, Chore ticked | A child asks or has done a chore | Normal |
| Emergency call | A child called an emergency number. Call rules are off for 2 hours | High, ignores quiet hours |
| Device went quiet | A device didn't make contact when it was due ([how long](configuration.md#alerts)) | Normal |
| Control level dropped | The app lost permissions it needs, for example because a child turned accessibility off | High |
| App update blocked | A device can't install the new version of the app ([why](troubleshooting.md#the-app-doesnt-update)) | Normal |
| Second device app found | Another server's app is on the device too. The one with full control switches it off | Normal |
| Overuse warning | Devices that were offline went past a limit together | Normal |
| Clicked through learning games | Time was taken back ([why](learning.md#children-who-click-through)) | Normal |
| Temporary window started | Somebody changed the rules for a while, here or on the device | Low |
| Arrived at a place, Left a place | See [Places](places.md) | Normal |
| Weekly summary | Sunday evening: time used and earned | Normal |
| New version of the server | For administrators ([Updates](updates.md)) | Normal |
| Device waiting to reconnect | A device the server forgot wants to come back | Normal |
| Device could not verify the server | Something else answered in the server's place | High, ignores quiet hours |
| Device close to lock-out expiry, Device released | A device had no contact for a long time ([Anti-lockout](server-settings.md#anti-lockout)) | Ignores quiet hours |
