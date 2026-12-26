#!/bin/sh
# Installs or updates Fanar's server mode on Linux, as the systemd service
# "fanar". Run as root:
#
#   curl -fsSL https://github.com/AhmedElbedfy/fanar/releases/latest/download/install.sh | sudo sh
#
# It downloads the newest release for this machine (amd64 or arm64), checks
# its SHA-256, and installs it:
#   - Debian, Ubuntu, Proxmox: the .deb, with apt
#   - RHEL, Rocky, Alma, Fedora, openSUSE: the .rpm, with dnf, yum or zypper
#   - other systemd distributions (Arch...): the tarball, to /usr/bin/fanar,
#     /usr/sbin/fanar-server and /etc/systemd/system/fanar.service
#     (/usr/lib/fanar/version marks it)
# Then fanar-server makes the system user fanar and /var/lib/fanar (0700),
# opens the firewall for the local office subnet when ufw or firewalld is on,
# starts the service and prints the address, the certificate fingerprint and
# the setup code. Run it again to update: the data is kept.
#
#   sh install.sh --uninstall       remove it (the data in /var/lib/fanar is kept)
#   sh install.sh --version v1.16.0 a given release instead of the newest
#   sh install.sh --from DIR        files already downloaded to DIR (offline)
#   FANAR_FIREWALL=0                leave the firewall alone
#   FANAR_METHOD=deb, rpm or tar    pick the kind of install (normally chosen for you)
#
# See https://ahmedelbedfy.github.io/fanar/linux.html
set -eu

REPO=AhmedElbedfy/fanar
want=latest
from=
action=install

say() { printf '%s\n' "$*"; }
die() { printf 'Fanar: %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
    case "$1" in
    --uninstall) action=uninstall ;;
    --version) [ $# -ge 2 ] || die "--version needs a release, like v1.16.0"; want=$2; shift ;;
    --from) [ $# -ge 2 ] || die "--from needs a folder"; from=$2; shift ;;
    -h | --help) sed -n '2,25p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) die "unknown option $1. Use --uninstall, --version vX.Y.Z or --from DIR" ;;
    esac
    shift
done

[ "$(id -u)" -eq 0 ] || die "run it as root, for example: curl -fsSL https://github.com/$REPO/releases/latest/download/install.sh | sudo sh"
[ -d /run/systemd/system ] || die "this system doesn't run systemd. In Docker, use the image instead (see https://ahmedelbedfy.github.io/fanar/docker.html); elsewhere run server mode by hand: fanar -server -data DIR"

deb_installed() { command -v dpkg-query >/dev/null 2>&1 && dpkg-query -W -f='${Status}' fanar 2>/dev/null | grep -q 'install ok installed'; }
rpm_installed() { command -v rpm >/dev/null 2>&1 && rpm -q fanar >/dev/null 2>&1; }

# The tool that installs an .rpm with its dependencies.
rpm_tool() {
    for t in dnf yum zypper; do
        command -v $t >/dev/null 2>&1 && { say $t; return; }
    done
}

# How to install: what is already installed, else the .deb where apt is,
# the .rpm where rpm and dnf, yum or zypper are, else the tarball.
# FANAR_METHOD=tar or rpm forces one (the CI test uses it).
method() {
    case "${FANAR_METHOD:-}" in tar | rpm | deb) say "$FANAR_METHOD"; return ;; esac
    if deb_installed; then say deb
    elif rpm_installed; then say rpm
    elif command -v apt-get >/dev/null 2>&1 && command -v dpkg >/dev/null 2>&1; then say deb
    elif command -v rpm >/dev/null 2>&1 && [ -n "$(rpm_tool)" ]; then say rpm
    else say tar; fi
}

uninstall() {
    if deb_installed; then
        apt-get remove -y fanar
    elif rpm_installed; then
        case "$(rpm_tool)" in
        dnf | yum) "$(rpm_tool)" -y -q remove fanar ;;
        zypper) zypper --non-interactive --quiet remove fanar ;;
        *) rpm -e fanar ;;
        esac
    else
        [ -f /usr/lib/fanar/version ] || die "Fanar is not installed here"
        /usr/sbin/fanar-server remove
        rm -f /etc/systemd/system/fanar.service /usr/bin/fanar /usr/sbin/fanar-server
        rm -rf /usr/lib/fanar /etc/fanar
        systemctl daemon-reload
        say "Fanar is removed. Its data is kept in /var/lib/fanar. To delete it too:"
        say "  sudo rm -rf /var/lib/fanar && sudo userdel fanar"
    fi
}

if [ "$action" = uninstall ]; then
    uninstall
    exit 0
fi

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "Fanar is built for amd64 and arm64 Linux, not $(uname -m)" ;;
esac

get() { # get URL FILE
    if command -v curl >/dev/null 2>&1; then curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
    elif command -v wget >/dev/null 2>&1; then wget -q --https-only -O "$2" "$1"
    else die "install curl or wget first"; fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Which release.
if [ -n "$from" ]; then
    tag=$(ls "$from" 2>/dev/null | sed -n "s/^fanar-\(v[0-9][0-9.]*\)-linux-$arch\.tar\.gz$/\1/p" | sort -V | tail -n 1)
    [ -n "$tag" ] || die "$from has no fanar-vX.Y.Z-linux-$arch.tar.gz"
elif [ "$want" = latest ]; then
    say "Finding the newest Fanar release..."
    get "https://api.github.com/repos/$REPO/releases/latest" "$tmp/release.json"
    tag=$(sed -n 's/.*"tag_name": *"\(v[0-9][0-9.]*\)".*/\1/p' "$tmp/release.json" | head -n 1)
    [ -n "$tag" ] || die "could not read the newest release"
else
    tag=$want
fi
case "$tag" in v[0-9]*.[0-9]*.[0-9]*) ;; *) die "$tag is not a release like v1.16.0" ;; esac
version=${tag#v}

m=$(method)
file=fanar-$tag-linux-$arch.deb
[ "$m" = rpm ] && file=fanar-$tag-linux-$arch.rpm
[ "$m" = tar ] && file=fanar-$tag-linux-$arch.tar.gz

# Download (or take from --from) and check the SHA-256 before anything runs.
if [ -n "$from" ]; then
    cp "$from/$file" "$from/$file.sha256" "$tmp/" 2>/dev/null || die "$from has no $file and $file.sha256"
else
    say "Downloading Fanar $tag ($arch)..."
    get "https://github.com/$REPO/releases/download/$tag/$file" "$tmp/$file" || die "release $tag has no $file (Linux builds start at 1.16.0, the .rpm at 1.17.0)"
    get "https://github.com/$REPO/releases/download/$tag/$file.sha256" "$tmp/$file.sha256"
fi
w=$(cut -d' ' -f1 "$tmp/$file.sha256" | tr 'A-F' 'a-f')
g=$(sha256sum "$tmp/$file" | cut -d' ' -f1)
[ -n "$w" ] && [ "$w" = "$g" ] || die "$file does not match its SHA-256 checksum, so nothing was installed"
say "Checksum OK: $g"

# Never go back to an older version: data is only ever migrated forward.
old=
if deb_installed; then old=$(dpkg-query -W -f='${Version}' fanar)
elif rpm_installed; then old=$(rpm -q --qf '%{VERSION}' fanar)
elif [ -f /usr/lib/fanar/version ]; then old=$(sed 's/^v//' /usr/lib/fanar/version); fi
if [ -n "$old" ] && [ "$old" != "$version" ] && [ "$(printf '%s\n%s\n' "$old" "$version" | sort -V | tail -n 1)" = "$old" ] && [ "${FANAR_ALLOW_DOWNGRADE:-0}" != 1 ]; then
    die "Fanar $old is installed, which is newer than $version. Nothing was changed"
fi

# Moving from a tarball install to a package: its unit in /etc would hide
# the package's, and its marker would say it is still there.
from_tar() {
    if [ -f /usr/lib/fanar/version ]; then
        rm -f /etc/systemd/system/fanar.service
        rm -rf /usr/lib/fanar
        systemctl daemon-reload
    fi
}

if [ "$m" = deb ]; then
    from_tar
    chmod 0644 "$tmp/$file"
    DEBIAN_FRONTEND=noninteractive apt-get install -y --allow-downgrades "$tmp/$file" >"$tmp/apt.log" 2>&1 ||
        { cat "$tmp/apt.log" >&2; die "apt could not install $file"; }
    if ! systemctl is-active --quiet fanar; then
        cat "$tmp/apt.log" >&2
        die "Fanar is installed but did not start. See: journalctl -u fanar"
    fi
    # The package already started it; this adds the setup code to its details.
    /usr/sbin/fanar-server info
elif [ "$m" = rpm ]; then
    deb_installed && die "Fanar is installed from its .deb here. Update it with the .deb (run this without FANAR_METHOD)"
    from_tar
    chmod 0644 "$tmp/$file"
    # The package is checked against its SHA-256 above; it isn't signed
    # with a key, so the tools are told to take it as it is.
    t=$(rpm_tool)
    case "$t" in
    dnf | yum) "$t" -y -q --nogpgcheck install "$tmp/$file" >"$tmp/rpm.log" 2>&1 ;;
    zypper) zypper --non-interactive --quiet install --allow-unsigned-rpm --oldpackage "$tmp/$file" >"$tmp/rpm.log" 2>&1 ;;
    *) rpm -U --oldpackage "$tmp/$file" >"$tmp/rpm.log" 2>&1 ;;
    esac || { cat "$tmp/rpm.log" >&2; die "could not install $file"; }
    if ! systemctl is-active --quiet fanar; then
        cat "$tmp/rpm.log" >&2
        die "Fanar is installed but did not start. See: journalctl -u fanar"
    fi
    /usr/sbin/fanar-server info
else
    deb_installed && die "Fanar is installed from its .deb here. Update it with the .deb (run this without FANAR_METHOD=tar)"
    rpm_installed && die "Fanar is installed from its .rpm here. Update it with the .rpm (run this without FANAR_METHOD=tar)"
    tar -xzf "$tmp/$file" -C "$tmp"
    d=$tmp/fanar-$tag-linux-$arch
    [ -x "$d/fanar" ] && [ -x "$d/fanar-server" ] && [ -f "$d/fanar.service" ] || die "$file is missing files"
    # In /usr/bin and /usr/sbin, not /usr/local, so "sudo fanar ..." works
    # where sudo's secure_path leaves /usr/local out (RHEL). No package
    # provides these names.
    install -m 0755 "$d/fanar" /usr/bin/fanar.new
    mv -f /usr/bin/fanar.new /usr/bin/fanar
    install -m 0755 "$d/fanar-server" /usr/sbin/fanar-server
    install -m 0644 "$d/fanar.service" /etc/systemd/system/fanar.service
    install -d -m 0755 /usr/lib/fanar
    printf '%s\n' "$tag" >/usr/lib/fanar/version
    # SELinux (RHEL and friends): give the copied files their normal labels.
    if command -v restorecon >/dev/null 2>&1; then
        restorecon /usr/bin/fanar /usr/sbin/fanar-server /etc/systemd/system/fanar.service 2>/dev/null || true
    fi
    /usr/sbin/fanar-server configure
fi
say "Installed Fanar $tag. To update later, run the same line again."
