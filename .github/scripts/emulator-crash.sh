# Sourced by android-check.sh and tv-check.sh, as the emulator starts.
#
# The emulator's software GPU (the runner has no other) at times crashes
# the emulator, or Android's system server, as MixMusic's window resizes:
# MyGo makes its EGL surface anew on each new size, which a phone's GPU
# and the emulator's on a computer with one take. That is no failure of
# MixMusic's: crashed says so, and leaves emulator-crashed for ci.yml,
# which runs the check again on a new emulator. MixMusic's own failures
# still fail, the emulator alive.
rm -f emulator-crashed
system=$(adb shell pidof system_server | tr -d '\r')
crashed() {
	[ -e emulator-crashed ] && return 0
	if adb get-state >/dev/null 2>&1; then
		[ "$(adb shell pidof system_server 2>/dev/null | tr -d '\r' || true)" = "$system" ] && return 1
		echo "::warning::Android's system server started again (process $system before): the emulator's software GPU crashed it, not MixMusic."
	else
		echo "::warning::The emulator stopped: its software GPU crashed, not MixMusic."
		# Or the runner's kernel stopped it, short of memory: it says which.
		sudo dmesg 2>/dev/null | grep -i -E 'out of memory|killed process|segfault|qemu|emulator' | tail -5 || true
	fi
	touch emulator-crashed
}
# androidlog prints Android's log with logcat's arguments. With the emulator
# gone, logcat would wait for it until the job's time ran out.
androidlog() {
	if ! adb get-state >/dev/null 2>&1; then
		echo "The emulator is gone, and Android's log with it."
		return 0
	fi
	timeout 60 adb logcat -d "$@" || true
}
ended() {
	local code=$?
	[ "$code" = 0 ] || crashed || true
	exit "$code"
}
trap ended EXIT
