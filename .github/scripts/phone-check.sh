#!/usr/bin/env bash
# Checks MixMusic as it opens on a phone: in Android's emulator
# (android-check.sh) or an iPhone simulator (ios-check.sh), from a build
# with MyGo's automation (e2e.go). MixMusic on a phone starts without what
# belongs to computers (#885), so:
#
#   - its main window shows the player to MyGo's automation, as a screen
#     reader reads it, and its first start's page goes Home;
#   - its log has nothing of what phones leave out: the tray, the global
#     shortcuts and media keys, the taskbar's buttons, the keypad's +, the
#     links' registration, yt-dlp kept current; nor that it can't play, nor
#     that the single instance lock takes no later starts.
#
# It saves a screenshot of the window, and prints the window's elements and
# the log.
#
#   bash .github/scripts/phone-check.sh <socket> <screenshot.png> <command printing the log...>
#
# The socket is MYGO_AUTOMATION's, as mygo-automation's --socket takes it.
set -uo pipefail

if [ $# -lt 3 ]; then
	echo "usage: phone-check.sh <socket> <screenshot.png> <command printing the log...>" >&2
	exit 2
fi
socket=$1
shot=$2
shift 2
failed=0
fail() {
	echo "::error::$1"
	failed=1
}

# MixMusic listens once it runs: its first start copies its resources first.
opened=0
for _ in $(seq 90); do
	if mygo-automation open --socket "$socket"; then
		opened=1
		break
	fi
	sleep 2
done
if [ "$opened" = 0 ]; then
	echo "::error::MixMusic never listened for automation at $socket."
	"$@"
	exit 1
fi

# The player bar, as the main window shows it below every page.
player() { grep -q -e '\[button\] "Play"' -e '\[button\] "Pause"' snapshot.txt; }
for _ in $(seq 60); do
	mygo-automation snapshot >snapshot.txt 2>&1
	player && break
	sleep 2
done
cat snapshot.txt
player || fail "The main window shows no player."
# The first start's page of the services: Continue goes Home.
if grep -q 'key=welcome-continue' snapshot.txt; then
	# Again if the window made the page anew meanwhile, as it does once it
	# knows its size: the button found is gone then.
	pressed=0
	for _ in $(seq 5); do
		if mygo-automation press key=welcome-continue --settle; then
			pressed=1
			break
		fi
		sleep 1
	done
	[ "$pressed" = 1 ] || fail "Continue on the first start's page failed."
fi
mygo-automation screenshot "$shot" || echo "::warning::No screenshot of the window."
mygo-automation close

if ! "$@" >app.log 2>&1; then
	fail "MixMusic's log couldn't be read."
fi
echo "MixMusic's log:"
cat app.log
if grep -n -e 'mixmusic: tray:' -e 'mixmusic: media key' -e 'mixmusic: global shortcut' \
	-e "mixmusic: the taskbar's buttons" -e "mixmusic: the keypad's +" -e 'mixmusic: registering mixmusic links' \
	-e 'mixmusic: updating yt-dlp' -e 'mixmusic: updated yt-dlp' -e "mixmusic: can't play" \
	-e 'later instances cannot hand their command line over' app.log; then
	fail "MixMusic's log has, above, what a phone leaves out or must not fail at."
fi
exit "$failed"
