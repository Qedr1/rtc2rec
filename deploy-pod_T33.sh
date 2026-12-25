#!/usr/bin/env bash
set -euo pipefail
umask 077

binary=${1:-./go2rtc}
host=${DEPLOY_HOST:-root@192.168.7.221}
remote=/opt/cam/rtc2rec
temporary=/opt/cam/rtc2rec.new
ssh_options=(-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new)

test -f "$binary"
scp "${ssh_options[@]}" "$binary" "$host:$temporary"
ssh "${ssh_options[@]}" "$host" /bin/bash -s <<'REMOTE'
set -euo pipefail
remote=/opt/cam/rtc2rec
temporary=/opt/cam/rtc2rec.new
old=/opt/cam/rtc2rec.old
unit=/etc/systemd/system/rtc2rec.service
trap 'rm -- "$temporary" 2>/dev/null || true' EXIT

test -f "$temporary"
if [[ -f "$remote" ]]; then
    cp --preserve=all "$remote" "$old"
    chmod --reference="$remote" "$temporary"
    chown --reference="$remote" "$temporary"
else
    chmod 0755 "$temporary"
fi
mv -- "$temporary" "$remote"

if [[ ! -f "$unit" ]]; then
    cat >"$unit" <<'UNIT'
[Unit]
Description=rtc2rec motion recorder
Wants=network-online.target
After=network-online.target
RequiresMountsFor=/mnt/4tb/cam/rtc2rec
ConditionPathIsMountPoint=/mnt/4tb

[Service]
Type=exec
WorkingDirectory=/opt/cam
ExecStart=/opt/cam/rtc2rec -c /opt/cam/rtc2rec.yaml
Restart=on-failure
RestartSec=5
TimeoutStopSec=30
UMask=0077
NoNewPrivileges=yes
ProtectHome=yes
PrivateTmp=yes
ProtectSystem=strict
ReadWritePaths=/opt/cam/rtc2rec.yaml /mnt/4tb/cam/rtc2rec
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
UNIT
fi

systemctl daemon-reload
systemctl restart rtc2rec.service
test "$(systemctl is-active rtc2rec.service)" = active
REMOTE

printf 'deployed %s to %s\n' "$binary" "$host"
