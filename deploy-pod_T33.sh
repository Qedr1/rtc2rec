#!/usr/bin/env bash
set -euo pipefail
umask 077

mode=${1:---check}
case "$mode" in
  --check|--deploy) ;;
  *) printf 'usage: %s [--check|--deploy] [binary]\n' "$0" >&2; exit 64 ;;
esac
binary=${2:-./go2rtc}
host=${DEPLOY_HOST:-root@192.168.7.221}
expected_fingerprint=${DEPLOY_HOST_FINGERPRINT:-SHA256:/SXenPC1fsVmjw0IgZ4U2NhzP3rPuR1GhElIQxqmEPU}
remote_binary=/opt/cam/rtc2rec
rollback=/opt/cam/rtc2rec.before_T33
remote_tmp=/opt/cam/.rtc2rec_T33.new
known_hosts_file=$(mktemp)
cleanup() { rm -- "$known_hosts_file"; }
trap cleanup EXIT

[[ -f "$binary" ]]
local_hash=$(sha256sum "$binary" | awk '{print $1}')
ssh-keyscan -T 10 -t ed25519 "${host#*@}" >"$known_hosts_file" 2>/dev/null
fingerprint=$(ssh-keygen -lf "$known_hosts_file" -E sha256 | awk '{print $2}')
[[ "$fingerprint" == "$expected_fingerprint" ]]
ssh_opts=(-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$known_hosts_file")
remote() { ssh "${ssh_opts[@]}" "$host" /bin/bash -s; }
copy_binary() { scp "${ssh_opts[@]}" "$binary" "$host:$remote_tmp"; }

remote_check() {
  local expected=${1:-}
  {
    printf 'EXPECTED_HASH=%q\nREMOTE_BINARY=%q\nROLLBACK=%q\n' "$expected" "$remote_binary" "$rollback"
    cat <<'REMOTE'
set -euo pipefail
test "$(systemctl is-active rtc2rec.service)" = active
test -f "$REMOTE_BINARY"
test -f /opt/cam/rtc2rec.yaml
test -f /etc/systemd/system/rtc2rec.service
mountpoint -q /mnt/4tb
test -d /mnt/4tb/cam/rtc2rec
if [[ -n "$EXPECTED_HASH" ]]; then
  test "$(sha256sum "$REMOTE_BINARY" | awk '{print $1}')" = "$EXPECTED_HASH"
fi
printf 'active=%s\n' "$(systemctl is-active rtc2rec.service)"
systemctl show rtc2rec.service -p MainPID -p NRestarts -p ExecStart
sha256sum "$REMOTE_BINARY" "$ROLLBACK" 2>/dev/null || true
stat -c 'config=%n:%s:%a:%Y' /opt/cam/rtc2rec.yaml
stat -c 'unit=%n:%s:%a:%Y' /etc/systemd/system/rtc2rec.service
ss -ltn | grep -E ':(1984|8554|8555)\b'
REMOTE
  } | remote
}

if [[ "$mode" == --check ]]; then
  printf 'local=%s\n' "$local_hash"
  remote_check
  exit 0
fi

remote /bin/bash -s <<'REMOTE'
set -euo pipefail
exec 9>/opt/cam/.deploy-pod_T33.lock
flock -n 9
test "$(systemctl is-active rtc2rec.service)" = active
test -f /opt/cam/rtc2rec
test -f /opt/cam/rtc2rec.yaml
test -f /etc/systemd/system/rtc2rec.service
test ! -e /opt/cam/.rtc2rec_T33.new
if [[ -e /opt/cam/rtc2rec.before_T33 ]]; then
  test -f /opt/cam/rtc2rec.before_T33
fi
REMOTE
copy_binary
remote /bin/bash -s <<'REMOTE'
set -euo pipefail
exec 9>/opt/cam/.deploy-pod_T33.lock
flock -n 9
test -f /opt/cam/.rtc2rec_T33.new
chmod --reference=/opt/cam/rtc2rec /opt/cam/.rtc2rec_T33.new
chown --reference=/opt/cam/rtc2rec /opt/cam/.rtc2rec_T33.new
if [[ ! -e /opt/cam/rtc2rec.before_T33 ]]; then
  cp --preserve=all /opt/cam/rtc2rec /opt/cam/rtc2rec.before_T33
fi
mv -- /opt/cam/.rtc2rec_T33.new /opt/cam/rtc2rec
systemctl restart rtc2rec.service
if ! systemctl is-active --quiet rtc2rec.service; then
  cp --preserve=all /opt/cam/rtc2rec.before_T33 /opt/cam/rtc2rec
  systemctl restart rtc2rec.service || true
  exit 1
fi
REMOTE
remote_check "$local_hash"
printf 'deployed=%s\n' "$local_hash"
