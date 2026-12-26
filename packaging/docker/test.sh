#!/bin/sh
# CI only: runs Fanar's image with compose.yaml, as people will, and checks
# it: the user, no capabilities, the data volume, HTTPS, the health check,
# the setup code by docker exec (and not in the log), the first admin,
# ping without any capability, a restart and a new container keeping the
# data, and no shell in the image.
#
#   packaging/docker/test.sh IMAGE
#
# Run it as root (it reads the volume's folder). Needs Docker with Compose,
# curl and openssl, and port 8443 free.
set -eu

[ $# -eq 1 ] || { echo "Use: $0 IMAGE" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
export FANAR_IMAGE=$1
p=fanartest
dc() { docker compose -p $p -f "$here/compose.yaml" "$@"; }
vol=${p}_fanar-data
n=0

ok() { n=$((n + 1)); printf 'ok %d - %s\n' "$n" "$*"; }
fail() { printf 'FAIL - %s\n' "$*" >&2; docker logs fanar 2>&1 | tail -n 30 >&2 || true; dc down -v >/dev/null 2>&1 || true; exit 1; }
check() { # check "what" command...
    what=$1
    shift
    if "$@"; then ok "$what"; else fail "$what"; fi
}
healthy() { # healthy SECONDS: waits for Docker's health check to pass
    i=0
    while [ $i -lt "$1" ]; do
        [ "$(docker inspect -f '{{.State.Health.Status}}' fanar 2>/dev/null)" = healthy ] && return 0
        sleep 2
        i=$((i + 2))
    done
    return 1
}
started() { # started SECONDS: waits for server mode's start line
    i=0
    while [ $i -lt "$1" ]; do
        docker logs fanar 2>&1 | grep -q 'server mode on https://' && return 0
        sleep 1
        i=$((i + 1))
    done
    return 1
}

dc down -v >/dev/null 2>&1 || true
echo "# image: $FANAR_IMAGE, $(docker image inspect -f '{{.Architecture}} {{.Size}} bytes' "$FANAR_IMAGE")"

# 1. Start it.
dc up -d || fail "docker compose up"
ok "docker compose up starts it"
check "server mode starts" started 60
check "the health check passes" healthy 120
pid=$(docker inspect -f '{{.State.Pid}}' fanar)
check "it runs as 65532, not root" sh -c "grep -q '^Uid:[[:space:]]*65532[[:space:]]' /proc/$pid/status"
check "it has no capabilities at all" sh -c "grep -q '^CapEff:[[:space:]]*0000000000000000$' /proc/$pid/status && grep -q '^CapBnd:[[:space:]]*0000000000000000$' /proc/$pid/status"
check "no new privileges" sh -c "grep -q '^NoNewPrivs:[[:space:]]*1$' /proc/$pid/status"
check "the system is read-only" test "$(docker inspect -f '{{.HostConfig.ReadonlyRootfs}}' fanar)" = true
check "HTTPS answers on 8443" sh -c 'test "$(curl -sk -o /dev/null -w %{http_code} https://127.0.0.1:8443/)" = 200'
check "TLS 1.1 is refused" sh -c '! curl -sk --tlsv1.1 --tls-max 1.1 -o /dev/null https://127.0.0.1:8443/ 2>/dev/null'
check "the port is published on IPv4 only" sh -c '! docker port fanar 8443/tcp | grep -q "\["'
check "fanar health passes" docker exec fanar fanar health

# 2. The setup code: by docker exec, never in the log.
info=$(docker exec fanar fanar setup-info) || fail "docker exec fanar fanar setup-info"
echo "$info" | sed 's/^/# /'
code=$(echo "$info" | sed -n 's/^ *\([A-Z2-7]\{4\}-[A-Z2-7]\{4\}-[A-Z2-7]\{4\}\) *$/\1/p')
check "setup-info shows the setup code" test -n "$code"
check "setup-info names the Docker host, not the container's addresses" sh -c "echo \"\$0\" | grep -q 'DOCKER-HOST'" "$info"
check "the log says to use docker exec" sh -c 'docker logs fanar 2>&1 | grep -q "docker exec fanar fanar setup-info"'
check "the log doesn't hold the setup code" sh -c "! docker logs fanar 2>&1 | grep -q '$code'"
fp=$(echo "$info" | sed -n 's/^ *\([0-9A-F][0-9A-F]\(:[0-9A-F][0-9A-F]\)\{31\}\) *$/\1/p')
real=$(echo | openssl s_client -connect 127.0.0.1:8443 2>/dev/null | openssl x509 -noout -fingerprint -sha256 | cut -d= -f2)
check "the fingerprint is the certificate's" test -n "$fp" -a "$fp" = "$real"

# 3. The first admin, with the setup code, as a browser would.
r=$(curl -sk -H 'Content-Type: application/json' -d "{\"code\":\"$code\",\"name\":\"admin\",\"password\":\"a long test password\"}" -w ' %{http_code}' https://127.0.0.1:8443/api/setup | tr -d '\n')
check "the setup code creates the first admin" sh -c "echo \"\$0\" | grep -q '\"role\":\"admin\".* 200$'" "$r"
check "docker exec fanar fanar user list finds it" sh -c 'docker exec fanar fanar user list | grep -q admin'
check "fanar user reset works" sh -c 'docker exec fanar fanar user reset admin | grep -q "temporary password"'

# 4. Ping with no capability: a documentation address that never answers
# must fail with "no answer", not "ping needs root".
dc stop >/dev/null
tmp=$(mktemp -d)
cat >"$tmp/fanar.json" <<'EOF2'
{"rev":1,"settings":{"interval":5,"timeout":1500,"fails":1,"slowMs":200},"maps":[{"id":"main","name":"Network"}],
"devices":[{"id":"gone","name":"Nothing here","type":"server","addr":"192.0.2.55","ping":true,"tcp":[],"http":"","pos":{"main":[0,0]}}]}
EOF2
chmod 0600 "$tmp/fanar.json"
chown 65532:65532 "$tmp/fanar.json"
docker cp -a "$tmp/fanar.json" fanar:/var/lib/fanar/fanar.json || fail "copy the test map in"
rm -rf "$tmp"
dc start >/dev/null
i=0
until docker exec fanar fanar health -q 2>/dev/null; do sleep 2; i=$((i + 1)); [ $i -lt 30 ] || break; done
i=0
ev() { docker cp fanar:/var/lib/fanar/events.jsonl - 2>/dev/null | tar -xO 2>/dev/null; }
while ! ev | grep -q '"dev":"gone"' && [ $i -lt 40 ]; do sleep 1; i=$((i + 1)); done
check "ping runs with no capability" sh -c "$(command -v docker) cp fanar:/var/lib/fanar/events.jsonl - | tar -xO | grep '\"dev\":\"gone\"' | tail -n 1 | grep -q 'no answer'"

# 5. A restart, then a new container on the same volume (an update): the
# data stays.
certsum=$(echo | openssl s_client -connect 127.0.0.1:8443 2>/dev/null | openssl x509 -noout -fingerprint -sha256)
dc restart >/dev/null
check "it is healthy after a restart" healthy 120
dc up -d --force-recreate >/dev/null
check "a new container is healthy" healthy 120
check "the accounts are kept" sh -c 'docker exec fanar fanar user list | grep -q admin'
check "the certificate is kept" test "$(echo | openssl s_client -connect 127.0.0.1:8443 2>/dev/null | openssl x509 -noout -fingerprint -sha256)" = "$certsum"
check "setup-info says the admin exists" sh -c 'docker exec fanar fanar setup-info | grep -q "An admin account exists"'
mp=$(docker volume inspect -f '{{.Mountpoint}}' $vol)
echo "# the volume's folder: $(stat -c '%a %u:%g' "$mp" 2>&1), $(docker info -f '{{.Driver}}' 2>/dev/null)"
check "the data volume is 0700 and owned by 65532" test "$(stat -c '%a %u:%g' "$mp")" = "700 65532:65532"
check "nothing in it is readable by others" test -z "$(find "$mp" -perm /077 -print -quit)"

# 6. Nothing else in the image.
check "the image has no shell" sh -c '! docker exec fanar /bin/sh -c true 2>/dev/null'

dc down -v >/dev/null
echo "# all $n checks passed"
