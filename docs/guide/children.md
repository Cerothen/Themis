# Children

A child is a person with rules, a grade, a time bank and a sign-in. Rules, time and learning belong to the child and follow them to every device.

![The list of children](images/children.webp)

**New child** needs only a name. Click a child to open the editor; each tab is described below.

To tell several children something, tick them and press **Send a message**, or use the [dashboard](dashboard.md); for one child it is in the **⋯** menu of the row. The message goes to the device each child is using at that moment. The window names those devices, and the children who are using none and won't get it.

**General** has the name, colour and note, a picture or symbol, the school **grade** (JK to 8, about 4 to 14 years) that sets how hard learning games are, and three aids that games follow: *Reduce motion*, *Color-blind friendly* and *High contrast*.

## Time

![Time of a child](images/child-time.webp)

- **Used today** counts all devices together. **In the bank** is time saved for later.
- **Give now** adds minutes to the window that is running, or opens the device for that long when it is locked. **Add to bank** adds to the savings. **Take now** and **Take from bank** do the opposite; *Take now* needs a running time-limited window. A balance never goes below 0.
- **Change the rules for a while** starts a temporary window from this moment, for the time you type. It beats every schedule until it ends, on every device. Only one runs at a time: a new one replaces it, and the old one doesn't come back. Extra time given during *No access* replaces it as well. With *Time limited* you also choose whether the child may earn time and spend [banked time](time-and-bank.md#the-bank) meanwhile; both are off until you turn them on. For several children at once use the [dashboard](dashboard.md).

| Access | Use it for |
| --- | --- |
| No limit | A long drive, a sick day. Only time is unlimited: blocked apps, sites and settings stay blocked |
| Time limited | An extra hour of screen time, counted |
| No access | Dinner, homework. Software groups that a policy sets to [Always](groups.md#software-groups) still open |
| Rules paused | Nothing applies: blocked apps, sites and settings all open. Only removing the app stays blocked |

How time is counted is in [Screen time and the time bank](time-and-bank.md).

## Rules

- **Child policies**, in order. The first one that has an answer decides ([How rules work](how-rules-work.md)). Drag to change the order; **New** makes a policy right here.
- **Earning for all windows** replaces the earning profile of every schedule window for this child ([Earning](learning.md#earning)). Leave it empty to use what each window says.

## Free-time games

Games and [game groups](learning.md#game-groups) the child finds under **Free-time games** in the app. They use screen time and earn nothing. The child picks the game and how hard it is. The policy setting [Free-time games available](settings-reference.md#games-and-learning) must be on.

## Sign-in and display

How the child signs in on devices that ask who is using them: nothing (they only tap their name), a PIN of 4 to 12 digits, a password, picking their symbol out of four, or a pattern through at least 4 dots. Symbols and patterns suit children who can't read yet.

Whether a device asks is set in its [Children](devices.md) tab, or for many devices at once with [With no child signed in](settings-reference.md#device) in a device policy.

Sign-in works without internet: the device only gets a scrambled form that can be checked but not read. Nobody can look up the current sign-in; set a new one when it is forgotten. With the policy setting [Children can change their own sign-in](settings-reference.md#device) they can do it themselves on the device.

## Data

- **Download data** saves everything collected about this child as a file.
- **Delete data** removes their history and time records for good. Settings stay.

Deleting the child does both and unlinks them from their devices. The devices themselves stay.
