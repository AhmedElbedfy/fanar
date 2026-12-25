# installer

Stamp: 1.16.0

The Windows installer, `fanar-vX.Y.Z.msi`, built with WiX Toolset 5 (MS-RL license). One MSI with two features, PC mode and Server mode, either or both. Windows Installer (`msiexec`, signed by Microsoft) makes the protected changes that `fanar service install` makes itself, so host intrusion prevention (Kaspersky HIPS and the like) that blocks an unsigned `fanar.exe` from them doesn't block the install.

## Files

| File | Job |
|---|---|
| `fanar.wxs` | The package: features, components, the service, firewall rules, data folder permissions, event log source, dialogs |
| `setup-wix.ps1` | Installs the `wix` command (a .NET tool) and its UI, Util and Firewall extensions at a fixed version |
| `build.ps1` | `wix build` with the exe, the version (from `internal/core/version.go` unless given) and the repo folder |
| `test.ps1` | CI only: installs, updates, downgrades and removes the MSI on the runner and checks every step |

CI: the `installer` job in `.github/workflows/test.yml` builds the exe, two MSIs (this version and the next patch, for the update test) and runs `test.ps1` on `windows-latest`. The `msi` job in `release.yml` downloads the exe the release job published, checks its SHA-256, builds and tests the MSI around that exact exe, and uploads `fanar-vX.Y.Z.msi` and its `.sha256`.

## What it installs

| Feature | What |
|---|---|
| Core (hidden, always) | `%ProgramFiles%\Fanar\fanar.exe`, so the commands (`fanar user list`, `fanar service status`) are always there |
| PC (on by default) | All-users Start menu shortcut to it. Sub-feature PCStartup (off): HKLM Run key with `-hidden` |
| Server (off by default) | Its own copy `%ProgramFiles%\Fanar\Server\fanar.exe`; service `Fanar`, auto start, `NT AUTHORITY\LocalService`, `-server -port SERVERPORT -data "C:\ProgramData\Fanar"`, restart after 10 s twice a day (util:ServiceConfig); `C:\ProgramData\Fanar` with SDDL `D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1301bf;;;LS)` (the icacls line in `internal/service`); firewall rules "Fanar server (domain)" and "Fanar server (private)", TCP `SERVERPORT` from `SERVERREMOTE`; event log source `Fanar` with EventCreate.exe; Start menu "Fanar server" (`util:InternetShortcut` to `https://localhost:SERVERPORT/`) and "Fanar server setup" (`fanar.exe setup-info -window`, which asks for administrator rights itself) |

`HKLM\SOFTWARE\Fanar` holds key paths, `ServerPort` and `ServerRemote`, which a later install reads back (`SERVERPORT_SAVED`, `SERVERREMOTE_SAVED`), so an update keeps them.

## Properties

- `MODE=pc|server|both` sets `ADDLOCAL` before costing, and turns off MigrateFeatureStates (it ignores an `ADDLOCAL` set by an action, not typed, and would put the old features back). Without `MODE`, a new install has PC mode and an update keeps the installed features.
- `STARTUP=1` adds PCStartup.
- `SERVERPORT` (default 8443, or the saved one): the firewall rules' port and the service's `-port`, which wins over `addr`'s port in `server.json`, so the two can't differ. A launch condition refuses anything but 1 to 65535.
- Both are read at an install or a major upgrade only: the same MSI run again with `/i` is already installed and does nothing. The docs say to remove and install again for a change on the same version; `test.ps1` sets them on a fresh install and checks an update keeps them.
- `SERVERREMOTE` (default `LocalSubnet`, or the saved one): the rules' remote addresses, through `Scope="[SERVERREMOTE]"` (the firewall extension takes a property there; its column is formatted). A launch condition refuses `*`, `Any`, `internet` and anything with `/0`: Fanar's own `allow` still applies, but the port is never opened to every address.

## Updates

- `MajorUpgrade` with the fixed `UpgradeCode` `4ED8CE51-D585-49DE-91C1-34E5514AF47F`. **Never change it**, or a new MSI installs beside the old one.
- Scheduled `afterInstallInitialize`: the old version is removed first (service stopped and removed, its rules removed, data kept), then the new one installed and the service started. Downgrades stop with a message. Same-version reinstalls are allowed.
- The data folders are never in a component that deletes files: `C:\ProgramData\Fanar` is a `CreateFolder`, which Windows Installer removes only if empty, and PC mode's `%LOCALAPPDATA%\Fanar` isn't the installer's at all.

## Taking over older installs

- `fanar service install` made a service named `Fanar`. The ServiceControl has `Remove="both"`, so the install stops and deletes it before adding its own, and the custom action `RemoveOldFirewallRule` (WixQuietExec, deferred, as SYSTEM) deletes the old netsh rule named `Fanar`. The installer's rules have other names so that delete never hits them.
- From then on `fanar service install` and `uninstall` refuse a service whose path is `...\Fanar\Server\fanar.exe` (`fromInstaller` in `internal/service`), so the MSI's record stays true.
- One-line install users: PC mode under Program Files uses `%LOCALAPPDATA%\Fanar` and copies `%LOCALAPPDATA%\Programs\Fanar\data` there once (`internal/app/pcdata.go`). The old folder is never changed.

## How to change it

- Build and test only on Windows: `pwsh installer/setup-wix.ps1`, then `pwsh installer/build.ps1 -Exe fanar.exe`. Push a branch to have CI run `test.ps1`; don't run it on a PC you use.
- A new file, setting or folder: add a component to the right feature, and a check in `test.ps1`.
- Keep the service settings the same as `internal/service` `Install`, and the docs (Install and update, Server mode, Troubleshooting) in step.
- WiX version: change it in `setup-wix.ps1` only, after reading its release notes. Newer WiX majors may come with other license terms; check before moving.

## Gotchas

- The exit page's text (`WIXUI_EXITDIALOGOPTIONALTEXT`) is shown as it is: a `[PROPERTY]` inside it is not filled in, so it names no port.
- `[CommonAppDataFolder]` ends in a backslash. Never put a property that ends in `\` right before a closing quote in `Arguments`: `"C:\ProgramData\Fanar\"` reads as an escaped quote.
- The installer isn't signed until SignPath approves, so SmartScreen may warn about the MSI the first time. Kaspersky's HIPS on the real servers is not in CI: test the MSI there by hand.
- `windows-latest` is Windows Server. PC mode's tray may not start there without a desktop; `test.ps1` checks the data copy, which happens before the tray, and only notes the 8470 answer.
