#!/usr/bin/env bash
# Opens MixMusic in Android's emulator, which the Android job starts, and
# checks it there with phone-check.sh (#885). The APK is the build of
# e2e.go, debuggable: only such a build takes the environment from its
# launch, and lets run-as read its files.
#
#   bash .github/scripts/android-check.sh mixmusic-e2e.apk
set -euo pipefail

apk=$1
aapt2=$(ls "$ANDROID_HOME"/build-tools/*/aapt2 | sort -V | tail -n 1)
pkg=$("$aapt2" dump packagename "$apk")
adb install -r "$apk"
# A socket of the abstract namespace, which adb forwards to: the app's
# files are out of adb's reach.
adb shell am start -W -n "$pkg/dev.mygo.MyGoActivity" --es mygo.env MYGO_AUTOMATION=@mixmusic
adb forward tcp:9000 localabstract:mixmusic
status=0
bash .github/scripts/phone-check.sh tcp:localhost:9000 mixmusic-android.png \
	adb shell run-as "$pkg" cat files/MixMusic/logs/mixmusic.log || status=$?
# What Android logged of MixMusic, a crash's report among it.
adb logcat -d -s mygo Go AndroidRuntime >logcat.txt || true
if [ "$status" != 0 ]; then
	echo "Android's log of MixMusic:"
	cat logcat.txt
fi
exit "$status"
