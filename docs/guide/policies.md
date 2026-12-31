# Policies

A policy is a set of settings and linked groups with a name. Children and devices have policies in an order; the first one with an answer decides ([How rules work](how-rules-work.md)).

![The policy editor](images/policy-editor.webp)

## Child policies

Follow the child to every device, whatever its system. Use them for what is about the person: bedtime, apps, websites, earning. Link them in the child's **Rules** tab.

## Device policies

Stay with a device, whoever uses it, and are made for one system. Use them for what is about the machine: Wi-Fi, blocking a factory reset, checking in. Link them in the device's **Rules** tab. The kind and the system can't be changed later.

## Default policies

Each system has one default policy. It always applies last and has a value for every setting, so it can be edited but not deleted, and nothing in it can be unset. It is the right place for what should hold for every device of that system.

## Triggers

A policy can apply **only when triggered**: while a device is connected to the car's Bluetooth, on or near Grandma's Wi-Fi, charging, or without internet. Set it up in the policy's **Triggers** tab. Default policies always apply and have no such tab.

![A policy that applies only in the car](images/policy-triggers.webp)

| Trigger | Met while the device |
| --- | --- |
| Connected to Bluetooth | is connected to that device, such as a car, a speaker or headphones |
| Can see Bluetooth | has it nearby, connected or not |
| Connected to Wi-Fi | is on the network with that name, and with that router if you give its address |
| Can see Wi-Fi | has that network in range, connected or not, also without knowing its password |
| Charging | gets power from any source |
| No internet connection | has had no working internet for 15 seconds, also on a Wi-Fi that has none |

- **Combine them:** **AND: all** needs every trigger, **OR: any** needs one. **AND/OR block** puts some of them in brackets: *connected to "Car" OR (can see "Beacon" AND no internet)*. Drag triggers and blocks where they belong, also into another block, or use the arrows. The line **Applies while** reads it back to you.
- **Find...** asks one of your devices what is around it, and fills in name and address. For *Can see Wi-Fi* it fills in only the name, because a home can have several routers with the same one. A car you can't find is often visible only in pairing mode: pair it once with the device, or type in the address from the car's own settings.
- **The place in the order stays the same.** While its triggers aren't met the policy is skipped, as if it weren't linked. While they are, it decides like any other policy at that place, so put it above the policies it should change. A bolt marks it in the lists of a child and a device, with *Active now* or *Waiting*.
- **Limits go on counting.** With 30 minutes for an app normally and 45 in the car, a child who used 38 can go on in the car and is locked out again when the trip ends.
- A child can have at most 4 policies with triggers, and a device 2.

**When a device checks.** When the screen turns on, when a locked app is tapped, and every 3 minutes while the screen is on. After a miss it tries again twice after 30 seconds and four times after 15; when all 7 checks miss, the policy ends. One hit keeps it going. Connecting, disconnecting and plugging in are noticed at once. This works without internet. Only devices that have such a policy check anything, and they search for Bluetooth and Wi-Fi only where the answer depends on it, so the battery hardly notices.

**Good to know**

- *No internet connection* alone is easy to cause: turning Wi-Fi off is enough. Put it in an AND block with something else.
- Names can be copied. An address is harder to imitate, so let **Find...** fill it in. Phones, watches and earbuds change their address when they aren't paired; cars, speakers and beacons keep theirs.
- *Can see Wi-Fi* reaches a little further than the house, up to the street or the neighbours. A hidden network has no name to see, so it only counts while the device is connected to it.
- Bluetooth or Wi-Fi that is turned off, also by another rule, can't be noticed.
- **Android** needs the permission for nearby devices (Android 12 and newer) and location, for the names of Wi-Fi networks and for every search. A device with full control allows itself both, and turns location on when a policy needs it. On others, allow them in the app under **Admin › Permissions**. Android limits how often an app may search for Wi-Fi. In between the last result counts, so a policy can go on for some minutes after the network is out of range.
- **Windows** finds everything by itself. Windows 11 hides the name of the Wi-Fi while location is off; the name under which Windows lists the network is used then. *Can see Wi-Fi* needs location to be on there, except for the network the computer is on. *Connected to Bluetooth* works for cars, speakers, headphones and phones, not for all mice and keyboards.
- **iPhone and iPad** check only while the app is open there, because iOS doesn't let it run in the background. Without a new check the policy ends after an hour. They ask once for Bluetooth and location when a policy needs them. They notice Bluetooth LE devices and the speaker or car that plays the sound, both by name only. iOS doesn't tell which networks are in range, so *Can see Wi-Fi* works there only while connected to it.

## The editor

Every tab holds one kind of rule. Related ones share a main tab, with a second row of tabs inside it:

| Tab | Inside it |
| --- | --- |
| General | Name, kind, colour and note |
| Triggers | When the policy applies: always, or [only when triggered](#triggers) |
| Time and schedules | |
| Apps | Software, Home screen, Games and learning |
| Web and calls | Web, Calling |
| Device | Basics, Hardware, Wi-Fi, Places |
| Platforms | Android, iOS, Windows, macOS |

Tabs that don't fit the policy's system aren't shown; a device policy has the tab of its own system in place of Platforms. A colour marks unsaved changes and red marks something to correct, on the main tab as well. For each setting:

- **Set** gives it a value in this policy. **Unset** hands the question to the next policy; the text underneath says what the default policy would answer.
- The badge says what the setting needs on a device, for example *Device Owner* on Android, or which system it is for. A device that lacks it skips the setting, and **Reports › Policy** says so.
- A small purple symbol (a device, or a person) marks a setting that only device policies, or only child policies, have. Point at it to read which. All others are in both.
- **(i)** explains it. [Every policy setting](settings-reference.md) lists all of them with defaults.

Linked groups are read from top to bottom. Drag them into order, and choose what each one does in its row: **Allow** or **Deny**, and for software **On schedule**, **Always**, **Limit** or **Deny** ([what they mean](groups.md#software-groups)).

A policy linked to nobody does nothing. Press the number under **Used by** in the list to see who has it.

## Export, import and templates

- **Export** in a policy's row menu saves it with the groups, schedules and earning profiles it uses as one file. Wi-Fi passwords are left out.
- **Import or use a template** makes a new policy from such a file, or from a template that comes with the server:

| Template | What it sets up |
| --- | --- |
| Little kids | JK to grade 2. After school until 18:30, 30 minutes on weekdays and 60 on weekends. Up to 15 minutes more can be earned with eight easier games, none with word problems. Only the picked games open, strict YouTube |
| Middle kids | Grades 3 to 6. After school until 19:30 (20:30 on Friday and Saturday), 60 to 120 minutes. Up to 30 minutes more with every learning game |
| Teens | Grade 7 and up. Until 21:30 (23:00 on Friday and Saturday), 90 to 180 minutes. More time comes from [chores](chores-and-requests.md#chores), not from games. The SMS app always works, and any home screen can be used |
| In the car | No time limit while the device can see the car's Wi-Fi. Enter its name in the **Triggers** tab and link the policy above the child's others |

The first three also have a software group with a few free games from Google Play. To put those on a device, link the group under [Always installed](devices.md#always-installed).

About the car: time used there still counts, so a child who plays for an hour in the car has used an hour of that day's window once home again. Anybody can give a network the same name; adding the router's address to the trigger rules that out. If the car has Bluetooth but no Wi-Fi, use that as the trigger instead.

Groups that already exist here by the same name are used as they are and not changed. The result lists what was made, what was reused, and which passwords you have to type in again.

![Import a policy or use a template](images/policy-import.webp)
