# Personal settings

Under your name at the top right. They are yours alone.

![Personal settings](images/personal.webp)

- **Language:** English, French, German or Italian, or that of the browser. This help is in English only.
- **Theme:** the page wears a theme while you point at it in the list. **Automatic** is light or dark like your device.
- **Time zone** for dates and times in the web app. Rules on a device follow the device's own.
- **Name and email.** The email links your account to single sign-on.
- **Notifications:** your own [targets](notifications.md).

## Sessions and password

**Sessions** lists the browsers where you are signed in. **Sign out** ends one, for example on a phone you lost. **Change password** asks for the current one. People who sign in through an identity provider change it there.

## Access tokens

Let scripts and other programs use the [API](api.md) as you. Give each its own name, so that you can revoke one without the others.

![Access tokens](images/tokens.webp)

- The token is shown **once**. Copy it then.
- **Permissions** narrow it down; empty means everything you may do. It can never do more than you.
- **Expires:** a short life limits the harm if it leaks.
- **Revoke** stops it at once.
