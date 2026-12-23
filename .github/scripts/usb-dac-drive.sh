#!/usr/bin/env bash
# Drives the USB audio DAC that QEMU gives Android's emulator
# (usb-dac-emulator.yml, #1209) through MixMusic's own code: a test binary
# the workflow builds, and passes here with the name of its test, run as
# root over adb with MIXMUSIC_USB_DAC set to the DAC's node.
# TestEmulatorDAC, of internal/audio/usbaudio/usbfs built for linux/amd64
# (emulator_linux_test.go), reads the DAC's descriptors, plays silence,
# gives the DAC back to the kernel's driver in either order, reads and
# sets its volume, and kills a program that holds it. TestEmulatorDriver,
# of internal/audio/output built for android/amd64
# (usbdac_emulator_test.go), plays a tone through the driver itself,
# readHold and playDAC, and gives the DAC back as the driver does.
# The log has everything; the job's summary has a table of what each
# subtest found. Findings don't fail the job, a failed subtest included,
# so that each Android version reports: it fails only where adb, the push
# or the binary itself doesn't work. With must-pass as a third argument, a
# failed test, or no DAC to drive, fails the job too, once the summary is
# written: the workflow gives it to TestEmulatorDriver, the only proof in
# CI that the driver plays and gives the DAC back.
set -uo pipefail

usage="usage: usb-dac-drive.sh <test binary> <test> [must-pass]"
bin="${1:?$usage}"
test="${2:?$usage}"
must="${3:-}"
if [ -n "$must" ] && [ "$must" != must-pass ]; then
	echo "$usage" >&2
	exit 2
fi
dest="/data/local/tmp/$(basename "$bin")"
log="$(mktemp)"
summary() {
	if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then printf '%s\n' "$@" >>"$GITHUB_STEP_SUMMARY"; fi
}

adb wait-for-device
# The probe made adb root already; again where it didn't.
if [ "$(adb shell id -u | tr -d '\r')" != 0 ]; then
	adb root
	sleep 3
	adb wait-for-device
fi
release="$(adb shell getprop ro.build.version.release | tr -d '\r')"
sdk="$(adb shell getprop ro.build.version.sdk | tr -d '\r')"
if [ "$(adb shell id -u | tr -d '\r')" != 0 ]; then
	echo "::error::adb isn't root on Android $release (API $sdk)"
	exit 1
fi
summary "### $test, Android $release (API $sdk)" ""

dac="$(adb shell 'for d in /sys/bus/usb/devices/*; do [ -f $d/idVendor ] && [ "$(cat $d/idVendor):$(cat $d/idProduct)" = "46f4:0002" ] && echo "$(cat $d/busnum) $(cat $d/devnum)"; done' | tr -d '\r' | head -n 1)"
if [ -z "$dac" ]; then
	echo "No DAC (46f4:0002) in sysfs: nothing to drive."
	summary "No DAC (46f4:0002) in sysfs: nothing to drive."
	if [ -n "$must" ]; then
		echo "::error::$test must pass, but Android $release (API $sdk) has no DAC to drive"
		exit 1
	fi
	exit 0
fi
read -r bus devnum <<<"$dac"
node="$(printf '/dev/bus/usb/%03d/%03d' "$bus" "$devnum")"
echo "The DAC's node: $node"

if ! adb push "$bin" "$dest"; then
	echo "::error::adb push of the test binary failed"
	exit 1
fi
adb shell chmod 755 "$dest"

# -test.timeout ends a test that hangs, with each goroutine's stack; the
# timeout around adb ends an adb that hangs.
timeout 600 adb shell "cd /data/local/tmp && TMPDIR=/data/local/tmp MIXMUSIC_USB_DAC=$node $dest -test.v -test.timeout=5m -test.run='^$test\$'" 2>&1 | tr -d '\r' | tee "$log"
code=${PIPESTATUS[0]}
if ! grep -q "^=== RUN   $test\$" "$log"; then
	echo "::error::The test binary didn't run (exit $code)"
	summary "The test binary didn't run (exit $code)."
	exit 1
fi
case "$code" in
0) said="each subtest passed" ;;
1) said="a subtest failed, a finding" ;;
124) said="stopped after 10 minutes"; echo "::warning::The test ran for 10 minutes and was stopped" ;;
*) said="a finding, see the log" ;;
esac

echo
echo "After the test:"
adb shell 'cat /proc/asound/cards; for i in /sys/bus/usb/devices/*:*; do [ -f "$i/bInterfaceClass" ] && echo "$(basename $i): class $(cat $i/bInterfaceClass) subclass $(cat $i/bInterfaceSubClass) driver $(basename "$(readlink $i/driver 2>/dev/null)" 2>/dev/null)"; done' | tr -d '\r'
echo
echo "The kernel's messages of USB and sound:"
adb shell 'dmesg | grep -i -E "usbfs|snd.usb|usb-audio|usb [0-9]-" | tail -n 80' | tr -d '\r'

# A table for the test, and for each subtest: its "result:" lines, then
# its other lines, as a failure's message, where it has any. A test with
# subtests and no lines of its own has none.
summary "The test binary exited with $code: $said." ""
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
	awk -v t="$test" '
		function cell(s) { gsub(/\|/, "\\|", s); return s }
		function track(nm) { if (!(nm in seen)) { seen[nm] = 1; order[++n] = nm } }
		# The test's name, or its subtest's, of a name as go test prints it;
		# "" for another test.
		function key(nm) {
			if (nm == t) return t
			if (index(nm, t "/") == 1) return substr(nm, length(t) + 2)
			return ""
		}
		/^=== [A-Z]+ +/ {
			nm = $0; sub(/^=== [A-Z]+ +/, "", nm)
			name = key(nm)
			if (name != "") track(name)
			next
		}
		/^ *--- (PASS|FAIL|SKIP): / {
			s = $0; sub(/^ *--- /, "", s)
			st = s; sub(/:.*$/, "", st)
			nm = s; sub(/^[A-Z]+: /, "", nm); sub(/ \([0-9.]+s\)$/, "", nm)
			k = key(nm)
			if (k != "") { status[k] = st; track(k) }
			next
		}
		name != "" && /^ +[A-Za-z0-9_]+\.go:[0-9]+: result: / {
			r = $0; sub(/^ +[A-Za-z0-9_]+\.go:[0-9]+: result: /, "", r)
			k = r; v = ""
			if (index(r, " = ") > 0) { k = substr(r, 1, index(r, " = ") - 1); v = substr(r, index(r, " = ") + 3) }
			rows[name] = rows[name] "| " cell(k) " | " cell(v) " |\n"
			next
		}
		name != "" && /^ +[A-Za-z0-9_]+\.go:[0-9]+: / {
			r = $0; sub(/^ +/, "", r)
			notes[name] = notes[name] r "\n"
			next
		}
		END {
			for (i = 1; i <= n; i++) {
				nm = order[i]
				if (nm == t && n > 1 && rows[nm] == "" && notes[nm] == "") continue
				printf "#### %s: %s\n\n", nm, ((nm in status) ? status[nm] : "no result")
				if (rows[nm] != "") printf "| Finding | Value |\n|---|---|\n%s\n", rows[nm]
				if (notes[nm] != "") printf "```\n%s```\n\n", notes[nm]
			}
		}
	' "$log" >>"$GITHUB_STEP_SUMMARY"
	{
		echo '<details><summary>The test'"'"'s log</summary>'
		echo
		echo '```'
		cat "$log"
		echo '```'
		echo '</details>'
		echo
	} >>"$GITHUB_STEP_SUMMARY"
fi

if [ -n "$must" ] && [ "$code" != 0 ]; then
	echo "::error::$test must pass, and on Android $release (API $sdk) it didn't: $said (exit $code)"
	exit 1
fi
