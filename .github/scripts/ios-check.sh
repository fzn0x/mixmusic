#!/usr/bin/env bash
# Opens MixMusic in an iPhone simulator and checks it there with
# phone-check.sh (#885). The app is the simulator's build of e2e.go, with
# -debug: only such a build listens for MyGo's automation. The simulator
# shares the Mac's files, so the socket is in /tmp.
#
#   bash .github/scripts/ios-check.sh build/ios-simulator/MixMusic.app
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
xcrun simctl boot "$udid"
xcrun simctl bootstatus "$udid" -b
xcrun simctl install "$udid" "$app"
id=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")
SIMCTL_CHILD_MYGO_AUTOMATION=/tmp/mixmusic.sock xcrun simctl launch \
	--stdout="$PWD/ios-stdout.txt" --stderr="$PWD/ios-stderr.txt" "$udid" "$id"
data=$(xcrun simctl get_app_container "$udid" "$id" data)
status=0
bash .github/scripts/phone-check.sh /tmp/mixmusic.sock mixmusic-ios.png \
	cat "$data/Library/Application Support/MixMusic/logs/mixmusic.log" || status=$?
if [ "$status" != 0 ]; then
	echo "MixMusic's standard error:"
	cat ios-stderr.txt || true
fi
exit "$status"
