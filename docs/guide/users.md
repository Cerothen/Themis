# Users and permission groups

**Settings › Users and groups** is about the adults who use the web app. Children don't have accounts here; they are under [Children](children.md).

![Users and groups](images/users.webp)

## Accounts

- **New user** makes a built-in account with a username and password. People from your [identity provider](sign-in.md) get theirs when they first sign in, if you allow that.
- **Administrator** can do and see everything, for every child, whatever the groups say. Keep at least two, so that one can help the other back in.
- **Disabled** stops somebody from signing in. What they made stays.
- **Reset password** sets a new one and signs them out everywhere.
- The **email** links the account to single sign-on when that is allowed.

Anyone who isn't an administrator can do nothing until they are in a permission group.

## Permission groups

![A permission group](images/group.webp)

A group has rules, each allowing or denying one [permission](permissions.md), and the children its members see. A person can be in several groups, in order: the first group with a rule for a permission decides. What no group mentions isn't allowed.

To make an exception, put a group that denies something above one that allows it.

**Identity provider group claim:** the name of a group at your identity provider. Its members join this group when they sign in there and leave it when they no longer are ([Sign-in](sign-in.md#groups-from-the-provider)).

## Children a group can see

Members see only these children, and the devices they use. Leave the list empty for all children.

> **Example:** A grandparent looks after Alex on Fridays. Make the group *Grandparents* that allows *View children, their time and activity* and *Approve or deny requests for more time*, choose Alex, and add the grandparent. They see Alex and can give more time, and nothing else.
