# Policies

A policy is a set of settings and linked groups with a name. Children and devices have policies in an order; the first one with an answer decides ([How rules work](how-rules-work.md)).

![The policy editor](images/policy-editor.webp)

## Child policies

Follow the child to every device, whatever its system. Use them for what is about the person: bedtime, apps, websites, earning. Link them in the child's **Rules** tab.

## Device policies

Stay with a device, whoever uses it, and are made for one system. Use them for what is about the machine: Wi-Fi, blocking a factory reset, checking in. Link them in the device's **Rules** tab. The kind and the system can't be changed later.

## Default policies

Each system has one default policy. It always applies last and has a value for every setting, so it can be edited but not deleted, and nothing in it can be unset. It is the right place for what should hold for every device of that system.

## The editor

Every tab holds one kind of rule. Related ones share a main tab, with a second row of tabs inside it:

| Tab | Inside it |
| --- | --- |
| General | Name, kind, colour and note |
| Time and schedules | |
| Apps | Software, Home screen, Games and learning |
| Web and calls | Web, Calling |
| Device | Basics, Hardware, Wi-Fi, Places |
| Platforms | Android, iOS, Windows, macOS |

Tabs that don't fit the policy's system aren't shown; a device policy has the tab of its own system in place of Platforms. A colour marks unsaved changes and red marks something to correct, on the main tab as well. For each setting:

- **Set** gives it a value in this policy. **Unset** hands the question to the next policy; the text underneath says what the default policy would answer.
- The badge says what the setting needs on a device, for example *Device Owner* on Android, or which system it is for. A device that lacks it skips the setting, and **Reports › Policy** says so.
- A small purple symbol (a device, or a person) marks a setting that only device policies, or only child policies, have. Point at it to read which. All others are in both.
- **(i)** explains it. [Every policy setting](settings-reference.md) lists all of them with defaults.

Linked groups are read from top to bottom. Drag them into order, and choose what each one does in its row: **Allow** or **Deny**, and for software **On schedule**, **Always**, **Limit** or **Deny** ([what they mean](groups.md#software-groups)).

A policy linked to nobody does nothing. Press the number under **Used by** in the list to see who has it.

## Export, import and templates

- **Export** in a policy's row menu saves it with the groups, schedules and earning profiles it uses as one file. Wi-Fi passwords are left out.
- **Import or use a template** makes a new policy from such a file, or from a template that comes with the server:

| Template | What it sets up |
| --- | --- |
| Young child | Short weekday sessions that can be extended by earning, a longer weekend, nothing at night, strict YouTube |
| Preteen | Limits after school and on weekends, earning allowed, no access late at night |
| Teen | No limit during the day, earning still possible, phone down overnight |

Groups that already exist here by the same name are used as they are and not changed. The result lists what was made, what was reused, and which passwords you have to type in again.

![Import a policy or use a template](images/policy-import.webp)
