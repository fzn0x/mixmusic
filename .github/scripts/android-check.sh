#!/usr/bin/env bash
# Opens MixMusic in Android's emulator, which the Android job starts, and
# checks it there with phone-check.sh (#885). The APK is the build of
# e2e.go, debuggable: only such a build takes the environment from its
# launch, and lets run-as read its files and write them.
#
# Then it plays a song of the phone's own music, and checks the phone's
# media session (#888): it shows the song, playing, from a service in the
# foreground, with its notification, pauses and plays again as its
# controls ask, and plays on with the screen off and Android idle.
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

failed=0
fail() {
	echo "::error::$1"
	failed=1
}

# put copies a file to a path in the app's folder, which run-as writes.
put() {
	adb push "$1" /data/local/tmp/mixmusic-put >/dev/null
	adb shell "cat /data/local/tmp/mixmusic-put | run-as $pkg sh -c 'cat >$2'"
	adb shell rm /data/local/tmp/mixmusic-put
}

# session prints MixMusic's media session, as Android tells it.
session() {
	local all
	all=$(adb shell dumpsys media_session)
	grep -A 30 -F "$pkg/MixMusic" <<<"$all" || true
}

# state tells whether the session's state is $1: 3 plays and 2 is paused,
# which Android prints as 3 or as PLAYING(3).
state() {
	local s
	s=$(session)
	grep -Eq "PlaybackState \{state=([A-Z_]+\()?$1[,)]" <<<"$s"
}

# position prints where the song is, in milliseconds, as the session last
# told: at its pause, where it paused.
position() {
	local s
	s=$(session)
	grep -Eo 'PlaybackState \{state=[^,]*, position=[0-9]+' <<<"$s" | grep -Eo '[0-9]+$' | sed -n 1p || true
}

# waitstate waits up to $2 seconds for the session's state $1.
waitstate() {
	for _ in $(seq "$2"); do
		state "$1" && return 0
		sleep 1
	done
	return 1
}

# The phone's music: a folder of the app's own, with a minute and a half
# of a quiet tone, which Settings › Playback › Music on this computer holds.
adb shell am force-stop "$pkg"
python3 - <<'EOF'
import math, struct, wave
rate = 44100
with wave.open("Tone.wav", "wb") as w:
    w.setnchannels(1)
    w.setsampwidth(2)
    w.setframerate(rate)
    w.writeframes(b"".join(struct.pack("<h", int(3000 * math.sin(2 * math.pi * 440 * i / rate))) for i in range(rate * 90)))
EOF
home=$(adb shell run-as "$pkg" pwd | tr -d '\r')/files
adb shell run-as "$pkg" mkdir -p files/Music
put Tone.wav files/Music/Tone.wav
adb shell run-as "$pkg" cat files/MixMusic/settings.json >settings.json
jq --arg music "$home/Music" '.musicFolders = [$music]' settings.json >settings.new.json
put settings.new.json files/MixMusic/settings.json

# MixMusic plays it, muted, as its captures play (capture.go): the phone's
# own output plays it all the same.
adb shell am start -W -n "$pkg/dev.mygo.MyGoActivity" --es mygo.env "'MIXMUSIC_CAPTURE=$home/capture
MIXMUSIC_CAPTURE_ROUTES=act:wait:10s|act:mute|act:local'"
if waitstate 3 90; then
	# An output that can't play fails at once, and pauses the engine:
	# still playing a while later, it plays.
	sleep 5
	state 3 || fail "The phone's media session stopped playing: the output failed."
	grep -q 'description=Tone' <<<"$(session)" || fail "The phone's media session doesn't show the song."
	grep -q 'isForeground=true' <<<"$(adb shell dumpsys activity services "$pkg")" ||
		fail "MixMusic plays with no service in the foreground."
	grep -q "pkg=$pkg" <<<"$(adb shell dumpsys notification --noredact)" ||
		fail "Android shows no notification of MixMusic's media session."
	adb shell cmd statusbar expand-notifications || true
	sleep 2
	adb exec-out screencap -p >mixmusic-android-session.png || echo "::warning::No screenshot of the notification."
	adb shell cmd statusbar collapse || true
	# The controls: the notification's buttons, headphones' and a car's
	# send these.
	adb shell cmd media_session dispatch pause || fail "Android couldn't send the media key pause."
	waitstate 2 30 || fail "The phone's media controls didn't pause MixMusic."
	before=$(position)
	adb shell cmd media_session dispatch play || fail "Android couldn't send the media key play."
	waitstate 3 30 || fail "The phone's media controls didn't play MixMusic again."
	# The screen off, and Android idle, as a phone in a pocket: the service
	# in the foreground plays on. Paused after, the song is 20 s further.
	adb shell dumpsys battery unplug || true
	adb shell input keyevent KEYCODE_SLEEP
	adb shell dumpsys deviceidle force-idle || echo "::warning::Android didn't go idle."
	sleep 20
	adb shell dumpsys deviceidle unforce || true
	adb shell dumpsys battery reset || true
	adb shell input keyevent KEYCODE_WAKEUP
	adb shell cmd media_session dispatch pause || fail "Android couldn't send the media key pause."
	if waitstate 2 30; then
		after=$(position)
		echo "The song was at ${before:-?} ms, and ${after:-?} ms after 20 s with the screen off."
		if [ -z "$before" ] || [ -z "$after" ]; then
			fail "The phone's media session has no position."
		elif [ $((after - before)) -lt 15000 ]; then
			fail "MixMusic played $(((after - before) / 1000)) s of 20 with the screen off: Android stopped it."
		fi
	else
		fail "The phone's media controls didn't pause MixMusic with the screen off."
	fi
else
	fail "The phone's media session never played the phone's music."
fi
echo "MixMusic's media session:"
session
adb shell am force-stop "$pkg"
echo "MixMusic's log:"
adb shell run-as "$pkg" cat files/MixMusic/logs/mixmusic.log || true
[ "$failed" = 0 ] || status=1

# What Android logged of MixMusic, a crash's report among it.
adb logcat -d -s mygo Go AndroidRuntime >logcat.txt || true
if [ "$status" != 0 ]; then
	echo "Android's log of MixMusic:"
	cat logcat.txt
fi
exit "$status"
