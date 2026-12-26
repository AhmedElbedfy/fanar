#!/bin/sh
# Packs a Linux build of Fanar for release:
#
#   packaging/linux/build.sh BINARY TAG ARCH OUTDIR
#   packaging/linux/build.sh ./fanar v1.16.0 amd64 dist
#
# makes, in OUTDIR, each with a .sha256 file holding only the hash:
#   fanar-TAG-linux-ARCH.tar.gz   fanar, fanar-server, fanar.service, LICENSE
#   fanar-TAG-linux-ARCH.deb      the Debian/Ubuntu package
#   fanar-TAG-linux-ARCH.rpm      the RHEL/Rocky/Alma/Fedora/openSUSE package
#
# Needs dpkg-deb and rpmbuild (on Debian or Ubuntu: apt install rpm). Same
# input, same files: the dates come from SOURCE_DATE_EPOCH (or the last
# commit), not the clock.
set -eu

[ $# -eq 4 ] || { echo "Use: $0 BINARY TAG ARCH OUTDIR" >&2; exit 2; }
bin=$1 tag=$2 arch=$3 out=$4
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
case "$tag" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "TAG should look like v1.16.0" >&2; exit 2 ;; esac
case "$arch" in amd64 | arm64) ;; *) echo "ARCH should be amd64 or arm64" >&2; exit 2 ;; esac
version=${tag#v}
: "${SOURCE_DATE_EPOCH:=$(git -C "$repo" log -1 --format=%ct 2>/dev/null || echo 0)}"
export SOURCE_DATE_EPOCH

mkdir -p "$out"
out=$(cd "$out" && pwd)
name=fanar-$tag-linux-$arch
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

sum() { sha256sum "$1" | cut -d' ' -f1 >"$1.sha256"; }

# The tarball, for install.sh on systems without dpkg.
t=$work/$name
mkdir -p "$t"
install -m 0755 "$bin" "$t/fanar"
install -m 0755 "$here/fanar-server" "$t/fanar-server"
install -m 0644 "$here/fanar.service" "$t/fanar.service"
install -m 0644 "$repo/LICENSE" "$t/LICENSE"
printf '%s\n' "$tag" >"$t/VERSION"
tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
    -C "$work" -cf - "$name" | gzip -9n >"$out/$name.tar.gz"
sum "$out/$name.tar.gz"

# The .deb.
r=$work/deb
install -d -m 0755 "$r/DEBIAN" "$r/usr/bin" "$r/usr/sbin" "$r/usr/lib/systemd/system" "$r/usr/share/doc/fanar"
install -m 0755 "$bin" "$r/usr/bin/fanar"
install -m 0755 "$here/fanar-server" "$r/usr/sbin/fanar-server"
install -m 0644 "$here/fanar.service" "$r/usr/lib/systemd/system/fanar.service"
install -m 0644 "$repo/LICENSE" "$r/usr/share/doc/fanar/copyright"
for s in postinst prerm postrm; do install -m 0755 "$here/deb/$s" "$r/DEBIAN/$s"; done
size=$(du -sk --exclude=DEBIAN "$r" | cut -f1)
sed -e "s/@VERSION@/$version/" -e "s/@ARCH@/$arch/" -e "s/@SIZE@/$size/" "$here/deb/control" >"$r/DEBIAN/control"
(cd "$r" && find usr -type f | sort | xargs md5sum >DEBIAN/md5sums)
chmod 0644 "$r/DEBIAN/control" "$r/DEBIAN/md5sums"
find "$r" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
dpkg-deb --root-owner-group -Zxz --build "$r" "$out/$name.deb" >/dev/null
sum "$out/$name.deb"

# The .rpm, from the same files. Nothing is compiled: rpmbuild only packs
# what is in SOURCES, for the target architecture.
command -v rpmbuild >/dev/null 2>&1 || { echo "rpmbuild is missing (on Debian or Ubuntu: sudo apt install rpm)" >&2; exit 1; }
case "$arch" in amd64) rarch=x86_64 ;; arm64) rarch=aarch64 ;; esac
top=$work/rpm
mkdir -p "$top/SOURCES" "$top/SPECS"
install -m 0755 "$bin" "$top/SOURCES/fanar"
install -m 0755 "$here/fanar-server" "$top/SOURCES/fanar-server"
install -m 0644 "$here/fanar.service" "$top/SOURCES/fanar.service"
install -m 0644 "$repo/LICENSE" "$top/SOURCES/LICENSE"
sed -e "s/@VERSION@/$version/" "$here/rpm/fanar.spec" >"$top/SPECS/fanar.spec"
# xz, not zstd, and SHA-256 file digests, so RHEL 8 and openSUSE 15 open it.
rpmbuild --quiet -bb --target "$rarch-linux" \
    --define "_topdir $top" --define "_binary_payload w6.xzdio" --define "_binary_filedigest_algorithm 8" \
    "$top/SPECS/fanar.spec" >"$work/rpmbuild.log" 2>&1 || { cat "$work/rpmbuild.log" >&2; exit 1; }
cp "$top/RPMS/$rarch/fanar-$version-1.$rarch.rpm" "$out/$name.rpm"
sum "$out/$name.rpm"

echo "$out/$name.tar.gz"
echo "$out/$name.deb"
echo "$out/$name.rpm"
