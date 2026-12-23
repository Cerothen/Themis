<!-- Made from shared/notify/services.yaml by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# Notification services

Every service a [notification target](notifications.md#targets) can use, what it asks for and where you find that. Secrets are stored encrypted and never shown again; leave a saved one empty to keep it.

> **Note:** An address on your own network, such as a ntfy server at home, is refused until `security.allowPrivateFetch` is on in the [configuration](configuration.md#security).

## Browser

Notifications in the browser you are using, also while the page is closed. Press **Notify this browser** on the notifications page; the browser asks for permission and everything is filled in. On an iPhone or iPad, add the web app to the home screen first.

## Email (SMTP)

Any mail server. The usual port is 587. Many providers want an app password here instead of your normal one.

| Field | Needed | Remarks |
| --- | --- | --- |
| Server | Yes |  |
| Port | Yes | A number |
| Username | Optional |  |
| Password | Optional | Kept secret |
| From address | Yes |  |
| To addresses | Yes | Several with commas between them |

## Amazon SES

An access key of an IAM user that may call `ses:SendEmail`, and a sender address verified in SES.

| Field | Needed | Remarks |
| --- | --- | --- |
| Access key id | Yes |  |
| Secret access key | Yes | Kept secret |
| Region | Yes |  |
| From address | Yes |  |
| To addresses | Yes | Several with commas between them |

## Amazon SNS

An access key that may call `sns:Publish`, and the topic it publishes to.

| Field | Needed | Remarks |
| --- | --- | --- |
| Access key id | Yes |  |
| Secret access key | Yes | Kept secret |
| Region | Yes |  |
| Topic ARN | Yes |  |

## Mailgun

The sending domain and its API key, from the domain settings in Mailgun.

| Field | Needed | Remarks |
| --- | --- | --- |
| Domain | Yes |  |
| API key | Yes | Kept secret |
| From address | Yes |  |
| To addresses | Yes | Several with commas between them |

## Mailtrap

An API token of a sending domain, from Settings, API Tokens.

| Field | Needed | Remarks |
| --- | --- | --- |
| API token | Yes | Kept secret |
| From address | Yes |  |
| To addresses | Yes | Several with commas between them |

## SendGrid

An API key with the permission Mail Send, and a verified sender.

| Field | Needed | Remarks |
| --- | --- | --- |
| API key | Yes | Kept secret |
| From address | Yes |  |
| To addresses | Yes | Several with commas between them |

## Discord

Create an application with a bot in the Discord developer portal, copy its token and invite the bot to your server. For the channel id, turn on Developer Mode in Discord, then right-click the channel and choose Copy Channel ID.

| Field | Needed | Remarks |
| --- | --- | --- |
| Bot token | Yes | Kept secret |
| Channel ids | Yes | Several with commas between them |

## Slack

Create an app in your workspace with the bot scope `chat:write`, install it and copy the bot token (`xoxb-…`). Invite the bot to the channel. The channel id is at the bottom of the channel details.

| Field | Needed | Remarks |
| --- | --- | --- |
| Bot token | Yes | Kept secret |
| Channel ids | Yes | Several with commas between them |

## Telegram

Talk to @BotFather to make a bot and get its token. Send the bot a message, then read your chat id from `https://api.telegram.org/bot<token>/getUpdates`.

| Field | Needed | Remarks |
| --- | --- | --- |
| Bot token | Yes | Kept secret |
| Chat ids | Yes | Several with commas between them |

## Matrix

An account for the messages, its access token (in Element: Settings, Help & About, Advanced) and the room id (`!…:server`, in the room settings under Advanced).

| Field | Needed | Remarks |
| --- | --- | --- |
| Homeserver URL | Yes |  |
| User id | Yes |  |
| Access token | Yes | Kept secret |
| Room id | Yes |  |

## Microsoft Teams

In the Teams channel add the workflow "Post to a channel when a webhook request is received" and copy its address.

| Field | Needed | Remarks |
| --- | --- | --- |
| Workflows webhook URL | Yes | Kept secret |

## Google Chat

In the space open Apps and integrations, Webhooks, add one and copy its address.

| Field | Needed | Remarks |
| --- | --- | --- |
| Webhook URL | Yes | Kept secret |

## Mattermost

An account that is in the team and in the channels. The channel id is under View Info of the channel.

| Field | Needed | Remarks |
| --- | --- | --- |
| Server URL | Yes |  |
| Username | Yes |  |
| Password | Yes | Kept secret |
| Team | Yes |  |
| Channel ids | Yes | Several with commas between them |

## Rocket.Chat

A personal access token with its user id, from My Account, Personal Access Tokens.

| Field | Needed | Remarks |
| --- | --- | --- |
| Server URL | Yes |  |
| User id | Yes |  |
| Token | Yes | Kept secret |
| Channels | Yes | Several with commas between them |

## Pushover

Create an application on pushover.net for the app token. The user key is on your dashboard there.

| Field | Needed | Remarks |
| --- | --- | --- |
| App token | Yes | Kept secret |
| User keys | Yes | Several with commas between them |

## Pushbullet

An access token from the account settings, and the nicknames of the devices to send to.

| Field | Needed | Remarks |
| --- | --- | --- |
| Access token | Yes | Kept secret |
| Device nicknames | Yes | Several with commas between them |

## Bark

The key the Bark app on your iPhone shows. The server address is only for a Bark server of your own.

| Field | Needed | Remarks |
| --- | --- | --- |
| Device key | Yes | Kept secret |
| Server URL | Optional |  |

## PagerDuty

The integration key of a service with an Events API v2 integration.

| Field | Needed | Remarks |
| --- | --- | --- |
| Routing key | Yes | Kept secret |

## Twilio SMS

Account SID and auth token from the Twilio console, and a number you rent there.

| Field | Needed | Remarks |
| --- | --- | --- |
| Account SID | Yes |  |
| Auth token | Yes | Kept secret |
| From number | Yes |  |
| To numbers | Yes | Several with commas between them |

## Plivo SMS

Auth id and token from the Plivo console, and a number you rent there.

| Field | Needed | Remarks |
| --- | --- | --- |
| Auth id | Yes |  |
| Auth token | Yes | Kept secret |
| From number | Yes |  |
| To numbers | Yes | Several with commas between them |

## TextMagic SMS

Your username and an API key from the API settings.

| Field | Needed | Remarks |
| --- | --- | --- |
| Username | Yes |  |
| API key | Yes | Kept secret |
| To numbers | Yes | Several with commas between them |

## Webhook (also ntfy and Gotify)

Sends a JSON object with `title`, `subject` (the same) and `message` to an address of yours. For ntfy use `https://ntfy.sh/your-topic`, for Gotify `https://your-gotify/message?token=…`. Write headers one on each line, as `Name: value`. The method is POST unless you say otherwise.

| Field | Needed | Remarks |
| --- | --- | --- |
| URL | Yes |  |
| Method | Optional |  |
| Headers | Optional | Kept secret |

## Syslog (Linux)

Writes to the log of the server itself, or to another log server with network `udp` or `tcp` and an address such as `10.0.0.2:514`. Only on Linux.

| Field | Needed | Remarks |
| --- | --- | --- |
| Network | Optional |  |
| Address | Optional |  |
| Tag | Optional |  |
