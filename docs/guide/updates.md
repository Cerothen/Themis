# Updates

**Settings › Updates**, for administrators. It compares this server with the releases of the project and can install a newer one. Updating the app on devices is separate: see [Agents](agents.md#updating-devices).

![Updates](images/updates.webp)

- [Versions](versions.md) explains the numbers.
- **Check now** looks at once. **Install** makes a backup, installs the release, and restarts the server; the web app is away for a moment. Devices keep their rules meanwhile.
- If the backup fails, nothing is installed. The download is checked against the release's checksums first.
- **New versions** chooses what happens by itself:

| Choice | What happens |
| --- | --- |
| Do nothing | Only checks when you press the button |
| Tell administrators | Looks once a day (you can change how often) and sends a [notification](notifications.md) with an **Install** button |
| Install by itself | Backs up, installs and restarts as soon as a new version is found |

During the beta every release is a preview, so **Include previews** is on. Checking sends nothing about your household.

## The web app

Open pages and the installed app notice a new version of the server, however it was installed, and load it by themselves. If you are in the middle of something, a message offers **Update now**; otherwise the page waits until you go to another page or have finished. Nothing you typed is lost unless you choose to update.

## When it can't install

| Installed as | What to do |
| --- | --- |
| .deb or the install script | Works. A small helper that runs as root does the installing |
| A program in a folder of your own | Works if the server may write to that folder |
| Docker | Pull the new image and create the container again. The page says so and still tells you about new versions |

An older version can't read a newer database. To go back, install the older version and [restore](command-line.md#restore) the backup made before the update.

On the server itself, [`themis update`](command-line.md#update) does the same. Updates from the web app can be turned off in the [configuration](configuration.md#updates).
