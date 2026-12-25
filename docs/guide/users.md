# Users and permission groups

**Settings › Users and groups** is about the adults who use the web app. Children don't have accounts here; they are under [Children](children.md).

![Users and groups](images/users.webp)

## Accounts

- **New user** makes a built-in account with a username and password. People from your [identity provider](sign-in.md) get theirs when they first sign in, if you allow that.
- **Administrator** can do and see everything, for every child, whatever the groups say. Keep at least two, so that one can help the other back in.
- **Disabled** stops somebody from signing in. What they made stays.
- **Reset password** sets a new one, signs them out everywhere and revokes their access tokens.
- **Second step** appears for those who have [one](personal-settings.md#second-step). Turn it off for somebody who lost the phone and the recovery codes.
- The **email** links the account to single sign-on when that is allowed.

Anyone who isn't an administrator can do nothing until they are in a permission group.

Somebody with *Manage users* who isn't an administrator can only give what they have themselves: no groups, permissions, children or devices beyond their own, and no changes to people who may do more.

## Permission groups

![A permission group](images/group.webp)

A group lists every [permission](permissions.md) in one table. Set each to **Allow**, **Deny** or **Unset**; the choice in a heading's row sets everything below it at once. The mark beside a permission says what it applies to:

- **Children** and **Devices**: only the children or devices linked to this group. *Lock devices* in a group with one tablet allows locking that tablet and no other.
- **Whole server**: neither, such as changing policies or server settings.

A person can be in several groups, in order. For each child, each device and the server, the first group that allows or denies a permission decides; a group that isn't linked to a child or device has no say about it. What stays unset in every group isn't allowed.

To make an exception, put a group that denies something above one that allows it, and link the same children or devices to both.

**Identity provider group claim:** the name of a group at your identity provider. Its members join this group when they sign in there and leave it when they no longer are ([Sign-in](sign-in.md#groups-from-the-provider)).

## Children and devices of a group

Members see only the children and devices linked to their groups. With an empty list they see none.

A child's devices don't come along by themselves: link a new device to every group that should see it. What a member who isn't an administrator adds is linked to their groups at once.

> **After an update:** Groups used to have children only, and their members saw the devices those children used. The update linked those devices, and everyone kept the access they had. Where people with different children shared a group, it may have made a group *Access of …* for one of them. You can take it apart once the other groups are set up the way you want. Somebody in a group that follows an identity provider gets only the denied permissions that way, so check what they can still do.

> **Example:** A grandparent looks after Alex on Fridays. Make the group *Grandparents* that allows *View children, their time and activity* and *Approve or deny requests for more time*, link Alex, and add the grandparent. They see Alex and can give more time, and nothing else. To let them lock Alex's tablet too, link the tablet and allow *Sync, lock, unlock, ring and update devices*.
