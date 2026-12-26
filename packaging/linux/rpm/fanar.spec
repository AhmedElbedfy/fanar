# The Fanar .rpm, for RHEL, Rocky, Alma, Fedora and openSUSE. build.sh fills
# in the version and architecture and puts the files in SOURCES; nothing is
# compiled here. The same files and service as the .deb (../deb). See
# ../NOTES.md before changing it.

%global debug_package %{nil}
%global __os_install_post %{nil}
%global __strip /bin/true
%global _build_id_links none
%global source_date_epoch_from_changelog 0
%global use_source_date_epoch_as_buildtime 1
%global clamp_mtime_to_source_date_epoch 1
%global _buildhost fanar-build

Name:           fanar
Version:        @VERSION@
Release:        1
Summary:        Light network monitor, server mode
License:        GPL-3.0-only
URL:            https://ahmedelbedfy.github.io/fanar/
Source0:        fanar
Source1:        fanar-server
Source2:        fanar.service
Source3:        LICENSE
Requires(post): /usr/sbin/useradd
Requires(post): /usr/bin/systemctl
Recommends:     iproute

%description
Draw the network, see what is up or down, and get alerts. This package
runs Fanar's server mode as the systemd service "fanar": HTTPS on port
8443 for the office network, with accounts, as the system user fanar,
with its data in /var/lib/fanar.

%prep

%build

%install
install -D -m 0755 %{SOURCE0} %{buildroot}%{_bindir}/fanar
install -D -m 0755 %{SOURCE1} %{buildroot}%{_sbindir}/fanar-server
install -D -m 0644 %{SOURCE2} %{buildroot}/usr/lib/systemd/system/fanar.service
install -D -m 0644 %{SOURCE3} %{buildroot}%{_licensedir}/fanar/LICENSE

%files
%license %{_licensedir}/fanar/LICENSE
%{_bindir}/fanar
%{_sbindir}/fanar-server
/usr/lib/systemd/system/fanar.service

# $1 is 1 on an install and 2 on an update. Both run configure: the fanar
# user, /var/lib/fanar, the firewall, then start or restart on the new
# program. A failed start leaves the package installed and says what to do.
%post
/usr/sbin/fanar-server configure --no-code || echo "Fix the problem above, then run: sudo fanar-server configure"

# $1 is 0 on a removal, 1 when an update replaces this package: only a
# removal stops and disables the service and closes the firewall rules.
%preun
if [ "$1" -eq 0 ]; then
    /usr/sbin/fanar-server remove || true
fi

# The data folder and the fanar user are kept, as with the .deb.
%postun
if [ "$1" -eq 0 ]; then
    if [ -d /run/systemd/system ]; then
        systemctl daemon-reload || true
    fi
    rm -rf /etc/fanar
    if [ -d /var/lib/fanar ]; then
        echo "Fanar is removed. Its data is kept in /var/lib/fanar. To delete it too:"
        echo "  sudo rm -rf /var/lib/fanar && sudo userdel fanar"
    fi
fi
