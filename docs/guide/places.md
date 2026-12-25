# Places

A place is a point on the map with a radius. Link it in a policy, tab **Device › Places**, to hear when the child arrives, leaves, or both.

![A place on the map](images/place.webp)

- Search for the address or click the map; the position is filled in. The address itself is only a reminder.
- **Radius:** positions indoors are often 50 to 100 metres off, so use 150 metres or more.
- Messages go to everyone with the events *Arrived at a place* and *Left a place* in their [notifications](notifications.md).

The device must report its position: turn on [Report location](settings-reference.md#device) in the policy, and allow location all the time on the device. *Location check interval* sets how often it looks.

By default only the newest position is kept. **Keep a location history** in the policy stores the path, shown in [Reports › Location](reports.md#location).

The map comes from OpenStreetMap: your browser loads the pictures, and the server asks for addresses only when you search. Both addresses can be changed or turned off in the [configuration](configuration.md#maps).
