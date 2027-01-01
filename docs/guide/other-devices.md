# Devices

Open your board on a phone or on another computer: look at what the agents do, answer them, merge their work, and write new tasks. Wallfacer runs on your computer as before, and nothing goes through a server of anybody else.

## Connect one

1. On the computer on which Wallfacer runs, open **Settings › Devices**. Under **Address**, choose how the device finds this computer; see [below](#connection).
2. Press **Show code** and point the camera of the phone at it. The phone opens the board.

On a device without a camera, open the address that is shown beside the code, and enter the code there.

A code is good for one device and for ten minutes. The browser of the device remembers that it is connected, so connect the browser that you want to use. The same address in another browser of the device, or in a private window, asks for a code again.

**A connected device can do all that you can do on the computer**, which includes starting agents and opening a terminal. Connect your own devices only. For other people there is the [board of a team](team.md).

## On a phone

The bar at the foot of the window has an icon for each main page: a bell for **Inbox**, a folder for **Projects**, cards for **Board** and a calendar for **Schedule**. The number at the bell says how much waits for you. **Projects** lists your [projects](projects.md) as the sidebar of a computer does, with the number of each. The three lines are **More**, with everything else: Ideas, the Library, Plan, Shipping, the settings, the branches, the other workspaces, the search and **New chat**. The round **+** beside the bar adds something to the open page, such as a task, a project or an event. The arrow at the top left leads back to the view before.

While a project is open, the bar has its parts: a speech bubble for **Chat**, cards for **Work**, a page for **Plan** and a notepad for **Notes**. The arrow at the top left leads back to the list of projects and the other pages.

The bar is away while you read or write one thing, such as a task, a spec, a file or a note. The arrow at the top left leads back. **…** at the top right has what else can be done on the page, and opens the terminal.

You write at the foot of the window, right above the bar: a new note, a message in a chat, a reply to a task, a comment, the text of a task. **+** has what can be added, such as a file, and the button at the right sends. While the keyboard is open, the field is on top of it and the bar is away.

A search or a filter is behind its icon in the bar at the top.

The board is one page that begins with the tasks that wait for you; see [Columns](board.md#columns).

## Connection

| Choice | From where | Encrypted |
|---|---|---|
| **IP address** | The same Wi-Fi or office network | No |
| **Hostname** | The same, on a Mac. The name stays when the number of the computer changes; some Android phones do not find it | No |
| **Tailscale** | Everywhere, when Tailscale runs on both. Offered when it runs on this computer | Yes |
| **Custom** | What you have set up, such as a tunnel | If it begins with `https` |

Without encryption, others in the same network can read along. That is fine at home, and not in a café.

Your computer has to be on, and Wallfacer has to run. It [keeps the computer awake](configuration.md#execution) by itself.

A device belongs to the address under which it was connected. After a change of the address, connect it again.

## If the page does not open

- **The computer lets nobody in.** macOS asks whether Wallfacer may accept connections; allow it. On Windows and Linux, allow the port in the firewall.
- **The device is in another network**, such as a guest Wi-Fi or the mobile network. Tailscale works there.
- **Wallfacer listens only on the computer itself**, because it was started with an address such as `-addr localhost:8080`. **Settings › Devices** then shows the command to start it with instead.

## Custom address

A tunnel or a proxy has to pass on the name under which it was asked, in `Host`, or say with `X-Forwarded-For` that it passes something on. Most do both. One that does neither makes every visitor look like somebody at your computer, and they would get in without a code.

`tailscale serve 8080` gives your computer an address with `https` in your Tailscale network. Enter it as the custom address if you want to use the microphone or the notifications of the browser on the phone: browsers allow them only on encrypted pages.

## Links in Slack

Once a device is connected, each notification that [Slack](configuration.md#slack-while-you-are-away) gets has a link that opens its page on the device. The address in it is the one that you have chosen under **Address**. If Slack opens the page in a window of its own that asks for a code, have Slack open links in your browser; that is one of its settings.

## Shut one out

**Remove** in **Settings › Devices** shuts a device out at once, also when it is lost. The page that it has open shows nothing new from then on. What it had loaded before can still be on it.

A [backup](backup.md) does not have the devices in it. Connect them again after you have restored one.
