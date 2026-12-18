# Fanar (فنار)

A small network monitor for one PC. Draw the network, see what is up and what is down.

![The map with the main firewall down, using made-up test data](docs/preview.png)

## Install

On Windows 10 or 11, paste this into PowerShell. No admin rights are needed:

```powershell
irm https://raw.githubusercontent.com/AhmedElbedfy/fanar/main/install.ps1 | iex
```

It downloads the newest `fanar.exe` from [Releases](https://github.com/AhmedElbedfy/fanar/releases), checks its SHA-256, puts it in `%LOCALAPPDATA%\Programs\Fanar`, adds Fanar to the Start menu and starts it. Run the same line again to update. Your maps stay as they are.

To install by hand, download `fanar.exe` from the newest release and put it in a folder you can write to, for example `C:\Tools\Fanar`. Or [build it](#build) yourself.

## Start

1. Install Fanar (see [Install](#install)).
2. Run it. The map opens in its own window, and a lighthouse icon appears near the clock.
3. Choose **Add a device**, **Paste a list**, **Draw it for me**, **Scan a subnet** or **Open a sample**.

Not sure what something means? Press **?** or the question mark at the top for **How Fanar works**: what it checks, how often, what each colour means and what it never does.

Closing the window does not stop monitoring. To stop it, right-click the lighthouse and choose **Quit and stop monitoring**.

**Start with Windows:** press `Win+R`, run `shell:startup`, and put a shortcut to `fanar.exe` there. Add ` -hidden` to the end of the shortcut's Target to start it without opening the window.

## The window

- **Top bar:** how many devices are down and up (click a number to list them), search, **Add device**, help, wall screen and light or dark mode.
- **Search:** type part of a name, IP address, type or note. Matching devices drop down under the box. Press Enter or click one to find it on the map. On the Devices and Alerts pages, search filters the list instead.
- **Sections on the left:** **Map**, **Devices** (every device with latency and uptime), **Alerts** (what needs attention now, then everything that changed) and **Settings**. In a narrow window they move to the bottom.
- **Add device** opens a short guide in 3 steps: pick a template, give the address and checks, then choose what it sits behind and which area it goes in. The templates fill in the checks for you, and everything can be changed:

  | Template | Checks |
  |---|---|
  | FortiGate firewall | Ping and TCP 443 (HTTPS admin) |
  | Cisco switch | Ping and TCP 22 (SSH) |
  | Server | Ping and the ports you pick: Remote Desktop, SSH, HTTPS, HTTP, SQL Server, file sharing |
  | Other device | Ping, with a type of your choice |

  Before you add it, Fanar says in one sentence what it will check and how often.
- **Click a device** to open its panel. It says why the device has its colour, then **How it is checked**: each check, how long it took or why it failed, how often it runs, when it last ran and when the next one runs. **Recent checks** shows the last 30 results as bars, with missed checks in red. The latency and uptime chart and the history are below.
- **SNMP** in the device panel, for a device with an SNMP profile: uptime, CPU, memory, every port with its speed and traffic, and graphs. See [SNMP graphs](#snmp-graphs).
- **Settings** sets how often to check, how many missed checks make a device down, how long to wait and what counts as slow. Each value says what it does. **Appearance** has **Auto**, which follows Windows, **Light** and **Dark**.

**Keys:** `N` add a device, `/` search, `?` how Fanar works, `E` edit the map, `W` wall screen, `F` fit the map.

## What the states mean

| State | Meaning |
|---|---|
| Up | It answers |
| Warning | It answers, but it is slow or one of its port or web checks fails |
| Down | 3 checks in a row missed, and the path to it works |
| Flapping | It went down 3 times in 30 minutes. Shown with a dashed amber ring. See [Flapping](#flapping) |
| Unreachable | No answer, because everything upstream of it is down. No alert of its own |
| Not visible | No device answers at all, so this PC is probably off the network. Outages are not recorded |
| Paused | You paused it, so it is not checked at all |

The arrow on a cable points from the upstream device to the one behind it. Drawing a cable from A to B makes A upstream. A device with two upstream cables is unreachable only when both are down.

## Flapping

A link that keeps dropping and coming back would raise a popup and a sound every few minutes. Fanar alerts on the first two outages as usual. On the third within 30 minutes it sends one alert, "keeps going down and up", and then holds alerts for that device.

Every outage is still logged and counted in the uptime figures. The hold ends when the device stays up or down for 15 minutes. If it settles up, you get "steady again". If it settles down, you get a normal "is down" alert.

## Maintenance

Before planned work, start maintenance for one device (its panel, or **Edit**) or for a whole map (the panel when nothing is selected). Pick 1, 2, 4 or 8 hours, or until you end it.

During maintenance Fanar keeps checking and logging every change, so you can watch the work, but:

- it sends no alerts: no notification, no sound, no Telegram or Discord message,
- it does not count drops toward "keeps going down and up",
- the time does not count as downtime in the uptime figures.

The map shows those devices with a blue dotted ring, and a map in maintenance shows a blue bar with **End now**. When maintenance ends, a device that is still down sends one alert, so a change that went wrong does not stay hidden. **Pause** is different: a paused device is not checked at all.

## Checks

- **Ping** (IPv4), **TCP ports** and a **web page**, any mix per device.
- A web page counts as working for any answer below HTTP 500. Self-signed certificates are accepted, because only the answer matters.
- Settings has the defaults: check every 30 seconds, wait 1500 ms for an answer, down after 3 missed checks. Each device can have its own values in **Edit**. Raise the misses for a link that drops a ping now and then, or the wait for a 4G or satellite link.
- Normally a failed port or web check on a device that still answers ping is a warning. Tick **Count it as down when any check fails** for a server whose service matters more than its ping.
- Fanar never signs in to a device, never changes a device's settings and stores no device login passwords.

## SNMP graphs

For a device with an SNMP profile, Fanar also asks the device itself for its port traffic, uptime, CPU and memory, every 60 seconds by default (30 to 600 in **Settings**). SNMP v2c and SNMPv3 both work.

Fanar only reads (GET, GETNEXT and GETBULK). It never sends SET, so it cannot change anything on a device. It reads:

| What | Where it comes from |
|---|---|
| Name, model, uptime | The system group every device has |
| Ports: name, description, speed, up or down, traffic | The interface tables (IF-MIB), with 64-bit counters where the device has them |
| CPU and memory | FortiGate (FORTINET-FORTIGATE-MIB), Cisco (CISCO-PROCESS-MIB, CISCO-MEMORY-POOL-MIB), or the standard HOST-RESOURCES-MIB for CPU |

Traffic is the change in a port's byte counters between two polls, so it shows after the second poll. When a counter goes back, for example after a restart, Fanar shows no number rather than a wrong one.

**Set it up**

1. On the device, allow this PC to ask over SNMP. The examples use `192.0.2.50` for this PC's address. Put in your own.

   FortiGate, SNMP v2c:

   ```
   config system snmp sysinfo
       set status enable
   end
   config system snmp community
       edit 1
           set name "fanar-ro"
           config hosts
               edit 1
                   set ip 192.0.2.50 255.255.255.255
               next
           end
       next
   end
   config system interface
       edit "internal1"
           append allowaccess snmp
       next
   end
   ```

   FortiGate, SNMPv3 (replace the passwords):

   ```
   config system snmp user
       edit "fanar"
           set queries enable
           set security-level auth-priv
           set auth-proto sha256
           set auth-pwd <auth-password>
           set priv-proto aes
           set priv-pwd <priv-password>
       next
   end
   ```

   Cisco IOS, SNMP v2c, read only and only from this PC:

   ```
   ip access-list standard FANAR
    permit 192.0.2.50
   snmp-server community fanar-ro RO FANAR
   ```

   Cisco IOS, SNMPv3:

   ```
   snmp-server group FANAR v3 priv access FANAR
   snmp-server user fanar FANAR v3 auth sha <auth-password> priv aes 128 <priv-password>
   ```

2. In Fanar, open **Settings**, and under **SNMP graphs** press **Add a profile**. Give it a name, pick v2c or v3, and type the community, or the user and passwords. Leave the port at 161.
3. Press **Test** on the profile and type a device's IP address. Fanar asks once and says what the device answered, or why it did not.
4. Pick the profile for a device in **Edit**, or for many devices at once: select them in **Edit map** and use **Ask them over SNMP with**.

**Where it shows**

- The device panel has an **SNMP** part: up for, CPU and memory, a graph of CPU and memory, and each port that is up with its speed and traffic in and out. Click a port for its graph. Ports that are down or turned off are folded away.
- A cable on the map that knows its ports (see [Draw the map for me](#draw-the-map-for-me), or type them in the cable's **Edit**) shows its traffic: ↓ towards the lower device, ↑ back. It turns amber above 70% of the port's speed.
- History: every poll for 2 hours, and 5-minute averages for 24 hours, for up to 64 ports that are up on each device.

## Draw the map for me

**Draw the map for me** (on the empty map, in **Edit map**, and under **SNMP graphs** in Settings) finds devices and draws the cables between them. It only runs when you press **Start**, and only on the subnet you type, up to a /20 (4096 addresses).

1. It pings each address once and looks up its name in DNS, like **Scan a subnet**.
2. If you pick an SNMP profile, it asks each device that answered for its name, its model and its neighbours: LLDP, and CDP on Cisco. A neighbour list says which port of this device connects to which port of which other device. A neighbour outside the subnet is listed with the address it shares, and nothing is sent to it during the search.
3. It shows what it found. Pick the devices you want and press **Add**. Nothing is added before that, and **Undo** takes it all back.

The new devices are drawn as a tree beside your map, with their ports on the cables, for you to move where you like. A device already on the map, by address, stays where it is and only gets the new cables.

Cables point away from the device you choose as **Top of the drawing**: a firewall if one was found, else the device with most cables. That way a device behind a dead link shows as unreachable instead of sending its own alert. Two devices at the same distance from the top are joined as equals. Turn any cable around later in **Edit map**.

Without SNMP, or on devices that share no neighbour list, Fanar cannot see the cables, so those devices are added without them. Cisco switches share CDP and usually LLDP (`lldp run`). On FortiGate and other devices it depends on the model and firmware.

## Alerts in Telegram and Discord

Fanar can send the same alerts as the Windows notification to Telegram, Discord, or both. They follow the same rules: one message when a dead link takes many devices with it, one when a device keeps going down and up, and none during maintenance. They are sent even when Windows notifications are off.

**Telegram**

1. In Telegram, open **@BotFather**, send `/newbot` and follow its steps. It gives you a bot token like `123456789:AA...`.
2. Open your new bot and press **Start**. For a group, add the bot to the group. For a channel, make the bot an admin.
3. Find the chat id: send the bot a message, then open `https://api.telegram.org/bot<token>/getUpdates` in a browser and copy the number after `"chat":{"id":`. Group ids start with a minus. For a public channel you can use `@channelname`.
4. In Fanar, open **Settings**, paste the token and the chat id under **Telegram**, press **Save**, then **Send test alert**.

**Discord**

1. In Discord, open **Server Settings**, then **Integrations**, then **Webhooks**, and press **New Webhook**.
2. Pick the channel for alerts, press **Copy Webhook URL**.
3. In Fanar, open **Settings**, paste it under **Discord**, press **Save**, then **Send test alert**.

**How the keys are kept**

- The bot token and the webhook address are keys: whoever has one can post as your bot or into your channel. Treat them like passwords.
- They are saved in `data\alerts.json`, never in `fanar.json`, its daily backups or a map you download, so a map file is safe to share.
- The file takes the permissions of the `data` folder. In the usual place, inside your Windows user folder, only your account, the PC's administrators and Windows itself can open it. If you run Fanar from a shared folder, anyone who can read that folder can read the file. Fanar does not encrypt it.
- The window never gets a key back, only that one is saved and its last four characters. A key box left empty keeps the saved key.
- Errors are shown without the key, even when the service quotes the address back.
- Messages hold only the alert text and the time, sent over HTTPS. `@everyone` and `@here` in a device name never ping anyone in Discord.
- **Remove** deletes the key from this PC. To stop a key working everywhere, also delete the bot in @BotFather or the webhook in Discord.

## How the SNMP secrets are kept

- A community string or an SNMPv3 password lets whoever has it read the same data from your devices. Treat them like passwords, and use read-only ones.
- They are saved in `data\snmp.json`, never in `fanar.json`, its daily backups or a map you download. A device in the map only holds the profile's id.
- The file has the same permissions as `alerts.json` (see above). Fanar does not encrypt it.
- The window never gets a secret back, only that one is saved, and the last four characters of a long community. A secret box left empty keeps the saved one.
- Errors are shown without the secret.
- On the network, SNMP v2c sends the community unencrypted with every question, so anyone who can watch the traffic between this PC and the device can read it. SNMPv3 with a password and encryption does not. Allow only this PC to ask, on the device.
- **Remove** on a profile deletes it from this PC, and the devices that used it stop being asked. Also remove the community or user from your devices.

## Files

Everything is in the `data` folder beside `fanar.exe`:

| File | Content |
|---|---|
| `fanar.json` | Maps, devices, settings |
| `alerts.json` | Telegram bot token and Discord webhook, only if you add them |
| `snmp.json` | SNMP profiles: communities and SNMPv3 users and passwords, only if you add them |
| `snmp-history.bin` | SNMP graphs: every poll for 2 hours, 5-minute averages for 24 hours |
| `events.jsonl` | The log |
| `history.bin` | Latency and uptime: every check for 2 hours, 5-minute averages for 8 days, daily totals for 400 days |
| `backup\` | The map as it was, for the last 14 days it changed |

**Update:** run the install line again, or quit Fanar, replace `fanar.exe` and start it again. The `data` folder stays as it is.

## Try it with the sample map

[`examples/fanar.sample.json`](examples/fanar.sample.json) is a small head office with two branches, a firewall, an unmanaged switch with no address and a few TCP and web checks. It uses only the address ranges kept for documentation (192.0.2.0/24, 198.51.100.0/24 and 203.0.113.0/24), so nothing in it answers until you change the addresses to yours.

To use it, choose **Open a sample** on the empty map. Or open **Settings**, choose **Load a map file** under **Your map** and pick the sample file. Or copy it to `data\fanar.json` before Fanar starts.

## Options

```
fanar.exe -hidden          start in the tray only
fanar.exe -port 9000       use another local port (default 8470)
fanar.exe -data D:\Fanar   use another data folder
```

The window is served on `127.0.0.1` only, so other PCs cannot open it.

## Build

Install [Go](https://go.dev/dl/) 1.24 or newer, then run `build.bat`. It runs the tests and creates `fanar.exe` in this folder. The one library Fanar uses, [gosnmp](https://github.com/gosnmp/gosnmp) (BSD license), is downloaded by Go the first time.

The tests run a simulated network with its own clock, so days of monitoring take a second. They also run the real TCP and web checks against servers on your own PC, and the real SNMP client against a small SNMP agent on your own PC. Ping is not tested, because it needs root on Linux and macOS.

From Linux or macOS:

```bash
go test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o fanar.exe .
```

## Code map

| File | Job |
|---|---|
| `main.go` | Start-up, data folder, port |
| `model.go` | Maps, devices, cables, and validation |
| `probe.go`, `icmp_*.go` | Ping, TCP and web checks |
| `engine.go` | Scheduling, and the rules for down, unreachable, off-network, flapping and maintenance |
| `store.go` | Files in `data` |
| `api.go` | Local API, live updates, subnet scan |
| `snmp.go` | SNMP profiles and their secrets, polling, traffic and the short history |
| `discover.go` | Draw the map for me: ping, then LLDP and CDP over SNMP, then the cables and which way they point |
| `snmp_api.go` | The window's API for SNMP and drawing the map |
| `notify.go` | Telegram and Discord alerts, and keeping their keys out of the window |
| `tray_windows.go` | Tray icon and notifications |
| `web/` | The window: `app.js` (top bar, sections, settings), `map.js`, `panel.js` (device panel), `add.js` (add-device guide and How Fanar works), `snmp.js` (SNMP profiles, graphs, traffic on cables, Draw the map for me), `util.js` |
| `res/` | Icons and Windows version info. `rsrc_windows_amd64.syso` is built from `fanar.rc` |
| `engine_test.go`, `flap_test.go`, `maint_test.go` | Simulated network tests, including maintenance and per-device checks |
| `notify_test.go` | Alerts against a fake Telegram and Discord, masking, file permissions |
| `snmp_test.go`, `agent_test.go` | SNMP polling, traffic, counters that wrap or reset, profiles, masking, history; the real client against a local SNMP agent |
| `discover_test.go` | LLDP and CDP neighbours, joining them into one drawing, which way cables point |
| `probe_test.go` | Real TCP and web checks against local servers |
| `sample_test.go` | The sample map loads and uses only documentation addresses |
| `examples/` | The sample map |
| `install.ps1` | The one-line installer |
| `.github/workflows/` | Tests on every push, and the release build |

## Releases

Set `version` in `main.go` (and in `res/fanar.rc` and `res/fanar.manifest`, then rebuild `rsrc_windows_amd64.syso`), commit, then push a matching tag:

```bash
git tag v1.3.0
git push origin v1.3.0
```

To rebuild `rsrc_windows_amd64.syso` with LLVM on any system:

```bash
cd res
llvm-rc -no-preprocess -fo fanar.res fanar.rc
llvm-cvtres -machine:x64 -out:../rsrc_windows_amd64.syso fanar.res
```

GitHub builds `fanar.exe` and its `fanar.exe.sha256`, and publishes them as a release. The build stops if the tag and `main.go` disagree.

Fonts: Alexandria and IBM Plex Sans Arabic, both under the SIL Open Font License (`web/fonts`).
