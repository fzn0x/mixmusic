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

# The emulator's software GPU (the runner has no other) at times crashes
# the emulator, or Android's system server, as MixMusic's window resizes:
# MyGo makes its EGL surface anew on each new size, which a phone's GPU
# and the emulator's on a computer with one take. That is no failure of
# MixMusic's: crashed says so, and leaves emulator-crashed for ci.yml,
# which runs this check again on a new emulator, up to twice. MixMusic's
# own failures still fail, the emulator alive.
rm -f emulator-crashed
system=$(adb shell pidof system_server | tr -d '\r')
crashed() {
	[ -e emulator-crashed ] && return 0
	if adb get-state >/dev/null 2>&1; then
		[ "$(adb shell pidof system_server 2>/dev/null | tr -d '\r' || true)" = "$system" ] && return 1
		echo "::warning::Android's system server started again (process $system before): the emulator's software GPU crashed it, not MixMusic."
	else
		echo "::warning::The emulator stopped: its software GPU crashed, not MixMusic."
	fi
	touch emulator-crashed
}
ended() {
	local code=$?
	[ "$code" = 0 ] || crashed || true
	exit "$code"
}
trap ended EXIT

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

# notified waits up to $1 seconds for Android to list MixMusic's
# notification. A service in the foreground has one, but adb at times
# loses the emulator for a moment, and a dumpsys then tells nothing.
notified() {
	for _ in $(seq "$1"); do
		grep -q "pkg=$pkg" <<<"$(adb shell dumpsys notification --noredact || true)" && return 0
		sleep 1
	done
	return 1
}

# A tablet's window, resized as split screen and free-form windows resize
# it, and a display's density changed (#897): MixMusic lays the window out
# again by its width, in the same process, as MyGo's manifest keeps the
# activity through these changes. At a density of 160, a pixel is a dp:
# 800 wide shows two panes, 1280 the computer's layout and 480 the phone's,
# and 1200 by 1920 at 240 is 800 by 1280 dp, two panes again. Its smaller
# side is a tablet's: one under 600 dp is a phone's, which MixMusic holds
# upright (#895), so 1280 by 800 at 240, 853 by 533 dp, turned upright or
# not as Android took it, and showed two panes or the phone's layout.
# Then a second display, as a tablet's connected one.
layout() {
	local snap
	snap=$(mygo-automation snapshot 2>&1)
	if grep -q 'key=phone-tabs' <<<"$snap"; then
		echo phone
	elif grep -q 'key=shuffle' <<<"$snap"; then
		echo computer
	elif grep -q 'key=palette' <<<"$snap"; then
		echo two-panes
	else
		echo none
	fi
}
pid=$(adb shell pidof "$pkg" | tr -d '\r')
if mygo-automation open --socket tcp:localhost:9000; then
	adb shell wm density 160
	for step in "800x1280 160 two-panes" "1280x800 160 computer" "480x800 160 phone" "1200x1920 240 two-panes"; do
		read -r size density want <<<"$step"
		adb shell wm size "$size"
		adb shell wm density "$density"
		got=none
		for _ in $(seq 15); do
			sleep 1
			got=$(layout)
			[ "$got" = "$want" ] && break
		done
		now=$(adb shell pidof "$pkg" | tr -d '\r' || true)
		crashed && exit 1
		echo "A screen of $size at $density: the $got layout, process $now."
		[ "$got" = "$want" ] || fail "A screen of $size at $density shows the $got layout, not $want."
		[ "$now" = "$pid" ] || fail "A screen of $size at $density started MixMusic again: process $now, not $pid."
	done
	mygo-automation screenshot mixmusic-android-resized.png || echo "::warning::No screenshot of the resized window."
	# A connected display, 1280 by 800 at 160, the computer's layout, to
	# which MixMusic's task moves, and back: MyGo's surface is made again
	# on each.
	adb shell settings put global overlay_display_devices 1280x800/160
	display=""
	for _ in $(seq 15); do
		sleep 1
		# Nothing found yet is no failure: pipefail would end the script
		# here without a word, as the display comes a moment later.
		display=$(adb shell dumpsys display | grep -Eo 'mDisplayId=[1-9][0-9]*' | head -n 1 | cut -d= -f2 | tr -d '\r' || true)
		[ -n "$display" ] && break
	done
	task=$(adb shell dumpsys activity activities | grep -E "Task\{.*A=[0-9]+:$pkg" | grep -Eo '#[0-9]+' | head -n 1 | tr -d '#' || true)
	if [ -z "$display" ] || [ -z "$task" ]; then
		echo "::warning::No second display (${display:-none}) or no task of MixMusic (${task:-none}) to move to it."
	else
		for to in "$display computer" "0 two-panes"; do
			read -r id want <<<"$to"
			adb shell am display move-stack "$task" "$id" || fail "Android didn't move MixMusic's task $task to display $id."
			got=none
			for _ in $(seq 15); do
				sleep 1
				got=$(layout)
				[ "$got" = "$want" ] && break
			done
			now=$(adb shell pidof "$pkg" | tr -d '\r' || true)
			crashed && exit 1
			echo "On display $id: the $got layout, process $now."
			[ "$got" = "$want" ] || fail "On display $id, MixMusic shows the $got layout, not $want."
			[ "$now" = "$pid" ] || fail "Moved to display $id, MixMusic started again: process $now, not $pid."
		done
		mygo-automation screenshot mixmusic-android-display.png || echo "::warning::No screenshot after the second display."
	fi
	adb shell settings delete global overlay_display_devices
	mygo-automation close
else
	fail "MixMusic no longer listened for automation."
fi
adb shell wm size reset
adb shell wm density reset

# The phone's music: Android's Music folder, which MixMusic reads once the
# user lets it (#902), as pm grant does here, with a minute and a half of a
# quiet tone.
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
adb shell mkdir -p /sdcard/Music
adb push Tone.wav /sdcard/Music/Tone.wav >/dev/null
adb shell pm grant "$pkg" android.permission.READ_MEDIA_AUDIO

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
	notified 15 || fail "Android shows no notification of MixMusic's media session."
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

# What Android logged of MixMusic, a crash's report among it. With the
# emulator gone, logcat would wait for it until the job's time ran out.
if adb get-state >/dev/null 2>&1; then
	timeout 60 adb logcat -d -s mygo Go AndroidRuntime >logcat.txt || true
else
	echo "The emulator is gone, and Android's log with it." >logcat.txt
fi
if [ "$status" != 0 ]; then
	echo "Android's log of MixMusic:"
	cat logcat.txt
fi
exit "$status"
