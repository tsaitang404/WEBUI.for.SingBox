#!/system/bin/sh
set -eu
export PATH=/system/bin:/system/xbin:/vendor/bin:/product/bin
umask 077
base=/data/adb/f50-hotspot-proxy
state=/dev/f50-hotspot-proxy
export F50_HOTSPOT_STATE="$state"
cd "$base"
[ ! -e disabled ] || exit 0
mkdir -p "$state"
chmod 700 "$state"
echo "$$" >"$state/supervisor.pid"
core=; firewall=; health=; broker=
cmdhas(){ [ -r "/proc/$1/cmdline" ] && tr '\000' ' ' <"/proc/$1/cmdline" | grep -Fq "$2"; }
childstop(){
 [ -n "$1" ] || return 0
 if cmdhas "$1" "$2"; then
  kill -TERM "$1" 2>/dev/null || true
  for n in 1 2 3 4 5 6 7 8; do
   ! cmdhas "$1" "$2" && break
   sleep .5
  done
 fi
 if cmdhas "$1" "$2"; then return 1; fi
 wait "$1" 2>/dev/null || true
}
stopchildren(){
 rc=0
 childstop "$health" "$base/failover.sh" || rc=1
 childstop "$firewall" "$base/firewall.sh live" || rc=1
 childstop "$core" "$base/sing-box run" || rc=1
 health=; firewall=; core=
 rm -f "$state/actual.pid" "$state/silk.ok" "$state/soul.ok"
 return "$rc"
}
finish(){
 childstop "$broker" "$base/hotspot-manager" || true
 stopchildren || true
 rm -f "$state/supervisor.pid"
}
trap finish EXIT
trap 'exit 0' HUP INT TERM
api(){ curl -fsS --max-time 2 -K "$base/clash.curlrc" http://127.0.0.1:17986/proxies/default-egress >/dev/null 2>&1; }
ready(){
 [ "$(getprop sys.boot_completed)" = 1 ] &&
 ip -4 addr show dev br0 2>/dev/null | grep -q '192.168.0.1/24' &&
 ip -4 route get 1.1.1.1 2>/dev/null | grep -Eq 'dev[[:space:]]+sipa_eth[0-9]' &&
 ip -6 addr show dev lo 2>/dev/null | grep -q '::1/128'
}
conflict(){
 ss -ltnup | grep -Eq ':(17981|17982|17983|17984|17985|17986)[[:space:]]' ||
 iptables -w 2 -t mangle -S F50PILOT4 >/dev/null 2>&1 ||
 ip6tables -w 2 -t mangle -S F50PILOT6 >/dev/null 2>&1 ||
 ip -4 rule show | grep -q '^9000:' ||
 ip -6 rule show | grep -q '^9000:'
}
hooks(){
 iptables -w 2 -t mangle -C PREROUTING -i br0 -s 192.168.0.0/24 -j F50PILOT4 >/dev/null 2>&1 &&
 ip6tables -w 2 -t mangle -C PREROUTING -i br0 -j F50PILOT6 >/dev/null 2>&1
}
startchildren(){
 conflict && return 1
 "$base/sing-box" run -D "$base" -c "$base/pilot.json" </dev/null >"$base/sing-box.log" 2>&1 9>&- &
 core=$!
 for n in 1 2 3 4 5 6 7 8; do
  if cmdhas "$core" "$base/sing-box run" && api; then break; fi
  sleep .5
 done
 cmdhas "$core" "$base/sing-box run" && api || return 1
 printf '%s\n' "$core" >"$state/actual.pid"
 /system/bin/sh "$base/firewall.sh" live </dev/null >"$base/firewall.log" 2>&1 9>&- &
 firewall=$!
 for n in 1 2 3 4 5 6 7 8; do grep -q '^ready$' "$base/firewall.log" && break; sleep .5; done
 grep -q '^ready$' "$base/firewall.log" && hooks || return 1
 /system/bin/sh "$base/failover.sh" </dev/null >"$base/failover.log" 2>&1 9>&- &
 health=$!
 return 0
}
startbroker(){
 if ! [ -x "$base/hotspot-manager" ]; then return 0; fi
 if [ -n "$broker" ] && cmdhas "$broker" "$base/hotspot-manager"; then return 0; fi
 "$base/hotspot-manager" </dev/null >"$base/hotspot-manager.log" 2>&1 9>&- &
 broker=$!
}
echo "$(date -u +%FT%TZ) supervisor awaiting Android boot and hotspot"
while [ ! -e disabled ]; do
 startbroker
 if ready && ! conflict; then
  if startchildren; then
   echo "$(date -u +%FT%TZ) hotspot split routing ready"
   while [ ! -e disabled ] && [ ! -e "$state/reload" ] && cmdhas "$core" "$base/sing-box run" && cmdhas "$firewall" "$base/firewall.sh live" && cmdhas "$health" "$base/failover.sh" && hooks; do
    sleep 5
   done
  fi
  stopchildren || exit 1
  if [ -e "$state/reload" ]; then rm -f "$state/reload"; continue; fi
 fi
 sleep 10
done
