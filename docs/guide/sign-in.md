# Sign-in

**Settings › Sign-in**, for administrators. Built-in accounts always work, and each person can add a [second step or passkeys](personal-settings.md#second-step) to theirs; here you add single sign-on. Changes count at once.

![Sign-in settings](images/sign-in-settings.webp)

Either single sign-on or forward auth can be on, never both: turning one on turns the other off. If the page says that the configuration file sets the other one, turn it off there first.

> **Note:** If the server's [configuration file](configuration.md#auth) sets one of these, the page shows it and it can only be changed there.

## Single sign-on

Works with any OpenID Connect provider, such as VoidAuth, Authentik, Authelia, Keycloak or Google.

1. At your provider, add an application (a *client*) of the type web, and register the **Redirect address** that this page shows.
2. Type in the **Issuer address**, the **Client ID** and the **Client secret**. The issuer is the provider's address, the one with `/.well-known/openid-configuration` behind it.
3. Press **Test**, save, and sign in once in another browser window.

| Setting | Meaning |
| --- | --- |
| Create an account at the first sign-in | Otherwise only people who already have an account get in. New accounts can do nothing until they are in a [permission group](users.md#permission-groups) |
| Link to the account with the same email | Only for addresses that the provider says are verified. Set your own email in your account first |
| Allowed email domains | Only addresses that end like this. Empty allows all |
| Sign out of the provider, too | Signing out here ends the session there as well |
| Text on the sign-in button | What the button says |
| Scopes and claims | The usual names are filled in. Change them only when your provider uses others |

If the provider is down, built-in accounts still work. Keep one administrator with a password for that day.

### Groups from the provider

If the provider sends the names of a person's groups, a permission group can follow one of them: put its name into **Identity provider group claim** of the group. Membership is brought up to date at each sign-in.

## Forward auth

For a reverse proxy that signs people in and passes the name in a header, as Authelia, VoidAuth and others do. Accounts are made at the first visit, with no permissions.

> **Warning:** Anyone who can reach the server from the **addresses of the proxy** can sign in as anybody. List the proxy only, never your whole network.

The devices' part of the server must stay reachable without a sign-in: let the proxy pass `/api/device/`, `/app` and `/healthz`.
