# Dashboard

The page you land on: what is happening now, and what waits for you.

![The dashboard](images/dashboard.webp)

- **Quick actions** do one thing for one child, several, or all of them. Choose the children (**All** picks everybody), then press:
  - **Extra time now**: 15 minutes, 30 minutes or an hour more. It adds to a time limit that is running, also past its end, and ends after 30 minutes without use. Where the apps are locked, it opens them for that long.
  - **Change the rules for** a while: choose how long, then **No limit**, **Time limited** (and how much screen time) or **No access**. It starts at once and beats every schedule. *No access* closes everything except software groups that a policy sets to [Always](groups.md#software-groups). With *Time limited* the child can't earn time or spend banked time meanwhile; to allow that, use [Change the rules for a while](children.md#time) on the child. A child has only one such change at a time: a new one replaces the one that runs. Extra time replaces a *No access* too, and the usual schedule follows it.
  - **Back to the usual rules** ends the changes early. It shows when a child you chose has any.
  - **Send a message** to the device each of them is using at that moment. The window names those devices, and the children who are using none and won't get it.
  - **Set the volume** once on the device each of them is using, from 0 to what the rules allow. **Vol** on a child's card does it for one child.
- **Set up** shows an administrator what is left of [the setup](getting-started.md#the-setup) on a new server, until it is finished.
- **Counts** of children, devices and policies open their pages. Under the children a bar shows how many are on a device now, and under the devices how many are awake, asleep or missing. Policies are the ones you made; the default policies every household has are not counted.
- **Right now** has a card for each child: the device in use and the app in front, the time left, what is in the bank, time used today beside what is usual (the average of the days they used a device in the last week), and any changed rules with their end. The **+** button gives that child time at once.
  - **Time left** has one bar. While time is limited, yellow is the part already used. All red means *No access* or that the time is used up, with 0 minutes left. An empty bar with a green frame and ∞ means *No limit*. A piggy bank beside the time says how much of it is banked time.
  - While nobody uses a device, the time left comes from the schedule and what the devices sent last. It is missing for a child without a device.
  - **Msg** writes to the device the child is using. **View** opens its [live screen](devices.md) to watch; if the child uses more than one device, you choose which. Both are grey while the child uses none, and iPhones and iPads can't show their screen.
- **Devices** below have a bar for the battery and a badge that says whether each is [in touch](devices.md).
- **Requests** from children can be approved or refused right here ([Requests](chores-and-requests.md#requests)).
- **Waiting to reconnect** shows devices that ask to come back, for example after *Force delete*. Approve only a device you know.
- A warning appears when a scheduled backup is overdue.

The page keeps itself up to date; there is nothing to reload. **Asleep** isn't a problem: the screen is off and the device saves its battery. **Quiet** means that it didn't make contact when it should have, and **Missing** that this was more than a day ago.

You see only the children and devices linked to your permission groups.
