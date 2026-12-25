# packaging/linux

Stamp: 1.16.0

Fanar's server mode on Linux as the systemd service `fanar`: the unit, the Debian package, the tarball, the helper that sets it up, and the CI test. The one-line install is `install.sh` at the repository root.

## Files

| File | Job |
|---|---|
| `fanar.service` | The unit: `fanar -server -data /var/lib/fanar` as user `fanar`, `FANAR_SERVICE=systemd`, restart on failure, the sandbox |
| `fanar-server` | POSIX sh helper, installed to `/usr/sbin`. `configure` (user, data folder, enable, restart, wait for the start, firewall, print the details), `info` (address, fingerprint, setup code), `remove` (stop, disable, close the firewall) |
| `deb/` | `control` (with `@VERSION@`, `@ARCH@`, `@SIZE@`), `postinst` (runs `configure --no-code`), `prerm` (runs `remove` on removal, not on update), `postrm` (keeps the data, even on purge) |
| `build.sh` | `build.sh BINARY TAG ARCH OUTDIR`: `fanar-TAG-linux-ARCH.tar.gz` and `.deb`, each with a `.sha256` holding only the hash. Dates from `SOURCE_DATE_EPOCH` (the last commit), so the same input gives the same files |
| `test.sh` | CI only, as root on a systemd machine: install, about 40 checks (ping in the sandbox too), crash restart, update, downgrade refused, uninstall, reinstall over the kept data |
| `../../install.sh` | Finds the newest release (GitHub API), downloads the .deb (apt systems) or the tarball (others) for amd64 or arm64, checks the SHA-256, refuses a downgrade, installs, then `fanar-server configure` or `info`. `--uninstall`, `--version vX.Y.Z`, `--from DIR` |

CI: the `linux` job in `.github/workflows/test.yml` runs `test.sh` on `ubuntu-latest` (the .deb and the tarball, ufw on), `ubuntu-24.04-arm` (the .deb) and in a Rocky Linux 9 container on the runner (the tarball, firewalld on). The `linux` job in `release.yml` builds, packs and tests each architecture from the tag, then uploads the files and `install.sh`.

## What gets installed

| | .deb (Debian, Ubuntu, Proxmox) | Tarball (others) |
|---|---|---|
| Program | `/usr/bin/fanar` | `/usr/bin/fanar` |
| Helper | `/usr/sbin/fanar-server` | `/usr/sbin/fanar-server` |
| Unit | `/usr/lib/systemd/system/fanar.service` | `/etc/systemd/system/fanar.service` |
| Marker | dpkg's own record | `/usr/lib/fanar/version` |

Both: system user and group `fanar` (no login shell, home `/var/lib/fanar`), `/var/lib/fanar` 0700, firewall rules recorded in `/etc/fanar/firewall`. The tarball uses `/usr/bin` and `/usr/sbin`, not `/usr/local`, because sudo's `secure_path` on RHEL leaves `/usr/local` out, and `sudo fanar user ...` must work. No distribution package uses these names.

## The sandbox

Only `CAP_NET_RAW` (ping's raw ICMP socket), as an ambient capability with the same bounding set, `NoNewPrivileges`. `ProtectSystem=strict` with `StateDirectory=fanar` as the only writable place, `UMask=0077`, no home folders, devices, kernel tunables or modules, `RestrictAddressFamilies` to IPv4, IPv6, Unix and netlink (Go reads the interface addresses for the self-signed certificate over netlink), `SystemCallFilter=@system-service` with `EPERM` (not kill) for the rest, `MemoryDenyWriteExecute` (Go is fine with it). `systemd-analyze security fanar` scores 1.7 (OK).

The port is 8443, so no `CAP_NET_BIND_SERVICE`. For a port below 1024, add it in a drop-in (`systemctl edit fanar`): `AmbientCapabilities=CAP_NET_RAW CAP_NET_BIND_SERVICE` and the same for `CapabilityBoundingSet`.

## The firewall

`configure` opens TCP on Fanar's port (read from the last start line of `fanar.log`) from each private IPv4 network the server is directly on (`ip route show scope link`), only when ufw is active or firewalld is running, and records each rule. `remove`, and every `configure` before it opens new ones, deletes exactly the recorded rules. `FANAR_FIREWALL=0` skips it. nftables or iptables by hand are left alone, and IPv6 is not opened.

## Gotchas

- Keep `ExecStart=/usr/bin/fanar` and `-data /var/lib/fanar`: `service.DefaultData` and the docs assume them.
- Secrets in the data folder are not sealed on Linux (no DPAPI): the 0600 files in a 0700 folder owned by `fanar` are what protects them. Root can read them.
- `prerm` gets `upgrade` on an update and leaves the service running; `postinst` then restarts it on the new program. Only `remove` stops and disables it.
- The setup code is printed by `install.sh` (`fanar-server info`), not by `postinst`, so it doesn't land in apt's log.
- systemd must be PID 1. In a container without it, `configure` makes the user and folder and says how to run server mode by hand.
- Not built yet: an .rpm (the tarball covers RHEL and friends), a Docker image, a Proxmox template. A Debian or Ubuntu LXC on Proxmox takes the .deb.
