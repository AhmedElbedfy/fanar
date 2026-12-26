#!/bin/sh
# Builds Fanar's container image for one architecture from a Linux build of
# fanar, and loads it into the local Docker:
#
#   packaging/docker/build.sh BINARY TAG ARCH IMAGE
#   packaging/docker/build.sh ./fanar-linux v1.17.0 amd64 fanar:test
#
# The Dockerfile only copies files, so any machine builds either
# architecture without emulation. The release workflow runs this with the
# binary from the published tarball, then pushes the image.
set -eu

[ $# -eq 4 ] || { echo "Use: $0 BINARY TAG ARCH IMAGE" >&2; exit 2; }
bin=$1 tag=$2 arch=$3 image=$4
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
case "$tag" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "TAG should look like v1.17.0" >&2; exit 2 ;; esac
case "$arch" in amd64 | arm64) ;; *) echo "ARCH should be amd64 or arm64" >&2; exit 2 ;; esac
[ -f "$bin" ] || { echo "$bin is not a file" >&2; exit 2; }

ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
install -d -m 0755 "$ctx/bin/$arch"
install -d -m 0700 "$ctx/data"
install -m 0755 "$bin" "$ctx/bin/$arch/fanar"
install -m 0644 "$here/Dockerfile" "$ctx/Dockerfile"
install -m 0644 "$repo/LICENSE" "$ctx/LICENSE"
rev=$(git -C "$repo" rev-parse HEAD 2>/dev/null || echo unknown)
: "${SOURCE_DATE_EPOCH:=$(git -C "$repo" log -1 --format=%ct 2>/dev/null || echo 0)}"
export SOURCE_DATE_EPOCH

docker build --platform "linux/$arch" --pull \
    --build-arg "VERSION=${tag#v}" --build-arg "REVISION=$rev" \
    -t "$image" "$ctx"
