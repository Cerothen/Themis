# Command line

The server is one program, `themis`. With the .deb, run commands as the service's user so that files keep their owner: `sudo -u themis themis …`. In Docker: `docker compose exec themis themis …`. All of them take the flags of the [configuration](configuration.md), such as `--config` and `--data-dir`.

| Command | What it does |
| --- | --- |
| `themis serve` | Runs the server |
| `themis user create <name>` | Makes a built-in account and asks for the password. `--name "Display name"`, `--admin=false` for one without administrator rights |
| `themis user reset-password <name>` | Sets a new password. For when nobody can sign in |
| `themis user reset-second-step <name>` | Takes away the authenticator app, passkeys and recovery codes of somebody who lost them |
| `themis backup` | Writes a backup, also while the server runs |
| `themis restore <file>` | Puts a backup back |
| `themis update` | Installs the newest release |
| `themis migrate` | Brings the database up to date and stops. `serve` does this by itself |
| `themis demo` | Fills an empty data folder with made-up data, to look around. Sign in as `demo` with `demo-demo-demo` |
| `themis openapi` | Prints the description of the [API](api.md) |
| `themis version` | Prints the version |

## Backup

`themis backup -o /path/file.tar.gz` chooses the file, `--media` includes screenshots. Set `THEMIS_BACKUP_PASSPHRASE` to encrypt it. **Settings › Server** makes them on a schedule ([Backups](server-settings.md#backups)).

## Restore

```sh
sudo systemctl stop themis
sudo -u themis themis restore --force /path/backup.tar.gz
sudo systemctl start themis
```

For an encrypted backup set `THEMIS_BACKUP_PASSPHRASE` first (with sudo: `sudo -u themis THEMIS_BACKUP_PASSPHRASE=… themis restore …`). Without `--force` it refuses a folder that already has a database. With it, the old files move to `.before-restore-<time>` in the data folder, and come back if the restore fails. Devices keep their certificates and reconnect by themselves.

## Update

`sudo themis update` installs the newest release and restarts the service. `--check` only tells, `--to <version>` takes a certain one, `--stable` leaves out previews. It makes no backup; run `themis backup` first.

## Try it without a real family

```sh
themis demo --data-dir ./demo
themis serve --data-dir ./demo
```

Open `http://localhost:8080` and sign in as `demo`.
