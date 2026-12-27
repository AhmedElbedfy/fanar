# Fanar (فنار)

A light network monitor. Draw your network, see at a glance what is up and what is down, and get an alert when something goes down. Run it on one Windows PC for yourself, or as a server for your team on Windows Server, Linux or Docker.

Version 1.17.0. What changed in each version is in [CHANGELOG.md](CHANGELOG.md).

**Documentation:** https://ahmedelbedfy.github.io/fanar/ is the full site, with search, diagrams and light and dark themes. It is built from [`docs-src/`](docs-src/) into [`docs/`](docs/) with `go run ./tools/docsgen`, and GitHub Pages publishes it from `docs/` on `main`.

![Fanar in dark mode with the sample map: a branch router is down, and the switch and POS behind it show as unreachable](docs/assets/screens/fanar-map-dark.png)

## What it does

| Area | What you get |
|---|---|
| **The map** | Devices, cables and areas you draw, maps inside maps, a picture under a map (floor plan, country outline), tidy layout, right-click menus, selecting several devices, drag and drop, undo and redo |
| **Adding devices** | A 3-step guide with templates (FortiGate, Cisco switch, server), paste a list from Excel or CSV, scan a subnet or a pattern, or draw the map from LLDP and CDP |
| **Checks** | Ping, TCP ports and web pages, with timing per device; unreachable instead of down behind a dead link; flapping; maintenance windows |
| **SNMP** | Read-only v2c or v3: uptime, CPU, memory, every port's traffic, graphs, and traffic shown on cables |
| **ISP links** | Loss, latency and jitter of each WAN link, with history |
| **When something breaks** | A Now page with only what is down or warning, the longest first, with Acknowledge, Check now and maintenance on each; Ctrl K to jump to any device, IP address, map or action; hover cards with a device's last 24 hours |
| **Alerts** | Windows notifications, sound, Telegram, Discord and email (SMTP or Microsoft 365); quiet hours, escalation, acknowledge, alerts grouped by area |
| **Reports and records** | Uptime for 24 hours, 7 and 30 days; a weekly PDF report; notes on outages; CSV export; Wazuh and syslog |
| **Inventory** | Asset details, renewals (certificates, FortiGate licenses, typed dates) and configuration backups over SSH |
| **For a team** | Server mode on Windows Server, Linux (.deb, .rpm, tarball) or Docker: HTTPS, accounts with Admin, Operator and Viewer roles, two-step login, Active Directory sign-in, lockouts, an audit log and a status page for the helpdesk |
| **Security** | Keys sealed with Windows DPAPI, nothing sent out unless you turn it on, SNMP and SSH only read, every release built by GitHub with a SHA-256 checksum |

## Screenshots

All from the sample map, with documentation addresses.

| | |
|---|---|
| ![The map in light mode](docs/assets/screens/fanar-map-light.png) **The map**, light mode | ![The Now page](docs/assets/screens/fanar-now.png) **Now**: only what is broken |
| ![The Devices page](docs/assets/screens/fanar-devices.png) **Devices**: state, latency and uptime | ![The server mode sign-in page](docs/assets/screens/fanar-sign-in.png) **Server mode** sign-in |

## Contents

- **Get started:** [Install](#install), [Start](#start), [The window](#the-window), [Now, Ctrl K and hover cards](#now-ctrl-k-and-hover-cards), [What the states mean](#what-the-states-mean), [Try it with the sample map](#try-it-with-the-sample-map), [Options](#options)
- **Monitoring:** [Checks](#checks), [Flapping](#flapping), [Maintenance](#maintenance), [SNMP graphs](#snmp-graphs), [ISP links](#isp-links), [Renewals: certificates, licenses and dates](#renewals-certificates-licenses-and-dates)
- **Drawing the map:** [Maps inside maps](#maps-inside-maps), [Draw the map for me](#draw-the-map-for-me), [Scan a subnet or a pattern](#scan-a-subnet-or-a-pattern), [Asset details](#asset-details), [On a phone](#on-a-phone), [Colors and version](#colors-and-version)
- **Alerts and reports:** [Alerts in Telegram and Discord](#alerts-in-telegram-and-discord), [Email alerts](#email-alerts), [Quiet hours, escalation and areas](#quiet-hours-escalation-and-areas), [Weekly uptime report](#weekly-uptime-report), [Notes on outages](#notes-on-outages), [Status page for the helpdesk](#status-page-for-the-helpdesk), [Wazuh and syslog](#wazuh-and-syslog)
- **Keeping things safe:** [How the SNMP secrets are kept](#how-the-snmp-secrets-are-kept), [Configuration backups](#configuration-backups), [Back up and restore Fanar](#back-up-and-restore-fanar), [Files](#files)
- **For a team:** [Server mode for a team](#server-mode-for-a-team)
- **For developers:** [Build](#build), [Contributing](#contributing), [Code map](#code-map), [Code signing policy](#code-signing-policy), [Releases](#releases)

## Install

On Windows 10 or 11, paste this into PowerShell. No admin rights are needed:

```powershell
irm https://raw.githubusercontent.com/AhmedElbedfy/fanar/main/install.ps1 | iex
```

It downloads the newest release from [Releases](https://github.com/AhmedElbedfy/fanar/releases), checks its SHA-256, puts it in `%LOCALAPPDATA%\Programs\Fanar` as `fanar.exe`, adds Fanar to the Start menu and starts it. Run the same line again to update. Your maps stay as they are, and the Start menu shortcut keeps working because the installed name doesn't change.

**With the installer (MSI), for every user of the PC or for a server:** from 1.15.0 each release also has `fanar-vX.Y.Z.msi` and its `.sha256`. Run it as an administrator and pick **PC mode**, **Server mode** or both. Windows Installer then adds the Start menu shortcut, and for Server mode the Windows service, its firewall rules and the data folder's permissions, so an antivirus or HIPS that blocks `service install` (such as Kaspersky) doesn't get in the way. PC mode keeps each user's data in `%LOCALAPPDATA%\Fanar` and copies a one-line install's map there the first time; the service keeps its own in `C:\ProgramData\Fanar`. Run a newer MSI to update: it keeps the modes, the port and all the data. Silent: `msiexec /i fanar-vX.Y.Z.msi MODE=server /qn` (`MODE=pc`, `server` or `both`; for Server mode also `SERVERPORT=9443` and `SERVERREMOTE="LocalSubnet,198.51.100.0/24"`). Nothing needs editing by hand afterwards: see [After setup](#after-setup) for the three first-time steps in Server mode, and [Install with the installer](https://ahmedelbedfy.github.io/fanar/install.html#msi).

**On a Linux server (server mode), from 1.16.0:** run this as root on Debian, Ubuntu, Proxmox, RHEL, Rocky, Alma, Fedora, openSUSE or another systemd distribution, amd64 or arm64:

```bash
curl -fsSL https://github.com/AhmedElbedfy/fanar/releases/latest/download/install.sh | sudo sh
```

It checks the download's SHA-256, installs the `.deb` with apt, the `.rpm` with dnf, yum or zypper (from 1.17.0), or the tarball elsewhere, makes the system user `fanar` and `/var/lib/fanar` (0700), opens TCP 8443 from the local subnet when ufw or firewalld is on, starts the sandboxed systemd service `fanar`, and prints the address, the certificate fingerprint and the setup code for the first admin. Run it again to update; the data is kept. See [Server mode on Linux](https://ahmedelbedfy.github.io/fanar/linux.html).

**With Docker (server mode), from 1.17.0:** the image `ghcr.io/ahmedelbedfy/fanar` (amd64 and arm64) runs as user 65532 with no capabilities, a read-only system and its data in a volume. With [compose.yaml](packaging/docker/compose.yaml):

```bash
curl -fsSLO https://raw.githubusercontent.com/AhmedElbedfy/fanar/main/packaging/docker/compose.yaml
docker compose up -d
docker exec fanar fanar setup-info
```

The last line prints the setup code and the certificate fingerprint; then open `https://DOCKER-HOST:8443/`. See [Server mode in Docker](https://ahmedelbedfy.github.io/fanar/docker.html).

To install by hand, download the program and its checksum from the newest release. From 1.14.0 on, their names carry the version, such as `fanar-v1.14.1.exe` and `fanar-v1.14.1.exe.sha256`, so you can tell your copies apart; earlier releases use `fanar.exe`. Put the program in a folder you can write to, for example `C:\Tools\Fanar`. Or [build it](#build) yourself. Check the download before you run it, using the name you downloaded: the two values must be the same.

```powershell
(Get-FileHash .\fanar-v1.14.1.exe -Algorithm SHA256).Hash.ToLower()
Get-Content .\fanar-v1.14.1.exe.sha256
```

Fanar finds its `data` folder beside the program whatever the file is called. If a shortcut or **Start with Windows** points to it, rename it to `fanar.exe` so the shortcut keeps working after each update.

**"Windows protected your PC":** `fanar.exe` is not code-signed, so Windows SmartScreen may warn the first time you run a copy you downloaded in a browser. The install line above checks the checksum and usually doesn't get this warning. For a copy you downloaded by hand, check the checksum as shown, then choose **More info** and **Run anyway**. If the checksum doesn't match, delete the file and don't run it.

## Start

1. Install Fanar (see [Install](#install)).
2. Run it. The map opens in its own window, and a lighthouse icon appears near the clock.
3. Choose **Add a device**, **Paste a list**, **Draw it for me**, **Scan a subnet** or **Open a sample**.

Not sure what something means? Press **?** or the question mark at the top for **How Fanar works**: what it checks, how often, what each colour means and what it never does.

Closing the window does not stop monitoring. To stop it, right-click the lighthouse and choose **Quit and stop monitoring**.

**Start with Windows:** press `Win+R`, run `shell:startup`, and put a shortcut to `fanar.exe` there. Add ` -hidden` to the end of the shortcut's Target to start it without opening the window.

## The window

- **Top bar:** how many devices are down and up (click a number to list them), search, **Add device**, help, wall screen and light or dark mode.
- **Search:** type part of a name, IP address, type or note. Matching devices drop down under the box. Press Enter or click one to find it on the map. On the Devices and Alerts pages, search filters the list instead. **Ctrl K** searches everything (see below).
- **Sections on the left:** **Map**, **Now** (only what is down or warning, the longest first), **Devices** (every device with latency and uptime), **ISP links**, **Alerts** (renewals and everything that changed) and **Settings**. In a narrow window they move to the bottom.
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

**Keys:** `Ctrl K` search everything, `N` add a device, `/` find a device, `?` how Fanar works, `E` edit the map, `W` wall screen, `F` fit the map.

### Now, Ctrl K and hover cards

- **Now**, second on the left, lists only what is down, warning or going down and up, the one down longest first. Each line says for how long and since when, why it has its colour and the maps it is on, with **Acknowledge**, **Check now**, **Maintenance** (1 to 8 hours or until you end it), **Add a note** and **Show on map**. Tiles at the top count down, warning, unreachable, going down and up, and in maintenance (click one to list them), beside **Acknowledge all** and **Check all now**; what is in maintenance is listed below with **End**. The count of problems in the side bar sits on **Now**, and a phone opens on it.
- **Ctrl K** (Cmd K on a Mac), from anywhere: type part of a device's name, IP address, type or notes, a map's name, or what you want to do (add, paste, scan, edit, wall, dark, check, acknowledge, report, notes, help, or a section), then **Enter**. Before you type it lists what is down or warning. Case and the Arabic letter forms (أ إ آ and ا, ة and ه, ى and ي) don't matter. It offers only what your role may do.
- **Hover cards:** rest the mouse on a device on the map, or on its name in **Devices**, for its state, latency now, 24-hour average and uptime, a graph of the last 24 hours (red where it did not answer), its last change, and **Check now**, **Acknowledge**, **Maintenance 1 h**, **Open page** and **Details**. Mouse only, and not while you edit or drag.

These use only what the window already had (`/api/history`, `/api/check`, `/api/ack` and map changes), so in server mode the role is checked on the server and changes go to the audit log as before.

### Right-click, several at once, drag and drop

- **Right-click** a device, a cable, an area, a map box, a map tab, the map itself or a row in **Devices** for what you can do there: **Check now**, **Acknowledge**, **Start maintenance**, **Pause checks**, **Move to map**, **Copy**, **Duplicate**, **Delete** and more. On a phone or tablet, press and hold. From the keyboard, **Shift F10** or the menu key opens it for what is selected, and the arrow keys, Enter and Escape work inside it.
- **Several at once:** on the map, **Ctrl-click** or **Shift-click** adds a device, **Shift-drag** draws a box around devices (with **Ctrl** too it adds to what is selected) and **Ctrl A** selects every device on the map. In **Devices**, click a row, **Shift-click** another for every row between, **Ctrl-click** to add or remove one, or tick the boxes. The panel on the right then acts on all of them: check now, acknowledge, maintenance, pause, and for operators and admins change the type, the SNMP profile or the upstream device, move them to another map or delete them.
- **Drag devices onto another map:** while editing, drag devices onto a map box on the map or onto a map tab at the top, and they move there, keeping their shape. Hold **Ctrl** as you let go to also keep them where they are.
- **Copy and paste:** **Ctrl C** copies the selected devices: the names and addresses go to the clipboard for a spreadsheet, and **Ctrl V** while editing a map pastes the devices where the pointer is. **Ctrl D** duplicates them beside the originals. Copies keep the checks, SNMP profile, notes and the cables between them, but not the address, web page, ISP links, renewal dates, asset details or maintenance, so two devices never check the same address by mistake. Rows with IP addresses copied from Excel and pasted on the map or in **Devices** open **Paste a list** with them.
- **Drop a file on the window:** a map file saved from Fanar (it asks before it replaces the map), a CSV or text list of devices (it opens **Paste a list**), or a PNG or JPEG (it goes under the map you are looking at).
- **Drag a map tab** sideways to put the maps in another order.
- **While editing:** **Ctrl Z** undoes and **Ctrl Y** redoes, also from the buttons beside the tools, and the arrow keys nudge the selection, by more with **Shift**.

Everything these do goes through the same checks as the buttons: viewers in server mode get only what changes nothing, such as **Check now** and **Copy**, each change is checked on the server and written to the audit log, and **Ctrl Z** undoes it.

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

## Try it with the sample map

[`examples/fanar.sample.json`](examples/fanar.sample.json) is a small head office with two branches, a firewall, an unmanaged switch with no address and a few TCP and web checks. It uses only the address ranges kept for documentation (192.0.2.0/24, 198.51.100.0/24 and 203.0.113.0/24), so nothing in it answers until you change the addresses to yours.

To use it, choose **Open a sample** on the empty map. Or open **Settings**, choose **Load a map file** under **Your map** and pick the sample file. Or copy it to `data\fanar.json` before Fanar starts.

## Options

```
fanar.exe -hidden          start in the tray only
fanar.exe -port 9000       use another local port (default 8470)
fanar.exe -data D:\Fanar   use another data folder
```

The window is served on `127.0.0.1` only, so other PCs cannot open it. To share Fanar with your team, use [server mode](#server-mode-for-a-team).

## Checks

- **Ping** (IPv4), **TCP ports** and a **web page**, any mix per device.
- A web page counts as working for any answer below HTTP 500. Self-signed certificates are accepted, because only the answer matters.
- Settings has the defaults: check every 30 seconds, wait 1500 ms for an answer, down after 3 missed checks. Each device can have its own values in **Edit**. Raise the misses for a link that drops a ping now and then, or the wait for a 4G or satellite link.
- Normally a failed port or web check on a device that still answers ping is a warning. Tick **Count it as down when any check fails** for a server whose service matters more than its ping.
- Fanar never changes a device's settings. It signs in to a device only for a configuration backup an admin turned on, with a read-only login that types `show` commands and nothing else (see Configuration backups).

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

## SNMP graphs

For a device with an SNMP profile, Fanar also asks the device itself for its port traffic, uptime, CPU and memory, every 60 seconds by default (30 to 600 in **Settings**). SNMP v2c and SNMPv3 both work.

Fanar only reads (GET, GETNEXT and GETBULK). It never sends SET, so it cannot change anything on a device. It reads:

| What | Where it comes from |
|---|---|
| Name, model, uptime | The system group every device has |
| Ports: name, description, speed, up or down, traffic | The interface tables (IF-MIB), with 64-bit counters where the device has them |
| Ports: errors, dropped packets, when each last went up or down | The same tables: `ifInErrors`, `ifOutErrors`, `ifInDiscards`, `ifOutDiscards`, `ifLastChange` |
| FortiGate licenses and their expiry dates | FORTINET-FORTIGATE-MIB `fgLicContractTable` |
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

- The device panel has an **SNMP** part: up for, CPU and memory, a graph of CPU and memory, and the **ports** drawn like the front of a switch: green is up, an outline is down, stripes are turned off, and amber is up with errors or up after going down and up 3 times or more today. Hover a port for its traffic, errors and last change, click it for its details and graph, and press **All ports** for a table of every port that sorts by errors, drops, use or changes. Virtual ports (VLANs, loopbacks, tunnels) are hidden until you ask.
- A cable on the map that knows its ports (see [Draw the map for me](#draw-the-map-for-me), or type them in the cable's **Edit**) shows its traffic: ↓ towards the lower device, ↑ back. It turns amber above 70% of the port's speed.
- History: every poll for 2 hours, and 5-minute averages for 24 hours, for up to 64 ports that are up on each device.

## ISP links

Give a branch device its ISP links in **Edit**, under **ISP links**: a name such as WAN1 and an address on the far side of the link, such as the provider's gateway or the link's public IP. Each round, every 60 seconds by default, Fanar sends 5 pings to each link, one after another, and keeps:

| Number | What it is |
|---|---|
| Lost | The share of the pings with no answer |
| Average | The average time of the pings that answered |
| Jitter | How much the time changes from one answer to the next |

A link is **poor** after three rounds in a row that lose more than 5% or average more than 150 ms, and **not answering** after three rounds with no answer at all. Each link can have its own limits. It is **good** again after two good rounds. Each change is in the log and sends one alert, except during maintenance, or when the device itself is down (that alert already says it).

**ISP links** in the menu lists every link with its state, latency, loss and jitter now and over 24 hours. Click one for its graph in the device panel: 24 hours of every round, or 7 or 30 days of averages, with lost pings as red bars. Rounds are kept for 24 hours and 15-minute totals for 31 days, in `isp-history.bin`. Settings has the round length (30 to 600 s) and the pings in each round (3 to 20).

Fanar sends the pings from where it runs, so a link's numbers are the path from this PC or server to that address.

## Renewals: certificates, licenses and dates

Fanar warns before something runs out:

| What | How Fanar knows |
|---|---|
| TLS certificates | Once a day it opens a TLS connection to each device's web page (if it starts with `https://`) and to its TCP checks on HTTPS ports (443, 8443, 10443 and other TLS ports), reads the certificate's end date, and closes the connection. It sends nothing else and does not judge whether the certificate is trusted. |
| FortiGate licenses | Read over SNMP with the device's profile (`fgLicContractTable`): FortiCare, firmware, web filter, IPS and the rest. |
| Anything else | Dates you type in **Edit**, under **Renewal dates**, such as a support contract, a warranty or a domain. |

You get one alert 30 days ahead (1 to 180 in **Settings**), one 7 days ahead and one when it has expired. A new date, as after a renewal, starts again. Which alerts were sent is kept in `expiry.json`, so a restart sends nothing twice. **Alerts** lists everything that runs out within the warning days, with the rest folded away, and **Read certificates again** reads them now. The device panel shows that device's own.

## Maps inside maps

A map can sit inside another, as deep as six levels: Egypt, then Cairo, then Branch 7, then its rack. On the bigger map, each map inside it is one box that shows the state of every device inside it at any depth, such as "2 down of 14". Click the box to open that map; the names at the top lead back.

- In **Edit**, under **Maps inside maps**, pick the map this one is inside, or press **Add a map inside this one**. Drag the boxes to place them.
- Under **Picture under the map**, add a PNG or JPEG of up to 6 MB, such as an outline of the country or a floor plan, and set its width, place and how light it is. Fanar decodes the picture and draws it again, so nothing else in the file is kept (no location data, nothing hidden after the image). Operators and admins can add one.
- A device can be on several maps. Deleting a map moves the maps inside it up one level.

### A map for each area

An area you drew on a map (in **Edit**, a labelled box around devices) can become a map of its own:

- Click the area in **Edit** and press **Make it its own map**, or, in **Edit map**, under **A map for each area**, press **Make N maps** to do every area at once.
- Its devices, the smaller areas and map boxes inside it move to a new map named after the area, inside the map it was on, at the same places. On the old map the area becomes one box with the state of everything inside.
- Devices outside the area that are connected to one inside, such as the head office firewall, also show on the new map, above it, so the uplink stays in view. They stay on the old map too.
- The area moves with its devices, so alerts are still grouped by area ("Cairo: 6 devices down"). **Ctrl Z** puts everything back.

## Draw the map for me

**Draw the map for me** (on the empty map, in **Edit map**, and under **SNMP graphs** in Settings) finds devices and draws the cables between them. It only runs when you press **Start**, and only on the subnet you type, up to a /20 (4096 addresses).

1. It pings each address once and looks up its name in DNS, like **Scan a subnet**.
2. If you pick an SNMP profile, it asks each device that answered for its name, its model and its neighbours: LLDP, and CDP on Cisco. A neighbour list says which port of this device connects to which port of which other device. A neighbour outside the subnet is listed with the address it shares, and nothing is sent to it during the search.
3. It shows what it found. Pick the devices you want and press **Add**. Nothing is added before that, and **Undo** takes it all back.

The new devices are drawn as a tree beside your map, with their ports on the cables, for you to move where you like. A device already on the map, by address, stays where it is and only gets the new cables.

Cables point away from the device you choose as **Top of the drawing**: a firewall if one was found, else the device with most cables. That way a device behind a dead link shows as unreachable instead of sending its own alert. Two devices at the same distance from the top are joined as equals. Turn any cable around later in **Edit map**.

Without SNMP, or on devices that share no neighbour list, Fanar cannot see the cables, so those devices are added without them. Cisco switches share CDP and usually LLDP (`lldp run`). On FortiGate and other devices it depends on the model and firmware.

## Scan a subnet or a pattern

**Scan a subnet** (on the empty map and in **Edit map**) pings each address once, looks up its name in DNS, and lists what answered, ready to add as monitored devices. Type a subnet, a pattern, or several of them apart with spaces:

| You type | Fanar pings |
|---|---|
| `192.0.2.0/24` or `192.0.2.0` | that subnet (at most a /20) |
| `192.0.2.7` | that one address |
| `192.168.x.200-210` | .200 to .210 in every subnet from 192.168.0 to 192.168.255 (2,816 addresses) |
| `10.1-40.0.254` | the .254 of 10.1.0 to 10.40.0 |
| `172.16.1,5,9-12.1` | the .1 of 172.16.1, 172.16.5 and 172.16.9 to 172.16.12 |

`x` or `*` means any value: 0 to 255, or 1 to 254 in the last part. Before anything is sent, the window shows how many addresses the text covers, in how many subnets, and how long it may take. More than 1,024 addresses asks first, and one scan covers at most 16,384. Fanar sends at most 200 pings a second, and one scan runs at a time. In server mode only admins can scan, and each scan goes to the audit log with what was typed and how many addresses it covered.

## Asset details

Each device can have a serial number, model, firmware, warranty date, asset tag and place: in **Edit**, under **Asset details**, and in its panel.

- **From the device:** for devices with an SNMP profile, Fanar reads the serial number, model and firmware from the chassis entry of ENTITY-MIB, and on FortiGate from its own system values. They show in grey until you press **Fill from the device**, or **Fill empty fields from the devices** for all of them.
- **From a file:** on the **Devices** page, **Asset details**, then **Import a CSV file**, for example an export from Excel or from another inventory tool. The first line names the columns. Fanar recognises names such as IP, Name, Serial, Model, Version or FortiOS, Warranty or Support until, Asset tag and Location, matches each row to a device by IP address (or by name when there is no address), and shows what will change before anything is saved. Dates can be 2027-03-31 or 31/03/2027. **Export CSV** gives the table back.
- **Warranty:** warned about like a renewal: 30 days ahead (or what you set), 7 days ahead and when it ends.

## On a phone

Open Fanar's address in the phone's browser (server mode, on the office Wi-Fi or VPN). On a narrow screen:

- It opens on **Now**: what is down or warning, the longest first, with **Acknowledge**, **Check now**, maintenance and **Add a note** on each. The sections are in a bar at the bottom.
- On the map, a list at the top left picks any map, with the maps inside maps indented. Pinch with two fingers to zoom, and drag to move.
- A device's details slide up from the bottom; dialogs open as sheets from the bottom.
- The **Devices** table keeps status, name, address, latency and 24-hour uptime; the rest is in the device's panel.
- Buttons are larger on touch screens.
- In the browser's menu, **Add to Home screen** gives Fanar its own icon and opens it without the browser's bars. With Fanar's own certificate, some phones only allow this after you trust the certificate; it still works in the browser.

## Colors and version

- The counters at the top are grey at zero. **Down** turns red only when a device is down, with a soft red background and dark red text; **Warning** turns amber the same way. Text in red, amber and green reads at 4.5:1 or better in both themes.
- The running version shows at the bottom of the side bar and in **Settings > About**: `v1.17.0` for a release from GitHub, or `1.17.0 dev (commit abc1234)` for a build of your own from `build.bat`. The helpdesk status page doesn't show it.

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
- The file takes the permissions of the `data` folder. In the usual place, inside your Windows user folder, only your account, the PC's administrators and Windows itself can open it. If you run Fanar from a shared folder, anyone who can read that folder can read the file. On Windows, Fanar also seals each key with Windows DPAPI, so it only opens for the same Windows account on the same PC.
- The window never gets a key back, only that one is saved and its last four characters. A key box left empty keeps the saved key.
- Errors are shown without the key, even when the service quotes the address back.
- Messages hold only the alert text and the time, sent over HTTPS. `@everyone` and `@here` in a device name never ping anyone in Discord.
- **Remove** deletes the key from this PC. To stop a key working everywhere, also delete the bot in @BotFather or the webhook in Discord.

## Email alerts

Fanar sends the same alerts by email over SMTP, to a list of addresses, with an extra list for escalations and one for the weekly report. Open **Settings**, then **Alerts**, then **Email**, fill it in, press **Save**, then **Send test email**.

**Microsoft 365 (Office 365).** Pick one of three ways:

1. **A relay connector (simplest, no password).** In the Exchange admin center, add an inbound connector from your organization's email server that accepts mail from the server's IP address. In Fanar: server `yourdomain-com.mail.protection.outlook.com` (your MX record), port 25, security STARTTLS, sign-in **No sign-in**, and a From address in your domain.
2. **A Microsoft 365 app (OAuth).** In Entra ID, register an app, add the **Office 365 Exchange Online** application permission `SMTP.SendAsApp`, and grant admin consent. In Exchange Online PowerShell, register the app's service principal and give it **SendAs** on the From mailbox. In Fanar: server `smtp.office365.com`, port 587, STARTTLS, sign-in **Microsoft 365 app**, the tenant (id or `yourdomain.onmicrosoft.com`), the application (client) id and a client secret. Fanar asks Microsoft for a token, keeps it in memory only, and signs in with it.
3. **A user name and password (basic auth).** Microsoft turns SMTP basic auth off by default in existing tenants at the end of December 2026 and will remove it later. Use it only for another mail server, or while your tenant still allows it.

**How the password and secret are kept.** Like the Telegram token: in `data\alerts.json`, sealed with Windows DPAPI, never in the map, its backups or the window. A box left empty keeps the saved one. Fanar refuses to send a password or secret without TLS, checks the server's certificate, and uses TLS 1.2 or newer. Errors are shown without the password.

## Quiet hours, escalation and areas

Open **Settings**, then **Quiet hours and escalation**. Only admins change these in server mode.

- **Quiet hours** hold Telegram, Discord and email alerts between two times, by the clock of the PC or server that runs Fanar, for example 22:00 to 07:00. When they end, one message lists what happened and what is still down. The window, the sound and the Windows notification still show everything at once. **Send anyway when this many go down at once** lets a big outage through: with 5, five devices going down together still alerts at 3 a.m. 0 holds everything.
- **Acknowledge.** A down device has an **Acknowledge** button on the Now page, in its panel, on its hover card and in its right-click menu; **Acknowledge all** does every down device at once. It shows everyone who took it ("Acknowledged by Mona"), goes to the log and the audit log, and stops the escalation for that outage. In server mode only operators and admins can press it. It changes nothing on the device.
- **Escalate after (minutes)** sends one more alert, marked as escalated, when a device is still down after that many minutes and nobody acknowledged it. Email also goes to the escalation list. Time in quiet hours and in maintenance does not count, a device that keeps going down and up does not escalate, and each outage escalates once. 0 turns it off; the shortest is 5 minutes.
- **One alert for a whole area.** Areas are the boxes you draw on the map. When most of an area goes down in the same few seconds, Telegram, Discord and email get one line, such as "Branch 7: 3 devices are down", instead of one line per device. A device in two areas counts in the smaller one. On by default.

## Weekly uptime report

Open **Settings**, then **Weekly uptime report**, turn it on and pick the day and the hour. Fanar adds up the last 7 full days from its own history and sends it to every alert service that is on: the text to Telegram and Discord, and a PDF to email (the report list, or the alert list) and Telegram. It shows uptime overall and for each area, the devices that were down longest, and each ISP link. Time in maintenance does not count as down.

Anyone can see the same report on the **Alerts** page with **Uptime report**, for yesterday, the last 7 days or the last 30, and download the PDF. An admin can press **Send it now**.

## Notes on outages

Anyone who deals with an outage can write what happened and what was done, and pick a cause: power, ISP link, hardware, configuration change, planned work or other.

- On the **Now** page, a down device has **Add a note**; once it has notes, the button says **Notes** with how many.
- In a device's panel, **Outages and notes** lists its last outages, how long each lasted, the cause and the notes. Click one to read or add.
- **Outage notes** on the Alerts page lists every note of the last 30 days, with **Export CSV**.
- The uptime report and its PDF have a **Notes on outages** section.
- In server mode, operators and admins write notes, and everyone signed in reads them. A note can be deleted by the person who wrote it or by an admin. Writing and deleting go to the audit log. Notes are kept in `incidents.json` for 400 days.

## Status page for the helpdesk

In server mode, Fanar can show a read-only page that anyone on the office network can open without signing in, for example on the helpdesk's screen: `https://<server>:<port>/status.html`.

- An admin turns it on in **Settings**, **Status page for the helpdesk**, and can give it a title. It is off until then; while off, the page says so and shows nothing.
- It lists each map, with maps inside maps indented, and how many of its devices are down. **List device names under each map** adds each device's name and state.
- It never shows addresses, reasons, notes, settings or anything else. The same office-network rule as the rest of Fanar applies: other networks can't open it.
- It updates every 30 seconds.

## Wazuh and syslog

Fanar can send each event (devices down and up, ISP links, renewals, maintenance, acknowledgements, escalations) and, in server mode, each audit log entry (sign-ins, failures, lockouts, changes) to a Wazuh manager or any syslog server, over UDP or TCP. Open **Settings**, then **Wazuh and syslog**. Only admins can change it.

Each line is RFC 3164 syslog, facility local0, with JSON after `fanar:`:

```
<132>Dec 19 09:14:02 fanar-host fanar: {"fanar":"event","kind":"dev","device":"Branch 7 POS","to":"down","reason":"no answer","level":"alert",...}
```

On the Wazuh manager:

1. In `/var/ossec/etc/ossec.conf`, add a listener that accepts the Fanar server's address:

   ```xml
   <remote>
     <connection>syslog</connection>
     <port>514</port>
     <protocol>udp</protocol>
     <allowed-ips>192.0.2.10</allowed-ips>
   </remote>
   ```

2. Copy [`docs/wazuh/fanar_decoders.xml`](docs/wazuh/fanar_decoders.xml) to `/var/ossec/etc/decoders/` and [`docs/wazuh/fanar_rules.xml`](docs/wazuh/fanar_rules.xml) to `/var/ossec/etc/rules/`. The rules use ids 100800 to 100849; change them if yours use any of these.
3. Restart the manager (`systemctl restart wazuh-manager`), then press **Send a test line** in Fanar, and check a line with `/var/ossec/bin/wazuh-logtest`.

The `syslog` setting in `server.json` still works as before and sends the audit log as plain text lines; the Wazuh link here adds the events and uses JSON that the decoder reads. Use one or the other for the audit log, or you get each entry twice.

Passwords, keys and codes are never in the lines. When 500 lines wait because the server cannot be reached, Fanar drops new ones until there is room, so a long outage of the syslog server never slows monitoring. The log in the window keeps everything.

## How the SNMP secrets are kept

- A community string or an SNMPv3 password lets whoever has it read the same data from your devices. Treat them like passwords, and use read-only ones.
- They are saved in `data\snmp.json`, never in `fanar.json`, its daily backups or a map you download. A device in the map only holds the profile's id.
- The file has the same permissions as `alerts.json` (see above), and each secret is sealed with Windows DPAPI the same way.
- The window never gets a secret back, only that one is saved, and the last four characters of a long community. A secret box left empty keeps the saved one.
- Errors are shown without the secret.
- On the network, SNMP v2c sends the community unencrypted with every question, so anyone who can watch the traffic between this PC and the device can read it. SNMPv3 with a password and encryption does not. Allow only this PC to ask, on the device.
- **Remove** on a profile deletes it from this PC, and the devices that used it stop being asked. Also remove the community or user from your devices.

## Configuration backups

Each night, Fanar can save the configuration of the devices you choose, compare it with the night before, and keep each version that changed. Only admins can turn it on, see the versions or download them.

**What it does on the device.** It connects over SSH and types only these, then `exit`:

| Device | Commands |
|---|---|
| FortiGate | `show` |
| Cisco IOS | `terminal length 0`, `terminal width 0`, `show running-config` |

A FortiGate's pager is answered with a space if the login can't turn it off. Nothing that changes the device is ever typed.

**Set it up**

1. Make a read-only user on the device, allowed only from the server that runs Fanar. **Settings**, **Configuration backups**, **How to make a read-only login** shows the commands for FortiGate (an admin profile with read access and a trusted host) and Cisco (a parser view that allows only the commands above, and an access list on the SSH lines).
2. In **Settings**, **Configuration backups**, press **Add a login**. Let Fanar make its own key (best: the device never learns a secret it could reuse) and put the public key it shows on the device user, or type a password.
3. In the device's **Edit**, under **Configuration backup**, turn it on and pick FortiGate or Cisco and the login.
4. In the device's panel, press **Back up now**. This first backup, started by you, saves the device's SSH key. If the key ever changes, Fanar stops before signing in and alerts you; if the device was replaced, press **Trust its new key**.
5. Pick the hour in Settings (2:00 by default). Backups run four at a time.

**Versions.** In the device's panel, **Versions** lists each saved version with the lines added and removed. **What changed** shows the difference with the version before it; **Whole configuration** shows it all. Passwords, pre-shared keys, secrets and SNMP communities are masked there. **Download, with secrets** gives the file as the device printed it and writes who downloaded it to the audit log.

**How they are kept.** Each version is encrypted with AES-256-GCM in `data\backups\<device>\`, under a key kept in `backup.json` and sealed with Windows DPAPI, like the logins' passwords and keys. A version is saved only when the configuration changed; a FortiGate writes new ENC values every time, and Fanar does not count those as a change. The last 60 versions of each device are kept.

**Alerts.** A failed backup alerts once, until one works again. A changed configuration is logged, and sent to Wazuh when the link is on, but sends no alert.

## Back up and restore Fanar

One file holds everything Fanar keeps: maps, settings, accounts, keys, history, events, notes, ISP and SNMP history, and configuration backups. Admins make it in **Settings**, **Back up and restore Fanar**.

- **Make a backup file:** choose a passphrase of at least 12 characters. Fanar stretches it with Argon2id and encrypts the file with AES-256-GCM. Keys Fanar seals with DPAPI only open on the server that sealed them, so the file holds them opened, inside the encryption; that is what lets the backup move to a new server. Keep the file and the passphrase apart. Without the passphrase nobody can open the file, including you.
- **Restore from a file:** Fanar opens the file and checks it first: the passphrase, that nothing in it was changed, that every name stays inside the data folder, that the map passes its own checks, and in server mode that it has an admin account. If anything is wrong, nothing changes. Otherwise it waits in `restore-pending` and is finished at the next start. As a Windows service, Fanar stops by itself and Windows starts it again in about 10 seconds; otherwise restart Fanar.
- At that start, the data as it was moves to `before-restore-<date>` in the data folder, and keys are sealed again for the account that runs Fanar. The audit log carries on; the backup's own audit log is kept beside it as `audit-from-backup.jsonl`.
- Every backup and restore, and every refused one, goes to the audit log with who and from where. The passphrase is never written anywhere.
- A backup can be up to 256 MB. The server's own log and the first-admin setup code are not included.

## Files

Everything is in the `data` folder beside `fanar.exe`:

| File | Content |
|---|---|
| `fanar.json` | Maps, devices, settings |
| `alerts.json` | Telegram bot token, Discord webhook and email settings with the password or client secret, sealed, only if you add them |
| `forward.json` | Wazuh or syslog server, only if you add it |
| `report.json` | When the last weekly report was sent |
| `backup.json` | Configuration backup logins (password or key, sealed), the devices to back up and their SSH keys, the key for the backup files (sealed) |
| `backups\` | Configuration versions, encrypted |
| `backdrops\` | Pictures under maps |
| `incidents.json` | Notes on outages |
| `restore-pending\` | A checked restore, finished at the next start |
| `before-restore-<date>\` | The data as it was before a restore |
| `snmp.json` | SNMP profiles: communities and SNMPv3 users and passwords, only if you add them |
| `snmp-history.bin` | SNMP graphs: every poll for 2 hours, 5-minute averages for 24 hours |
| `isp-history.bin` | ISP links: every round for 24 hours, 15-minute totals for 31 days |
| `expiry.json` | Which renewal alerts were already sent |
| `events.jsonl` | The log |
| `history.bin` | Latency and uptime: every check for 2 hours, 5-minute averages for 8 days, daily totals for 400 days |
| `backup\` | The map as it was, for the last 14 days it changed |

**Update:** run the install line again, or quit Fanar, replace `fanar.exe` and start it again. The `data` folder stays as it is.

## Server mode for a team

One Fanar on a Windows Server, opened from any browser on the office network, with an account for each person.

| | PC mode | Server mode |
|---|---|---|
| Who can open it | This PC only | The office networks you allow |
| Connection | `http://127.0.0.1` | HTTPS, TLS 1.2 or newer |
| Sign-in | None | Your own account, with optional two-step login |
| Runs as | You, with a tray icon | A Windows service that starts on boot |

### Install it on Windows Server

The easiest way from 1.15.0 is the installer: run `fanar-vX.Y.Z.msi` as an administrator and turn on **Server mode**, or `msiexec /i fanar-vX.Y.Z.msi MODE=server /qn`. It makes the same changes through Windows Installer, takes over a service that `service install` made before, and updates by running the newer MSI. Then follow **After setup** below. With the command instead:

1. Copy `fanar.exe` to the server.
2. Open PowerShell with **Run as administrator** in that folder, and run:

   ```powershell
   .\fanar.exe service install | Out-Host
   ```

   It copies Fanar to `C:\Program Files\Fanar`, keeps its data in `C:\ProgramData\Fanar` (only administrators and the service can open it), runs it as the low-privilege LocalService account, allows port 8443 from the local subnet in Windows Firewall, and starts it.
3. Open `C:\ProgramData\Fanar\setup-code.txt` on the server and copy the setup code, or run `.\fanar.exe setup-info | Out-Host`, which also shows every address and the certificate fingerprint.
4. In a browser, open `https://SERVER-NAME:8443/`. The browser warns about the certificate the first time, because Fanar made it itself. Its fingerprint is in `C:\ProgramData\Fanar\fanar.log`, so you can check that the browser shows the same one. Enter the setup code and create the admin account.
5. In **Settings > People**, add an account for each person and pick a role. You can change it any time:

   | Role | Can do |
   |---|---|
   | **Admin** | Everything: accounts, settings, alerts, SNMP, the map, maintenance |
   | **Operator** | Edit the map, start and end maintenance, press Check now |
   | **Viewer** | Look at everything and press Check now |

### After setup

From 1.16.0 the MSI leaves no file to edit by hand.

| Mode | Done for you | Left for you |
|---|---|---|
| **PC** | Program, **Fanar** in the Start menu, optional Start with Windows, each user's data folder, a one-time copy of a one-line install's map | Nothing: open **Fanar** from the Start menu |
| **Server** | Service as LocalService started with Windows, locked data folder, `server.json` with working defaults, certificate made and renewed, `SERVERPORT` in Fanar and the firewall together, firewall rules for `SERVERREMOTE`, setup code, **Fanar server** and **Fanar server setup** in the Start menu | The three steps below, once |
| **Both** | Both rows | The Server steps |

1. On the server, open **Fanar server setup** from the Start menu and choose **Yes** for administrator rights. It shows the addresses, the setup code and the certificate fingerprint (or run `fanar.exe setup-info` as an administrator).
2. Open **Fanar server**, or an address from another PC. At the browser's certificate warning, go on only if the fingerprint matches step 1.
3. Enter the setup code and create the first admin.

These steps stay on purpose: only an administrator at the server can read the code, so nobody else on the network can create the first admin, and the fingerprint is how you know the browser reached your server. Only if you need them: `SERVERREMOTE="LocalSubnet,198.51.100.0/24"` for other subnets or a VPN, your company's certificate, `hosts`, Active Directory. See [After setup](https://ahmedelbedfy.github.io/fanar/install.html#after-setup).

To move an existing map, use **Settings > Your map > Download the map** in PC mode, then **Load a map file** in server mode. Enter the Telegram, Discord and SNMP keys again there, because Windows seals them to the account that saved them.

### Settings on the server

The defaults work, so change this only when you need one of the keys below. Edit `C:\ProgramData\Fanar\server.json` as an administrator (the same file with the MSI and with `service install`), then run `Restart-Service Fanar`:

```json
{
 "addr": ":8443",
 "allow": ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"],
 "hosts": [],
 "cert": "",
 "key": "",
 "syslog": ""
}
```

- **addr:** the port, or an address and port, like `":8443"`. With the MSI the port is `SERVERPORT` instead, which also sets the firewall rules. Give it to the next update (a newer MSI), or remove Fanar in Settings > Apps (the data stays) and install again with it, because running the same MSI again changes nothing.
- **allow:** a list of the networks that may connect, each with its prefix, like `"10.0.0.0/8"` or `"192.0.2.15/32"` for one address. Everything else is refused, and the whole internet (`0.0.0.0/0`) is never accepted.
- **hosts:** optional extra names, like a DNS alias `fanar.corp.example`. `[]` (the default) allows any name. With names listed, those and the server's own names and addresses (`localhost`, `127.0.0.1`, the computer name, its full name and its IPs, found by Fanar itself) work, and any other name gets "wrong host", which says the name Fanar got.
- **cert, key:** paths to your own certificate and key in PEM, for example from your company's certificate authority. Leave both `""` for Fanar's own, which it renews. Paths to Fanar's own files in the `tls` folder count as `""`.
- **syslog:** `host:port` to send the audit log to a syslog server over UDP, for example `192.0.2.20:514`.

`allow` and `hosts` are lists in square brackets. From 1.16.0 one text value such as `"hosts": "fanar, 192.0.2.10"` is read as a list too (1.15.0 stopped with *cannot unmarshal string into Go struct field Config.hosts of type []string*). An unknown key is ignored and named in `fanar.log`. The docs' [server.json section](https://ahmedelbedfy.github.io/fanar/server.html#settings) has a check to run before a restart, and [Troubleshooting](https://ahmedelbedfy.github.io/fanar/troubleshooting.html#server-json-errors) lists each error.

### Accounts and security

- The first account is an admin with any name you choose, and you can rename it later in **Settings > People**. You can have as many admins as you need. Fanar always keeps at least one local admin that can sign in: the last one can't be removed, turned off or given another role.
- **Settings > People** can rename an account, turn it off (it is signed out and can't sign in until turned on again), unlock it, reset its password or its two-step login. The audit log records each person's account id, so their history stays together after a rename.
- Passwords: at least 12 characters, stored only as Argon2id hashes.
- Sessions end after 30 minutes without use, and after 12 hours in any case.
- Two-step login: each person sets it up in **Settings > Your account** with an authenticator app. An admin can require it for everyone, and can remove it for someone who lost their phone.
- **Settings > Audit log** shows sign-ins, failures, locks and every change. It is also in `audit.jsonl`.

#### Wrong tries

Every way in counts wrong tries: local passwords, Active Directory passwords, two-step codes, and the passphrase of a Fanar backup being restored.

| Rule | Default | Can be set to |
|---|---|---|
| Wrong passwords or codes in a row that lock an account | 5 | 3 to 10 |
| Wrong tries from one address, for any names, that block it | 20 | 10 to 200 |
| How long a lock or a block lasts | 15 minutes | 5 to 240 minutes |
| Sign-in tries from one address | 10 at once, then 1 every 6 seconds | fixed |

Change them in **Settings > Security**. A name that has no account locks the same way, so a lock tells nobody whether a name exists. A locked directory account is not sent to the directory again until the lock ends, so Fanar doesn't use up the domain's own lockout. Wrong backup passphrases lock restores for that admin only.

Admins unlock an account in **Settings > People** and end every block with **Unblock all** in **Settings > Security**. Every lock, block and unlock is in the audit log. If someone locks every admin by guessing, the person at the server can still get in: the server itself (127.0.0.1) is never blocked, and `fanar user unlock NAME` on the server ends a lock at once, even while the service runs.

#### Active Directory sign-in

In **Settings > Security > Active Directory sign-in**, an admin can let people sign in with their Windows name and password:

1. Make a normal domain user for Fanar to read with, such as `fanar-read`. It needs no extra rights.
2. Make groups such as **Fanar Admins**, **Fanar Operators** and **Fanar Viewers**, or use groups you already have. Someone in none of them can't sign in.
3. Fill in the domain controller's name, the search base (`DC=corp,DC=example,DC=com`), the read-only account and its password, and the groups' DNs. Save, then **Test** with someone's Windows name: Fanar says what role they would get.
4. Turn on **Let people sign in with Active Directory**.

- Fanar talks to the directory only over **LDAPS** (port 636) or **StartTLS** (port 389), checks the certificate, and only reads. Plain LDAP is not offered. If Windows on the server doesn't already trust the domain controllers' certificates, paste your company CA in PEM form.
- People can type `name`, `CORP\name` or `name@corp.example.com`. The role follows the groups at each sign-in; groups inside groups count when **Count groups inside these groups** is on.
- Local accounts always win: a directory name that is the same as a local account's can't sign in. Local accounts keep working when the directory is down.
- Two-step login and the lock rules apply to directory accounts too. Their name, role and password are managed in the directory; in Fanar you can turn them off, unlock them and remove their two-step login. Someone removed from the groups is signed out when their session ends (at most 12 hours); turn their account off in Fanar to sign them out at once.
- The read-only account's password is sealed with DPAPI in `users.json` and is never shown again.

### Commands

Run these as an administrator in `C:\Program Files\Fanar`, where `service install` put `fanar.exe`. From the folder you downloaded to, use that file's name instead, such as `.\fanar-v1.14.1.exe`.

```powershell
.\fanar.exe service install | Out-Host     # install or update, and start
.\fanar.exe service status | Out-Host
.\fanar.exe service stop | Out-Host
.\fanar.exe service start | Out-Host
.\fanar.exe service uninstall | Out-Host   # keeps C:\ProgramData\Fanar
.\fanar.exe user list | Out-Host           # the accounts, their roles, and which are locked
.\fanar.exe user unlock NAME | Out-Host    # end a lock now
.\fanar.exe user reset NAME | Out-Host     # new temporary password; add -totp to remove two-step login
```

`| Out-Host` makes PowerShell wait for the command and show what it says. To update, run `service install` again with the new program, such as `.\fanar-v1.14.1.exe service install`. It is always installed as `C:\Program Files\Fanar\fanar.exe`, so the service keeps the same path.

If the service won't start, stays at **Starting**, or won't stop or delete (Services shows *Failed to Read Description. Error Code: 2*, or `sc.exe delete` says *marked for deletion*), read why in `C:\ProgramData\Fanar\fanar.log` and in the Application event log under the source **Fanar**, then follow [The service won't start](https://ahmedelbedfy.github.io/fanar/troubleshooting.html#service-wont-start) and [When the service won't stop or won't go away](https://ahmedelbedfy.github.io/fanar/server.html#force-remove) in the docs. In short, as an administrator, with the Services window closed:

```powershell
Stop-Process -Name fanar -Force
sc.exe delete Fanar
sc.exe query Fanar                          # 1060 "does not exist" means it is gone; otherwise restart Windows
netsh advfirewall firewall delete rule name=Fanar
```

The service is server mode, so it opens at `https://localhost:8443/`, not at PC mode's `http://127.0.0.1:8470/`.

On Linux, server mode installs as a systemd service with `install.sh` (see [Install](#install) and [Server mode on Linux](https://ahmedelbedfy.github.io/fanar/linux.html)): `sudo fanar-server info` shows the address, fingerprint and setup code, `journalctl -u fanar` the log, and `sudo fanar user ...` works as on Windows. In Docker the same commands run with `docker exec fanar fanar ...` (see [Server mode in Docker](https://ahmedelbedfy.github.io/fanar/docker.html)).

## Build

Install [Go](https://go.dev/dl/) 1.26 or newer, then run `build.bat`. It runs the tests and creates `fanar.exe` in this folder. The libraries Fanar uses, [gosnmp](https://github.com/gosnmp/gosnmp) and Go's own `golang.org/x/crypto` and `golang.org/x/sys` (all BSD licenses), are downloaded by Go the first time.

The tests run a simulated network with its own clock, so days of monitoring take a second. They also run the real TCP and web checks against servers on your own PC, and the real SNMP client against a small SNMP agent on your own PC. Ping is tested against 127.0.0.1 on Linux where the test may open an ICMP socket (root, `CAP_NET_RAW`, or a group in `net.ipv4.ping_group_range`), and skipped elsewhere.

From Linux or macOS:

```bash
go test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o fanar.exe .
```

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md), and [AGENTS.md](AGENTS.md) if you work with an AI helper. Report security problems as [SECURITY.md](SECURITY.md) says.

## Code map

Each feature has its own folder with its own tests and a short `NOTES.md`. [AGENTS.md](AGENTS.md) explains the rules for changing them, for people and AI helpers alike.

| Folder | Job |
|---|---|
| `main.go` | Starts the app |
| `internal/app` | Start-up, data folder, port, wiring |
| `internal/core` | Maps, devices, cables and validation; the data folder; the version |
| `internal/checks` | Ping, TCP and web checks |
| `internal/monitor` | Scheduling, and the rules for down, unreachable, off-network, flapping and maintenance; history |
| `internal/alerts` | Telegram, Discord and email alerts, and keeping their keys out of the window |
| `internal/forward` | Events and the audit log to Wazuh or any syslog server |
| `internal/report` | The uptime report: totals, text, the PDF and the weekly schedule |
| `internal/incident` | Notes on outages: who wrote what, and a cause |
| `internal/snapshot` | Backup and restore of Fanar itself: one file encrypted with a passphrase |
| `internal/backup` | Configuration backups over SSH: logins, the nightly run, encrypted versions, masking and comparing |
| `internal/snmp` | SNMP profiles and their secrets, polling, traffic and the short history |
| `internal/discovery` | Scan a subnet or a pattern (`pattern.go`), and Draw the map for me: ping, then LLDP and CDP over SNMP |
| `internal/isp` | ISP links: bursts of pings, loss, latency and jitter, states and their history |
| `internal/expiry` | Renewals: certificates read over TLS, FortiGate licenses from SNMP, dates typed in, and their alerts |
| `internal/server` | The window's API and its guard in both modes, sign-in routes, and live updates |
| `internal/auth` | Server mode accounts: roles, Argon2id, lockout, sessions, two-step login |
| `internal/ldap` | Active Directory sign-in: a small read-only LDAP client, LDAPS or StartTLS only |
| `internal/audit` | Server mode audit log and syslog |
| `internal/https` | Server mode settings (`server.json`), TLS and the certificate |
| `internal/service` | The Windows service: install, uninstall, run; running under systemd on Linux |
| `internal/secrets` | Seals keys with Windows DPAPI |
| `internal/tray` | Tray icon, menu and notifications on Windows |
| `ui/` | The window: `app.js` (top bar, sections, settings), `map.js`, `panel.js` (device panel), `add.js` (add-device guide and How Fanar works), `snmp.js` (SNMP profiles, graphs, traffic on cables, Draw the map for me), `ports.js` (the ports like the front of a switch), `isp.js` (ISP links), `expiry.js` (renewals), `alerts.js` (quiet hours, escalation, email, Wazuh, Acknowledge, the uptime report), `assets.js` (asset details and CSV import), `backup.js` (configuration backups), `incidents.js` (notes on outages), `now.js` (the Now page), `jump.js` (search everything, Ctrl K), `peek.js` (hover cards), `menu.js` (right-click menus), `acts.js` (what the menus and the panel for several devices do), `pick.js` (selecting, copying and moving devices, and search ranking, with `pick.test.mjs`), `keep.js` (the status page and backup settings), `status.html` and `status.js` (the helpdesk status page), `util.js` |
| `tools/notescheck` | Checks that each folder's `NOTES.md` was stamped after its last code change |
| `tools/docsgen` | Builds the documentation site in `docs/` from `docs-src/` |
| `docs-src/` | The documentation pages, written by hand, with the layout, styles and search |
| `docs/` | The built documentation site that GitHub Pages serves, the preview picture and the Wazuh decoder and rules |
| `res/` | Icons and Windows version info. `rsrc_windows_amd64.syso` is built from `fanar.rc` |
| `examples/` | The sample map |
| `install.ps1` | The one-line installer for Windows |
| `install.sh` | The one-line installer for Linux server mode |
| `packaging/linux/` | The systemd unit, the `fanar-server` helper, the .deb and tarball build, and their CI test |
| `.github/workflows/` | Tests, notes check, govulncheck and gitleaks on every push, and the release build |

## Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). The application is pending, so releases are not signed yet; check each download's SHA-256. Only the release workflow's build of a tag is signed, after the owner approves each request. Committers, reviewers and approvers: [AhmedElbedfy](https://github.com/AhmedElbedfy). This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it. The full policy: [Code signing policy](https://ahmedelbedfy.github.io/fanar/signing.html).

## Releases

Set `Version` in `internal/core/version.go` (and in `res/fanar.rc` and `res/fanar.manifest`, then rebuild `rsrc_windows_amd64.syso`), commit, then push a matching tag:

```bash
git checkout main
git pull
git tag v1.17.0
git push origin v1.17.0
```

Or make the release on GitHub's **Releases > Draft a new release** page with a new tag `v1.17.0` on `main`.

### How fanar.exe is built

Nobody uploads `fanar.exe` by hand. A tag starting with `v` starts the workflow in [`.github/workflows/release.yml`](.github/workflows/release.yml) on a fresh GitHub machine, which:

1. checks out the code at the tag and installs the newest Go,
2. runs every test, and stops if one fails,
3. checks that the tag matches `Version` in `internal/core/version.go`, and stops if not,
4. builds the program for Windows with the tag inside it and in its name, such as `fanar-v1.14.1.exe`, so the window shows `v1.14.1`,
5. writes its SHA-256 to `fanar-v1.14.1.exe.sha256`,
6. attaches both files to the release, or adds them to a release made by hand on GitHub.

It takes about 2 minutes. Follow it in the **Actions** tab under **release**. `install.ps1` refuses a download whose checksum doesn't match.

To rebuild `rsrc_windows_amd64.syso` with LLVM on any system:

```bash
cd res
llvm-rc -no-preprocess -fo fanar.res fanar.rc
llvm-cvtres -machine:x64 -out:../rsrc_windows_amd64.syso fanar.res
```

Fonts: Alexandria and IBM Plex Sans Arabic, both under the SIL Open Font License (`ui/fonts`).

## License

Copyright (C) 2026 Ahmed Khaled.

Fanar is free software under the [GNU General Public License, version 3](LICENSE). You may use, study, share and change it. If you share a changed Fanar, you must share its source code under the same license.

The fonts in `ui/fonts` keep their own SIL Open Font License, and the Go libraries keep their BSD licenses.
