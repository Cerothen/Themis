**Update the server first, then the apps on the devices.** After the server's update, Settings › Updates offers the new Windows app: press **Get the agents**.

### New

- **Windows suspends programs when their time is up.** A game no longer keeps running, and stays connected, behind the full-screen page: a minute after time is up it stands still, and goes on where it stopped when it is allowed again. Nothing is closed. A game that can't be suspended loses its internet access instead. It is on in the Default Device Policy; a policy's **Windows** tab changes the minute, names programs that are never suspended, or turns it off. Not yet tried on a real computer.

### Improved

- **Search finds single options.** Ctrl+K, or the magnifying glass, now finds every setting by its name or explanation, opens the right page or editor and marks the option. For one that several children, devices or policies have, it asks which one. The arrow keys work too.
- **Contents in the help on phones.** The button opens the list of all documents, with the open one marked. Before, it only went to the start page of the help.

### Security

A second penetration test covered everything added since December 25. The holes it found are closed, each with a test that runs before every release. All but the last two needed a device whose app somebody had tampered with:

- A small, damaged app sent as a backup could stop the server.
- An app that was replaced by setting its device up again, or deleted, kept its open connection and could still receive commands.
- A device could protect any app on all other devices from being suspended or uninstalled.
- A device could fill the server's memory through the live view, store far too much through its connection, or swap a backup after it was checked.
- The usage report named devices, policies and Bluetooth devices to people who may only read a child's reports.
- On Windows, deleting a folder above that of Themis could take its files along.
