# packaging/linux

Stamp: 1.17.0

Fanar's server mode on Linux as the systemd service `fanar`: the unit, the Debian package, the RPM package, the tarball, the helper that sets it up, and the CI tests. The container image is in `../docker`. The one-line install is `install.sh` at the repository root.

## Files

| File | Job |
|---|---|
| `fanar.service` | The unit: `fanar -server -data /var/lib/fanar` as user `fanar`, `FANAR_SERVICE=systemd`, restart on failure, the sandbox |
| `fanar-server` | POSIX sh helper, installed to `/usr/sbin`. `configure` (user, data folder, enable, restart, wait for the start, firewall, print the details), `info` (address, fingerprint, setup code), `remove` (stop, disable, close the firewall) |
| `deb/` | `control` (with `@VERSION@`, `@ARCH@`, `@SIZE@`), `postinst` (runs `configure --no-code`), `prerm` (runs `remove` on removal, not on update), `postrm` (keeps the data, even on purge) |
| `rpm/fanar.spec` | The .rpm (with `@VERSION@`): the same files, and `%post`/`%preun`/`%postun` doing what the deb scripts do (`$1` tells a removal from an update). Packs prebuilt files only: no debuginfo, strip or build-id |
| `build.sh` | `build.sh BINARY TAG ARCH OUTDIR`: `fanar-TAG-linux-ARCH.tar.gz`, `.deb` and `.rpm`, each with a `.sha256` holding only the hash. Needs `dpkg-deb` and `rpmbuild` (`apt install rpm`). Dates from `SOURCE_DATE_EPOCH` (the last commit), so the same input gives the same files |
| `test.sh` | CI only, as root on a systemd machine: install, about 40 checks (ping in the sandbox too; `rpm -V` for the .rpm), crash restart, update, downgrade refused, uninstall, reinstall over the kept data. `FANAR_METHOD=deb|rpm|tar` forces one kind |
| `distro-test.sh` | CI only: `distro-test.sh rocky|suse rpm|tar DIR NEXTDIR` runs `test.sh` in a Rocky Linux 9 (dnf, firewalld) or openSUSE Leap 15.6 (zypper) container that runs systemd. Images pinned by digest |
| `../../install.sh` | Finds the newest release (GitHub API), downloads the .deb (apt), the .rpm (rpm with dnf, yum or zypper) or the tarball (others) for amd64 or arm64, checks the SHA-256, refuses a downgrade, installs, then `fanar-server configure` or `info`. What is installed already wins; a tarball install moves to the package. `--uninstall`, `--version vX.Y.Z`, `--from DIR`, `FANAR_METHOD` |

CI: the `linux` job in `.github/workflows/test.yml` runs `test.sh` on `ubuntu-latest` (the .deb and the tarball, ufw on), `ubuntu-24.04-arm` (the .deb), and with `distro-test.sh` in Rocky Linux 9 (the .rpm on amd64 and arm64, the tarball on amd64, firewalld on) and openSUSE Leap 15.6 (the .rpm with zypper). The `linux` job in `release.yml` builds, packs and tests each architecture from the tag (the .deb on the runner, the .rpm in Rocky and openSUSE), then uploads the files and `install.sh`.

## What gets installed

| | .deb (Debian, Ubuntu, Proxmox) | .rpm (RHEL, Rocky, Alma, Fedora, openSUSE) | Tarball (others) |
|---|---|---|---|
| Program | `/usr/bin/fanar` | `/usr/bin/fanar` | `/usr/bin/fanar` |
| Helper | `/usr/sbin/fanar-server` | `/usr/sbin/fanar-server` | `/usr/sbin/fanar-server` |
| Unit | `/usr/lib/systemd/system/fanar.service` | `/usr/lib/systemd/system/fanar.service` | `/etc/systemd/system/fanar.service` |
| Marker | dpkg's own record | rpm's own record | `/usr/lib/fanar/version` |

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
- The .rpm: xz payload and SHA-256 file digests so RHEL 8's and openSUSE 15's rpm (4.14) open it; `Requires(post)` names files (`/usr/sbin/useradd`, `/usr/bin/systemctl`), not packages, because their names differ between RHEL and SUSE. It isn't signed with a GPG key, so `install.sh` passes `--nogpgcheck` (dnf, yum) or `--allow-unsigned-rpm` (zypper) after its own SHA-256 check. `rpmbuild --target` lets one machine pack both architectures.
- SELinux: the .rpm's files get the policy's normal labels (`bin_t`, `var_lib_t` for the data), and systemd runs a `bin_t` program as `unconfined_service_t`, so no policy module is needed. The tarball path runs `restorecon`. Not tested with SELinux enforcing (the CI containers have it off); `test.sh` checks the label where SELinux is on.
- In RPM's order of an update, the new package's `%post` runs before the old one's `%preun`, so `%preun` must only stop the service when `$1` is 0.
- Not built yet: a Proxmox template. A Debian or Ubuntu LXC on Proxmox takes the .deb.
