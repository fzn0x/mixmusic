#!/usr/bin/env bash
# Opens MixMusic in an iPhone simulator and checks it there with
# phone-check.sh (#885). The app is the simulator's build of e2e.go, with
# -debug: only such a build listens for MyGo's automation. The simulator
# shares the Mac's files, so the socket is in /tmp.
#
#   bash .github/scripts/ios-check.sh build/ios-simulator/MixMusic.app
#
# With "boot" in place of an app, it only starts that simulator, which takes
# about 2 minutes: the job does so beside its builds, then checks the app in
# it.
set -euo pipefail

app=$1
# An iPhone of the newest iOS the runner's Xcode has.
udid=$(xcrun simctl list devices available -j | python3 -c '
import json, re, sys
runtimes = json.load(sys.stdin)["devices"]
def version(name):
    return [int(n) for n in re.findall(r"\d+", name.rsplit(".", 1)[-1])]
for runtime in sorted((r for r in runtimes if ".iOS-" in r), key=version, reverse=True):
    phones = [d for d in runtimes[runtime] if d["name"].startswith("iPhone")]
    if phones:
        print(phones[0]["udid"])
        break
')
if [ -z "$udid" ]; then
	echo "::error::The runner has no iPhone simulator."
	exit 1
fi
# It waits until the simulator is up, and starts it (-b) if "boot" didn't.
xcrun simctl bootstatus "$udid" -b
if [ "$app" = boot ]; then
	exit
fi
xcrun simctl install "$udid" "$app"
id=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")
SIMCTL_CHILD_MYGO_AUTOMATION=/tmp/mixmusic.sock xcrun simctl launch \
	--stdout="$PWD/ios-stdout.txt" --stderr="$PWD/ios-stderr.txt" "$udid" "$id"
data=$(xcrun simctl get_app_container "$udid" "$id" data)
status=0
bash .github/scripts/phone-check.sh /tmp/mixmusic.sock mixmusic-ios.png \
	cat "$data/Library/Application Support/MixMusic/logs/mixmusic.log" || status=$?

# A computer with remote control on, as the runner announces one, with
# dns-sd, and listens at its port: MixMusic on the iPhone finds it by
# Bonjour (#982), as the simulator browses the Mac's network, and lists it
# on the page of the computers, which the More tab opens.
version=$(sed -n 's/^const version = \([0-9]*\)$/\1/p' internal/remote/wire.go)
python3 -m http.server 52399 --bind 0.0.0.0 >/dev/null 2>&1 &
listener=$!
dns-sd -R "MixMusic ci0001" _mixmusic._tcp local 52399 id=ci0001 "name=CI Mac" "v=$version" >/dev/null &
announcer=$!
trap 'kill "$listener" "$announcer" 2>/dev/null || true' EXIT
# mDNS probes a name a second or two before it announces it: the page
# looks once the Mac's own Bonjour lists the computer, up to 10 s.
dns-sd -B _mixmusic._tcp local >dns-sd-browse.txt 2>&1 &
browser=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
	if grep -q "MixMusic ci0001" dns-sd-browse.txt; then
		break
	fi
	sleep 1
done
kill "$browser" 2>/dev/null || true
grep -q "MixMusic ci0001" dns-sd-browse.txt ||
	echo "::warning::The Mac's own Bonjour didn't list the runner's computer within 10 s."
found=0
if mygo-automation open --socket /tmp/mixmusic.sock; then
	more=$(mygo-automation snapshot | sed -n 's/^ *\(@e[0-9]*\) \[tab\] "More".*/\1/p' | head -n 1)
	if [ -n "$more" ] && mygo-automation press "$more" --settle >/dev/null &&
		mygo-automation press key=more-remote --settle >/dev/null &&
		mygo-automation wait key=computer-ci0001 --timeout 60000; then
		found=1
		echo "The page of the computers lists the runner's, which Bonjour found."
	fi
	mygo-automation screenshot mixmusic-ios-computers.png || echo "::warning::No screenshot of the computers."
	mygo-automation snapshot || true
	mygo-automation close
fi
if [ "$found" = 0 ]; then
	echo "::error::MixMusic on the iPhone didn't find the computer the runner announces by Bonjour."
	status=1
fi

if [ "$status" != 0 ]; then
	echo "MixMusic's standard error:"
	cat ios-stderr.txt || true
fi
exit "$status"
