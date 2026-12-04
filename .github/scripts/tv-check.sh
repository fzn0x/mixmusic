#!/usr/bin/env bash
# Opens MixMusic's TV build in Android TV's emulator, which the Android
# job starts (#1013), and checks it there: the TV's home screen lists it,
# by the leanback launcher's category; it opens from there, and
# phone-check.sh reads its window; it knows it runs on a TV, as its log
# says; and the TV's screen, 960 by 540 DIPs, shows the computer's layout.
# The APK is the TV build of e2e.go, debuggable, as android-check.sh's.
#
#   bash .github/scripts/tv-check.sh mixmusic-tv-e2e.apk
set -euo pipefail

apk=$1
aapt2=$(ls "$ANDROID_HOME"/build-tools/*/aapt2 | sort -V | tail -n 1)
pkg=$("$aapt2" dump packagename "$apk")
# A crash of the emulator's software GPU, as in android-check.sh, leaves
# emulator-crashed, and ci.yml runs the check again on a new emulator.
. .github/scripts/emulator-crash.sh
# Google TV's Play Store scans each app adb installs, and its own services
# start for a minute or more after it boots: on the runner's emulator, they
# took the CPU as MixMusic started, which didn't answer in time (an ANR).
# The check leaves out the scan, and waits for the TV to settle first.
adb shell settings put global verifier_verify_adb_installs 0 || true
adb shell settings put global package_verifier_enable 0 || true
adb install -r "$apk"
# On a TV, Android kills an app that leaves its input waiting 5 seconds,
# with no dialog to wait for it, as a phone shows. MixMusic's first frame
# took the runner's software GPU over 4 seconds on a 720p TV's screen, and
# Android killed it soon after, as it didn't answer. The check sets the
# TV's screen to 960 by 540 pixels at 160 DPI: the same 960 by 540 DIPs,
# so the same layout, with 56% of the pixels to draw.
adb shell wm size 960x540
adb shell wm density 160
load=
for _ in $(seq 60); do
	load=$(adb shell cat /proc/loadavg | cut -d' ' -f1)
	awk -v l="$load" 'BEGIN { exit !(l < 4) }' && break
	sleep 3
done
echo "The TV's load as MixMusic opens: $load. The runner's memory free: $(free -m | awk '/^Mem/ {print $7}') MB."
# The screen the layout depends on.
echo "The TV's screen: $(adb shell wm size | tr -d '\r'), $(adb shell wm density | tr -d '\r')."
failed=0
fail() {
	echo "::error::$1"
	failed=1
}

home=$(adb shell cmd package query-activities --brief -a android.intent.action.MAIN \
	-c android.intent.category.LEANBACK_LAUNCHER | tr -d '\r')
echo "The TV's home screen lists:"
echo "$home"
grep -q "^ *$pkg/" <<<"$home" || fail "The TV's home screen doesn't list MixMusic."

# As the home screen opens it, with MyGo's automation.
adb shell am start -W -a android.intent.action.MAIN -c android.intent.category.LEANBACK_LAUNCHER \
	-n "$pkg/dev.mygo.MyGoActivity" --es mygo.env MYGO_AUTOMATION=@mixmusic
adb forward tcp:9000 localabstract:mixmusic
status=0
bash .github/scripts/phone-check.sh tcp:localhost:9000 mixmusic-tv.png \
	adb shell run-as "$pkg" cat files/MixMusic/logs/mixmusic.log || status=$?

# MixMusic's log, from its file: phone-check.sh keeps app.log only once
# MixMusic answered.
adb shell run-as "$pkg" cat files/MixMusic/logs/mixmusic.log >tv-app.log 2>&1 || true
grep -q 'mixmusic: the TV build, on a TV: true' tv-app.log || fail "MixMusic doesn't know it runs on a TV."
if [ "$status" = 0 ]; then
	if mygo-automation open --socket tcp:localhost:9000; then
		mygo-automation snapshot >snapshot.txt 2>&1 || true
		grep -q 'key=shuffle' snapshot.txt || fail "The TV's screen doesn't show the computer's layout."
		mygo-automation close
	else
		fail "MixMusic no longer listened for automation."
	fi
fi
[ "$failed" = 0 ] || status=1

# What Android logged of MixMusic, as android-check.sh keeps it: a crash's
# report, a native one's too, and an app not responding.
if [ "$status" != 0 ]; then
	echo "Android's log of MixMusic:"
	androidlog -s mygo Go AndroidRuntime DEBUG libc ActivityManager:W WindowManager:W
	# Where each of MixMusic's threads was when it didn't answer.
	if adb get-state >/dev/null 2>&1; then
		echo "Android's report of MixMusic not answering:"
		timeout 60 adb shell dumpsys dropbox --print data_app_anr | head -n 400 || true
	fi
fi
exit "$status"
