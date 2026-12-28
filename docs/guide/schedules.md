# Schedules and holidays

A schedule says when a child may use a device and for how long. Link it to a policy, tab **Time and schedules**.

![A schedule](images/schedule.webp)

## Windows

A window has days, a start, an end and a kind of access:

| Access | What happens |
| --- | --- |
| Unlimited | Use without counting |
| Time limited | Up to the minutes you give, for the whole device or for one software group, on all the child's devices together |
| No access | Only sign-in, emergency calls, the apps you name in *Apps that stay available during no access*, and software groups the policy sets to [Always](groups.md#software-groups) |

More for each window:

- **Can earn time with questions**, in the first two kinds. Choose an [earning profile](learning.md#earning).
- **Banked time may be spent here**, in *Time limited* windows: the child may take time out of the bank while it runs ([The bank](time-and-bank.md#the-bank)). With a limit of 0 minutes and this on, the child can use only what they saved.
- **Lock status bar** (Android with full control): the notification shade stays shut.

An end at or before the start runs past midnight: Friday 20:00 to 07:00 ends on Saturday morning. The window belongs to the day it starts. `00:00` as the end means midnight.

**Where windows overlap**, the policy higher in the child's list wins, then the schedule higher in the policy, then the window higher in the schedule. Only that one decides what is open. Time used counts in **every** window that covers the moment, so a child who used 40 of 60 minutes and then 10 in a window on top comes back to 10 ([Overlapping windows](time-and-bank.md#overlapping-windows)). **Outside every window** the policy setting [Outside every schedule window](settings-reference.md#time-and-schedules) decides.

Times are in the time zone of the device.

> **Example:** School days, 15:30 to 18:00, time limited to 30 minutes with earning and the bank. Weekends, 08:00 to 18:00, 90 minutes. Outside every window: no access.

## Holidays

A holiday is a range of dates that replaces the usual windows:

![A holiday](images/holiday.webp)

| Behavior | On these dates |
| --- | --- |
| Same as a weekday | Every day uses the windows of the weekday you choose, such as Saturday during school holidays |
| Unlimited | No limit all day |
| No access | Nothing all day |

A holiday only counts for schedules that link it, on their **Holidays** tab. If several cover a date, the first in that list wins. For a single day use the same date twice.

For something short and sudden use [Change the rules for a while](children.md#time) instead.
