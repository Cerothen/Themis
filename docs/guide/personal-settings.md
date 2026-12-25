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

## Second step

An account that signs in with a password can ask for more than that. It is under **Sessions**, and worth doing for every administrator: whoever knows the password alone then can't get in. Give your password once to change anything here.

- **Authenticator app:** scan the picture with an app such as Aegis, 2FAS or Google Authenticator and type in the code it shows. Signing in then takes the password and a code.
- **Passkeys:** your phone's or computer's fingerprint, face or screen lock, or a security key with a PIN. **Use a passkey** on the sign-in page needs no password at all. A passkey belongs to the server's web address, so it can't be given away to a copied page, and it is lost when the address changes. It needs HTTPS and a name such as `family.example.org`, not a bare IP address.
- **Recovery codes** appear once, with the first of these. Each signs you in once when the phone is gone. Keep them on paper or in a password manager.

Switching the second step on signs out your other browsers. If phone and codes are both lost, another administrator can turn it off for you ([Users](users.md#accounts)), or the [command line](command-line.md) can. People who come from an identity provider set this up there.

## Access tokens

Let scripts and other programs use the [API](api.md) as you. Give each its own name, so that you can revoke one without the others.

![Access tokens](images/tokens.webp)

- The token is shown **once**. Copy it then.
- **Permissions** narrow it down; empty means everything you may do. It can never do more than you.
- **Expires:** a short life limits the harm if it leaks.
- **Revoke** stops it at once.
