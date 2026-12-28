# How rules work

Everything a child may or may not do comes from three layers.

1. **Policy groups** are the building blocks: a group of apps, a list of websites, a schedule, a place, a Wi-Fi network.
2. **Policies** put them together with settings.
3. **Children and devices** have policies, in an order you choose.

Because groups are shared, a change in one place reaches everyone who uses it. The group *Video apps* can be blocked in one policy and limited to 30 minutes in another.

## Who decides

For a child on a device, Themis asks the policies in this order and takes **the first answer**:

1. The **child's policies**, from top to bottom. They follow the child to every device.
2. The **device's policies**, from top to bottom. They stay with the device, whoever uses it.
3. The **default policy** for the device's system. It has an answer for everything.

A setting that is **Unset** has no answer, so the next policy is asked. Set only what a policy is about and leave the rest unset.

> **Example:** Alex has the policy *School child*, which sets SafeSearch on and says nothing about USB debugging. The living-room tablet has *Family tablet*, which blocks USB debugging and sets SafeSearch off. On that tablet Alex gets SafeSearch (from the child) and blocked debugging (from the device).

When nobody is signed in on a shared device, the child's policies are left out.

A policy can also apply [only when triggered](policies.md#triggers), for example in the car. It is skipped the rest of the time and keeps its place in the order.

## How groups are read

- **Apps, websites, phone numbers, hardware and Wi-Fi:** the links of all policies form one long list in the order above. The first group with a match decides: **Allow** or **Deny**, and for apps **On schedule**, **Always**, **Limit** or **Deny** ([what they mean](groups.md#software-groups)). Put an exception above the rule it is an exception to.
- **What no group matches** follows the setting for the rest, such as *Apps not in any linked software group*. Leave it at allow and block a few things, or set it to block and allow a few things.
- **Schedules:** those of all policies count together, in the order above. Where their windows overlap, the first one decides what is open, and time used counts in each of them ([Overlapping windows](time-and-bank.md#overlapping-windows)).
- **A temporary window** beats every schedule, and a **pause** switches all rules off for a while ([Change the rules for a while](children.md#time)).

## What is never blocked

Emergency numbers, the home screen, the phone's dialer and the Themis app itself. Which home screen an Android device shows is a [setting of its own](home-screen.md). After an emergency call, all call rules are off on that device for 2 hours and parents get an urgent message.

On Android a push app that wakes the device, such as ntfy, always keeps running in the background and connected, even with no time left, when its group is denied or when you suspend it. Your rules still decide whether the child can open it. With full control the child can't uninstall it either, nor stop it or turn it off on Android 11 and newer; you can remove it from the device's **Apps** tab. With Firebase set up the device doesn't need the push app, and it is an app like any other.

## See what applies

**Reports › Policy** answers "why can't Alex open this?" for a child, a device and a moment. It shows every setting with the policy it came from, tests an app, a website, a number or a network, and lists what the device can't do ([Reports](reports.md#policy)).

![What applies to a child on a device](images/report-policy.webp)

## When changes arrive

A change reaches a connected device within seconds. A sleeping one is woken if it has a push service, about a minute after your last change; otherwise it gets the change at its next check-in or when the screen comes on ([Let the server wake it](add-a-device.md#4-let-the-server-wake-it)). Without internet a device keeps following the last rules: it holds 8 days of them and then repeats that week.

If somebody turns Wi-Fi off, an Android device with full control helps itself: after 24 hours without contact, with at least 30 minutes of use, it turns Wi-Fi on for up to 30 minutes to catch up, once a day, and then off again.

## If the server is gone

A server that disappears must not lock a child out for good. After 90 days without contact a device lifts its rules by itself and offers to reconnect or to be let go. You are told 30, 14, 7 and 1 days before. The time, and whether it should stay locked instead, are under [Server settings](server-settings.md#anti-lockout).
