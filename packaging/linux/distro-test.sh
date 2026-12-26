#!/bin/sh
# CI only: runs test.sh in a container that runs systemd, for the
# distributions the runner isn't:
#
#   packaging/linux/distro-test.sh rocky|suse rpm|tar DIR NEXTDIR
#
# rocky is Rocky Linux 9 (dnf, firewalld on), suse is openSUSE Leap 15.6
# (zypper, no firewall). DIR and NEXTDIR are as for test.sh, inside the
# repository. Images are pinned by digest.
set -eu

[ $# -eq 4 ] || { echo "Use: $0 rocky|suse rpm|tar DIR NEXTDIR" >&2; exit 2; }
distro=$1 method=$2 dir=$3 next=$4
repo=$(cd "$(dirname "$0")/../.." && pwd)
case "$distro" in
rocky)
    image=rockylinux/rockylinux:9@sha256:bb5755f96bec05ff26165e779ec843d7167544be9e50770508f307019a6d05c4
    setup='dnf -q -y install systemd firewalld iproute procps-ng openssl'
    ;;
suse)
    image=opensuse/leap:15.6@sha256:79be7751205ea84559990fb76b1bec71e38d6fad41c70a4f6c921b803b58f421
    setup='zypper -n -q install systemd iproute2 procps openssl curl gawk findutils'
    ;;
*) echo "DISTRO should be rocky or suse" >&2; exit 2 ;;
esac

docker rm -f fanar-distro >/dev/null 2>&1 || true
docker run -d --name fanar-distro --privileged --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw \
    -v "$repo:/src:ro" --tmpfs /run --tmpfs /run/lock "$image" sh -c "$setup && exec /usr/lib/systemd/systemd" >/dev/null
# The package tool installs systemd first, then it starts: wait for it.
s=
i=0
while [ $i -lt 100 ]; do
    s=$(docker exec fanar-distro systemctl is-system-running 2>/dev/null || true)
    case "$s" in running | degraded) break ;; esac
    sleep 3
    i=$((i + 1))
done
echo "# $distro, systemd in the container: $s"
rc=0
docker exec -e FANAR_METHOD="$method" fanar-distro sh /src/packaging/linux/test.sh "/src/$dir" "/src/$next" || rc=$?
if [ $rc -ne 0 ]; then
    docker exec fanar-distro journalctl -u fanar -n 80 --no-pager 2>/dev/null || docker logs fanar-distro 2>&1 | tail -n 30
fi
docker rm -f fanar-distro >/dev/null
exit $rc
