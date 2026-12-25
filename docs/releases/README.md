# Releases

One file per release, named after its version, holds its notes. `next.md` collects them until then.

To release:

1. Read through `next.md` and rename it to the version: the time now in UTC, such as `s26.12.150130.md` (`date -u +s%y.%m.%d%H%M`). Commit it on `dev` **without** `[skip ci]` in the message, since that would stop the workflow.
2. Bring `main` up to `dev` and push it.

[`release-server.yml`](../../.github/workflows/release-server.yml) then runs every check, builds the packages, the apps and the Docker image, makes the tag, and publishes the notes with [`deploy/release-notes.md`](../../deploy/release-notes.md) at the end. During the beta every release is marked as a pre-release. If a check fails, nothing is published: fix it, push `main` again, and start the workflow by hand (Actions > Release > Run workflow). It takes the newest notes that have no tag yet.

Write for parents: short lists under **New**, **Improved** and **Fixed**, starting with anything they have to do themselves.
