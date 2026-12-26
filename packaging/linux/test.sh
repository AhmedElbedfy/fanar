#!/bin/sh
# CI only, as root on a machine (or container) that runs systemd: installs
# Fanar with install.sh, checks every step, updates it, refuses a downgrade,
# restarts it after a crash, and removes it.
#
#   packaging/linux/test.sh DIR NEXTDIR
#
# DIR has this version's .deb and .tar.gz (packaging/linux/build.sh), NEXTDIR
# the same program packed as the next patch version. FANAR_METHOD=tar or rpm
# tests that kind of install instead of the one install.sh picks. Turns on ufw or firewalld when
# present, so the firewall rules are tested too.
set -eu

[ $# -eq 2 ] || { echo "Use: $0 DIR NEXTDIR" >&2; exit 2; }
dir=$1 next=$2
repo=$(cd "$(dirname "$0")/../.." && pwd)
data=/var/lib/fanar
n=0

ok() { n=$((n + 1)); printf 'ok %d - %s\n' "$n" "$*"; }
fail() { printf 'FAIL - %s\n' "$*" >&2; journalctl -u fanar -n 30 --no-pager -o cat >&2 || true; exit 1; }
check() { # check "what" command...
    what=$1
    shift
    if "$@"; then ok "$what"; else fail "$what"; fi
}

fw=none
if command -v ufw >/dev/null 2>&1; then
    ufw --force enable >/dev/null && fw=ufw
elif command -v firewall-cmd >/dev/null 2>&1; then
    systemctl start firewalld && fw=firewalld
fi
echo "# firewall: $fw, $(uname -m)"

fw_has() { # fw_has PORT: a rule for the port exists
    case $fw in
    ufw) ufw status | grep -q "^$1/tcp .*ALLOW" ;;
    firewalld) firewall-cmd --list-rich-rules | grep -q "port=\"$1\"" ;;
    *) return 0 ;;
    esac
}
fw_none() {
    case $fw in
    ufw) ! ufw status | grep -q 'Fanar server' ;;
    firewalld) ! firewall-cmd --list-rich-rules | grep -q 'port="8443"' && ! firewall-cmd --permanent --list-rich-rules | grep -q 'port="8443"' ;;
    *) return 0 ;;
    esac
}

# 1. Install.
out=$(sh "$repo/install.sh" --from "$dir") || { echo "$out"; fail "install.sh installs it"; }
echo "$out" | sed 's/^/# /'
ok "install.sh installs it"
if [ -f /usr/lib/fanar/version ]; then how=tar
elif command -v rpm >/dev/null 2>&1 && rpm -q fanar >/dev/null 2>&1; then how=rpm
else how=deb; fi
echo "# installed from the $how"
if [ -n "${FANAR_METHOD:-}" ]; then
    check "FANAR_METHOD=$FANAR_METHOD installed the $FANAR_METHOD" test $how = "$FANAR_METHOD"
fi
check "the service is active" systemctl is-active --quiet fanar
check "it starts on boot" systemctl is-enabled --quiet fanar
check "the system user fanar exists, with no login shell" sh -c 'getent passwd fanar | grep -Eq ":(/usr/sbin/nologin|/sbin/nologin|/usr/bin/false|/bin/false)$"'
pid=$(systemctl show -p MainPID --value fanar)
check "it runs as fanar" test "$(stat -c %U "/proc/$pid")" = fanar
check "its only privilege is CAP_NET_RAW (ping)" sh -c "grep -q '^CapEff:.*0000000000002000$' /proc/$pid/status && grep -q '^CapBnd:.*0000000000002000$' /proc/$pid/status"
check "the data folder is 0700 fanar:fanar" test "$(stat -c '%a %U:%G' $data)" = "700 fanar:fanar"
check "nothing in it is readable by others" test -z "$(find $data -perm /077 -print -quit)"
check "nothing in it belongs to root" test -z "$(find $data ! -user fanar -print -quit)"
check "HTTPS answers on 8443" sh -c 'test "$(curl -sk -o /dev/null -w %{http_code} https://127.0.0.1:8443/)" = 200'
check "TLS 1.1 is refused" sh -c '! curl -sk --tlsv1.1 --tls-max 1.1 -o /dev/null https://127.0.0.1:8443/ 2>/dev/null'
code=$(sed -n 's/^ *\([A-Z2-7]\{4\}-[A-Z2-7]\{4\}-[A-Z2-7]\{4\}\) *$/\1/p' $data/setup-code.txt)
check "install.sh showed the setup code" sh -c "echo \"\$0\" | grep -q '  $code'" "$out"
fp=$(grep 'server mode on' $data/fanar.log | tail -n 1 | sed -n 's/.*SHA-256 \([0-9A-F:]*\).*/\1/p')
check "install.sh showed the certificate fingerprint" sh -c "echo \"\$0\" | grep -q '$fp'" "$out"
real=$(openssl x509 -in $data/tls/fanar.crt -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2 || true)
[ -z "$real" ] || check "the fingerprint is the certificate's" test "$real" = "$fp"
check "the firewall allows 8443 from the local subnet" fw_has 8443
if [ $how = rpm ]; then
    check "rpm -V finds the package's files unchanged" rpm -V fanar
    if command -v getenforce >/dev/null 2>&1 && [ "$(getenforce)" != Disabled ]; then
        echo "# SELinux: $(getenforce), the service runs as $(ps -o label= -p "$pid")"
        check "SELinux labels the program bin_t" sh -c 'ls -Z /usr/bin/fanar | grep -q bin_t'
    fi
fi

# 2. The first admin, with the setup code, as a browser would.
r=$(curl -sk -H 'Content-Type: application/json' -d "{\"code\":\"$code\",\"name\":\"admin\",\"password\":\"a long test password\"}" -w ' %{http_code}' https://127.0.0.1:8443/api/setup | tr -d '\n')
check "the setup code creates the first admin" sh -c "echo \"\$0\" | grep -q '\"role\":\"admin\".* 200$'" "$r"
i=0
while [ -f $data/setup-code.txt ] && [ $i -lt 15 ]; do sleep 1; i=$((i + 1)); done
check "the setup code file is deleted" test ! -f $data/setup-code.txt
check "fanar-server info says the admin exists" sh -c 'fanar-server info | grep -q "An admin account exists"'

# 3. The commands, run with sudo (root), act as fanar.
check "sudo fanar user list finds the service's data" sh -c 'fanar user list | grep -q admin'
check "sudo fanar user reset works" sh -c 'fanar user reset admin | grep -q "temporary password"'
check "and leaves no file owned by root" test -z "$(find $data ! -user fanar -print -quit)"
check "fanar service install points to the Linux setup" sh -c 'fanar service install 2>&1 | grep -q linux.html'

# 4. A crash: systemd starts it again.
kill -9 "$pid"
i=0
while [ $i -lt 30 ]; do
    p=$(systemctl show -p MainPID --value fanar)
    [ "$p" != 0 ] && [ "$p" != "$pid" ] && systemctl is-active --quiet fanar && break
    sleep 1
    i=$((i + 1))
done
check "it is restarted after a crash" test $i -lt 30

# 4b. Ping works inside the sandbox (CAP_NET_RAW): a documentation address
# that never answers must fail with "no answer", not "ping needs root".
systemctl stop fanar
cat >/tmp/fanar-test-map.json <<'EOF2'
{"rev":1,"settings":{"interval":5,"timeout":1500,"fails":1,"slowMs":200},"maps":[{"id":"main","name":"Network"}],
"devices":[{"id":"gone","name":"Nothing here","type":"server","addr":"192.0.2.55","ping":true,"tcp":[],"http":"","pos":{"main":[0,0]}}]}
EOF2
install -o fanar -g fanar -m 0600 /tmp/fanar-test-map.json $data/fanar.json
systemctl start fanar
i=0
while ! grep -q '"dev":"gone"' $data/events.jsonl 2>/dev/null && [ $i -lt 40 ]; do sleep 1; i=$((i + 1)); done
check "ping runs in the sandbox" sh -c "grep '\"dev\":\"gone\"' $data/events.jsonl | tail -n 1 | grep -q 'no answer'"

# 5. Update to the next version: the data stays.
cert=$(sha256sum $data/tls/fanar.crt)
users=$(sha256sum $data/users.json | cut -d' ' -f1)
sh "$repo/install.sh" --from "$next" >/dev/null || fail "install.sh updates it"
ok "install.sh updates it"
check "the service is active after the update" systemctl is-active --quiet fanar
check "the certificate is kept" sh -c "echo '$cert' | sha256sum -c --quiet"
check "the accounts are kept" test "$(sha256sum $data/users.json | cut -d' ' -f1)" = "$users"
check "the firewall rule is still there" fw_has 8443

# 6. A downgrade is refused.
check "an older version is refused" sh -c "! sh '$repo/install.sh' --from '$dir' >/dev/null 2>&1"
check "and the service still runs" systemctl is-active --quiet fanar

# 7. Uninstall: the service and rules go, the data stays.
sh "$repo/install.sh" --uninstall >/dev/null || fail "install.sh --uninstall"
ok "install.sh --uninstall removes it"
check "the service is gone" sh -c '! systemctl cat fanar >/dev/null 2>&1'
check "the program is gone" test ! -e /usr/bin/fanar
check "the firewall rules are gone" fw_none
check "the data is kept" test -f $data/users.json
check "the user is kept, so the data keeps its owner" sh -c 'getent passwd fanar >/dev/null'

# 8. Install again over the kept data.
sh "$repo/install.sh" --from "$next" >/dev/null || fail "install again"
check "installing again keeps the accounts" sh -c 'fanar-server info | grep -q "An admin account exists"'
sh "$repo/install.sh" --uninstall >/dev/null
echo "# all $n checks passed"
