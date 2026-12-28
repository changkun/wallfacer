# Other Devices

Open your board on a phone or on another computer: look at what the agents do, answer them, accept work, and write new tasks. Wallfacer runs on your computer as before, and nothing goes through a server of anybody else.

## Connect one

1. On the computer on which Wallfacer runs, open **Settings › Other devices**. Under **Where you use it**, choose how the device finds this computer; see [below](#where-you-use-it).
2. Press **Show a code** and point the camera of the phone at it. The phone opens the board.

On a device without a camera, open the address that is shown beside the code, and enter the code there.

A code is good for one device and for ten minutes. The browser of the device remembers that it is connected, so connect the browser that you want to use. The same address in another browser of the device, or in a private window, asks for a code again.

**A connected device can do all that you can do on the computer**, which includes starting agents and opening a terminal. Connect your own devices only. For other people there is the [board of a team](team.md).

## Where you use it

| Choice | From where | Encrypted |
|---|---|---|
| **In the same network** | The same Wi-Fi or office network | No |
| **In the same network, by name** | The same, on a Mac. The name stays when the number of the computer changes; some Android phones do not find it | No |
| **Anywhere, over Tailscale** | Everywhere, when Tailscale runs on both. Offered when it runs on this computer | Yes |
| **Your own address** | What you have set up, such as a tunnel | If it begins with `https` |

Without encryption, others in the same network can read along. That is fine at home, and not in a café.

Your computer has to be on, and Wallfacer has to run. It [keeps the computer awake](configuration.md#execution) by itself.

A device belongs to the address under which it was connected. After a change of the address, connect it again.

## If the page does not open

- **The computer lets nobody in.** macOS asks whether Wallfacer may accept connections; allow it. On Windows and Linux, allow the port in the firewall.
- **The device is in another network**, such as a guest Wi-Fi or the mobile network. Tailscale works there.
- **Wallfacer listens only on the computer itself**, because it was started with an address such as `-addr localhost:8080`. Start it with `-addr :8080`.

## Your own address

A tunnel or a proxy has to pass on the name under which it was asked, in `Host`, or say with `X-Forwarded-For` that it passes something on. Most do both. One that does neither makes every visitor look like somebody at your computer, and they would get in without a code.

`tailscale serve 8080` gives your computer an address with `https` in your Tailscale network. Enter that one as your own address if you want to use the microphone or the notifications of the browser on the phone: browsers allow them only on encrypted pages.

## Links in Slack

Once a device is connected, each notification that [Slack](configuration.md#slack-while-you-are-away) gets has a link that opens its page on the device. The address in it is the one that you have chosen under **Where you use it**. If Slack opens the page in a window of its own that asks for a code, have Slack open links in your browser; that is one of its settings.

## Shut one out

**Remove** in **Settings › Other devices** shuts a device out at once, also when it is lost. The page that it has open shows nothing new from then on. What it had loaded before can still be on it.

A [backup](backup.md) does not have the devices in it. Connect them again after you have restored one.
