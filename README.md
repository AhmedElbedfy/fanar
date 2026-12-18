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
3. Choose **Add a device**, **Paste a list**, **Scan a subnet** or **Open a sample**.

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
- Fanar never signs in to a device and stores no device passwords.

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

## Files

Everything is in the `data` folder beside `fanar.exe`:

| File | Content |
|---|---|
| `fanar.json` | Maps, devices, settings |
| `alerts.json` | Telegram bot token and Discord webhook, only if you add them |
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

Install [Go](https://go.dev/dl/) 1.24 or newer, then run `build.bat`. It runs the tests and creates `fanar.exe` in this folder. There are no other dependencies.

The tests run a simulated network with its own clock, so days of monitoring take a second. They also run the real TCP and web checks against servers on your own PC. Ping is not tested, because it needs root on Linux and macOS.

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
| `notify.go` | Telegram and Discord alerts, and keeping their keys out of the window |
| `tray_windows.go` | Tray icon and notifications |
| `web/` | The window: `app.js` (top bar, sections, settings), `map.js`, `panel.js` (device panel), `add.js` (add-device guide and How Fanar works), `util.js` |
| `res/` | Icons and Windows version info. `rsrc_windows_amd64.syso` is built from `fanar.rc` |
| `engine_test.go`, `flap_test.go`, `maint_test.go` | Simulated network tests, including maintenance and per-device checks |
| `notify_test.go` | Alerts against a fake Telegram and Discord, masking, file permissions |
| `probe_test.go` | Real TCP and web checks against local servers |
| `sample_test.go` | The sample map loads and uses only documentation addresses |
| `examples/` | The sample map |
| `install.ps1` | The one-line installer |
| `.github/workflows/` | Tests on every push, and the release build |

## Releases

Set `version` in `main.go` (and in `res/fanar.rc` and `res/fanar.manifest`, then rebuild `rsrc_windows_amd64.syso`), commit, then push a matching tag:

```bash
git tag v1.2.0
git push origin v1.2.0
```

To rebuild `rsrc_windows_amd64.syso` with LLVM on any system:

```bash
cd res
llvm-rc -no-preprocess -fo fanar.res fanar.rc
llvm-cvtres -machine:x64 -out:../rsrc_windows_amd64.syso fanar.res
```

GitHub builds `fanar.exe` and its `fanar.exe.sha256`, and publishes them as a release. The build stops if the tag and `main.go` disagree.

Fonts: Alexandria and IBM Plex Sans Arabic, both under the SIL Open Font License (`web/fonts`).
