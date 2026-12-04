#!/bin/sh
# Only destination writes: a marked removable filesystem, never internal storage.
PATH=/bin:/sbin:/usr/bin:/usr/sbin
export PATH
umask 077
# Discover only existing mounts carrying our unique experiment marker.
USB=
while read -r dev mount rest; do
    case "$dev" in /dev/sd*|/dev/usb*) ;; *) continue ;; esac
    case "$mount" in *\\*) continue ;; esac
    if [ -f "$mount/BAR1300-PROBE-ID.txt" ] &&
       [ "$(cat "$mount/BAR1300-PROBE-ID.txt")" = 'bar1300-observe-v1' ]; then
        USB=$mount
        break
    fi
done < /proc/mounts
[ -n "$USB" ] || exit 1
# mkdir is exclusive: no overwrite, and at most one capture per insertion/run.
OUT="$USB/BAR1300-RESULT"
mkdir "$OUT" 2>/dev/null || exit 0
exec > "$OUT/observations.txt" 2>&1
printf 'BAR1300 USB observation v1\n'
printf 'Entry argument: %s\n' "${1:-unknown}"
date -u
id
uname -a
printf '\n--- bounded proc/system identity ---\n'
for f in /proc/version /proc/cpuinfo /proc/meminfo /proc/mounts /proc/partitions /proc/net/route /proc/net/dev /etc/os-release /etc/version /etc/issue; do
    if [ -f "$f" ] && [ -r "$f" ]; then
        printf '\n--- %s ---\n' "$f"
        head -c 16384 "$f"
    fi
done
printf '\n--- network addresses (no requests) ---\n'
if command -v ip >/dev/null 2>&1; then
    ip -o addr show
elif command -v ifconfig >/dev/null 2>&1; then
    ifconfig -a
fi
printf '\n--- top-level filename inventories, no recursive reads ---\n'
for d in /mnt /media /tmp /data /etc; do
    printf '\n--- %s ---\n' "$d"
    ls "$d" 2>/dev/null | head -c 16384
done
printf '\nCAPTURE_COMPLETE\n'
# No sync command: leave device-wide flushing to the normal USB lifecycle.
