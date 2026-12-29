# Getting started

This page goes from an empty server to a first device with rules. If the server isn't running yet, start with [Install the server](install.md).

## Sign in

Open the server's address in a browser. The first visit asks for a username, a display name and a password, and makes the first **administrator**. After that the page asks you to sign in.

![The sign-in page](images/login.webp)

- A **single sign-on** button appears when an administrator has connected an identity provider ([Sign-in](sign-in.md)).
- After 5 wrong passwords the account or address has to wait. An administrator can set a new password for you under **Settings › Users and groups**; on the server itself, [`themis user reset-password`](command-line.md) does the same.
- This help can be read without signing in.

The web app can be installed like an app: use **Install** or **Add to Home Screen** in the browser's menu.

## The first evening

1. **Add a child.** Open **Children** and press **New child**. A name is enough. Set the **grade** if the child may earn time with learning games ([Children](children.md)).
2. **Get the app ready.** Upload the Android or Windows app of the release under **Settings › Agents** ([Agents](agents.md)). This is needed once per release.
3. **Add a device.** Open **Devices**, choose the system and press **Add device** ([Add a device](add-a-device.md)). Then open the device's **Rules** tab and choose who uses it.
4. **Start from a template.** Under **Policies**, press **Import or use a template** and take *Young child*, *Preteen* or *Teen*. Open it, look through the tabs and change what doesn't fit ([Policies](policies.md#export-import-and-templates)).
5. **Link the policy** to the child: open the child, tab **Rules**, and add the policy.
6. **Get told.** Under your name, **Personal settings › Notifications**, press **Notify this browser** ([Notifications](notifications.md)).
7. **Check it.** **Reports › Policy** shows what applies to the child on the device at any moment, and why.

The dashboard shows these steps until they are done.

## Finding your way

![The dashboard with the menu at the left](images/dashboard.webp)

- The menu at the left has the pages; most pages have tabs at the top. On a phone the menu is behind the button at the top left.
- **Ctrl+K** (⌘K on a Mac), or the magnifying glass, searches pages, single options, children, devices, policies, groups and this help. An option opens where it is and lights up for a moment. If several items have it, such as a policy setting, you are asked which one first. The explanation behind the **(i)** is searched too, and the arrow keys and Enter work.
- Your name at the top right opens **Personal settings**: language, theme, time zone, password and your notifications.
- You only see what your [permissions](users.md#permission-groups) allow.

### Lists

- Click a column to sort by it. The search box looks through the whole list.
- Tick rows to change several at once, for example to colour or delete them.
- Lists where the order decides something can be dragged. All others sort by name.
- **Used by** shows how many items use this one. Press the number to see which, and one of them to open it. Deleting an item lists what it will be removed from first.

### Editors

![The policy editor](images/policy-editor.webp)

- An editor opens over the page. The first tab, **General**, has the name, colour and note.
- A tab with changes is coloured. A tab with a mistake is red, and the field says what to do. Mistakes in what you type show as soon as you leave the field.
- Where something is linked, **New** makes it right there, in an editor on top.
- While you edit an item, nobody else can: they see your name and can read it. The lock ends after 10 minutes without activity; an administrator can take it over at once.
- Closing with changes asks first. Escape closes only the topmost window.

### Help

- **?** beside a title opens the help for that page, window or tab at the side. The page stays usable.
- **(i)** beside a field explains that field.
- **Help** in the menu has all of it, with search.

## Install it like an app

Open the menu with your initial at the top right and choose **Install app**. Themis then has its own icon and window. If your browser shows no question of its own:

- **Chrome or Edge on a computer:** the small install icon at the end of the address bar, or the browser's menu, *Install*.
- **Android:** the browser's menu, *Add to home screen* or *Install app*.
- **iPhone and iPad:** in Safari, *Share*, *Add to Home Screen*.
- **Firefox on a computer** has little support for installed web apps.

Browsers offer this only for an `https` address whose certificate they trust.
