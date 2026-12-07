#!/system/bin/sh
export PATH=/system/bin:/system/xbin:/vendor/bin:/product/bin
umask 077
base=/data/adb/f50-hotspot-proxy
[ -x "$base/supervisor.sh" ] && [ ! -e "$base/disabled" ] || exit 0
state=/dev/f50-hotspot-proxy
mkdir -p "$state" || exit 1
chmod 700 "$state"
/system/bin/nohup /system/bin/setsid /data/adb/magisk/busybox flock -n "$state/supervisor.lock" /system/bin/sh "$base/supervisor.sh" </dev/null >>"$base/supervisor.log" 2>&1 &
exit 0
