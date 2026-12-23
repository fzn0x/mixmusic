#!/usr/bin/env bash
# What Android's emulator sees of the USB audio DAC that QEMU gives it
# (usb-dac-emulator.yml, #1209), at two levels:
#   the kernel: the DAC (46f4:0002, "QEMU USB Audio") in sysfs, its node
#     under /dev/bus/usb and an ALSA card, which a program run as root
#     over adb can open;
#   apps: Android's USB host feature and UsbManager's list, which an app
#     such as MixMusic needs to ask for the DAC.
# It only reads, and writes what it finds to the log and the job's summary.
# It fails only when the emulator answers nothing: a missing DAC is a
# finding, not a failure.
set -uo pipefail

out="$(mktemp)"
say() { printf '%s\n' "$*" | tee -a "$out"; }
run() {
	local limit=150 got
	say ""
	say "\$ $*"
	got="$("$@" 2>&1)"
	printf '%s\n' "$got" | head -n "$limit" | tee -a "$out"
	if [ "$(printf '%s\n' "$got" | wc -l)" -gt "$limit" ]; then say "(cut at $limit lines)"; fi
}

adb wait-for-device
# google_apis images let adb be root, which dmesg and /dev/bus/usb need.
say "adb root: $(adb root 2>&1 | tr -d '\r')"
sleep 3
adb wait-for-device

release="$(adb shell getprop ro.build.version.release | tr -d '\r')"
sdk="$(adb shell getprop ro.build.version.sdk | tr -d '\r')"
if [ -z "$sdk" ]; then
	echo "::error::The emulator answers nothing over adb"
	exit 1
fi
say "Android $release (API $sdk), $(adb shell getprop ro.product.cpu.abi | tr -d '\r'), $(adb shell id | tr -d '\r')"
run adb shell 'uname -a'

# The kernel's USB and sound support, as built.
run adb shell 'zcat /proc/config.gz 2>/dev/null | grep -E "^CONFIG_(USB|USB_XHCI_HCD|USB_XHCI_PCI|USB_EHCI_HCD|USB_UHCI_HCD|SND_USB_AUDIO|SND_USB)=" || echo "no /proc/config.gz"'
# The PCI devices and their drivers: an xHCI controller is class 0x0c0330.
run adb shell 'for p in /sys/bus/pci/devices/*; do echo "$p $(cat $p/vendor):$(cat $p/device) class $(cat $p/class) driver $(basename "$(readlink $p/driver 2>/dev/null)" 2>/dev/null)"; done'
run adb shell 'ls /sys/bus/usb/devices/'
# Each USB device: its IDs, class, speed and name, then each interface's
# class and subclass (audio is class 01: subclass 01 control, 02 streaming).
run adb shell 'for d in /sys/bus/usb/devices/*; do
	[ -f "$d/idVendor" ] || continue
	echo "$d: $(cat $d/idVendor):$(cat $d/idProduct) class $(cat $d/bDeviceClass) speed $(cat $d/speed 2>/dev/null) \"$(cat $d/manufacturer 2>/dev/null) $(cat $d/product 2>/dev/null)\" busnum $(cat $d/busnum) devnum $(cat $d/devnum)"
	for i in "$d"/*:*; do
		[ -f "$i/bInterfaceClass" ] && echo "  $(basename $i): class $(cat $i/bInterfaceClass) subclass $(cat $i/bInterfaceSubClass) alt $(cat $i/bAlternateSetting) endpoints $(cat $i/bNumEndpoints) driver $(basename "$(readlink $i/driver 2>/dev/null)" 2>/dev/null)"
	done
done'
# The raw descriptors of every device that isn't a hub, as the driver
# would read them (usbaudio's parser takes these bytes).
run adb shell 'for d in /sys/bus/usb/devices/*; do
	[ -f "$d/descriptors" ] && [ "$(cat $d/bDeviceClass)" != "09" ] || continue
	echo "$d/descriptors:"; od -A d -t x1 "$d/descriptors"
done'
run adb shell 'ls -l /dev/bus/usb/*/'
run adb shell 'cat /proc/asound/cards; ls /dev/snd/'
run adb shell 'lsusb'
run adb shell 'pm list features | grep -i usb'
run adb shell 'dumpsys usb'
run adb shell 'dmesg | grep -i -E "xhci|usb [0-9]|usbcore|snd.usb|46f4|usb-audio"'
# The emulator's audio policy declares no USB module, so Android's own
# audio path lists no USB output here whatever the DAC does; MixMusic's
# driver doesn't go through it.
run adb shell 'dumpsys media.audio_policy | grep -i -B2 -A6 "usb"'

# The verdict, level by level.
dac="$(adb shell 'for d in /sys/bus/usb/devices/*; do [ -f $d/idVendor ] && [ "$(cat $d/idVendor):$(cat $d/idProduct)" = "46f4:0002" ] && echo "$d $(cat $d/busnum) $(cat $d/devnum)"; done' | tr -d '\r' | head -n 1)"
yn() { if [ -n "$1" ]; then echo yes; else echo no; fi; }
node="" card="" feature="" listed=""
if [ -n "$dac" ]; then
	set -- $dac
	node="$(adb shell "ls /dev/bus/usb/$(printf %03d "$2")/$(printf %03d "$3") 2>/dev/null" | tr -d '\r')"
fi
card="$(adb shell 'grep -i -E "usb|qemu" /proc/asound/cards' | tr -d '\r')"
feature="$(adb shell 'pm list features' | tr -d '\r' | grep -x 'feature:android.hardware.usb.host')"
listed="$(adb shell 'dumpsys usb' | tr -d '\r' | grep -i -E '46f4|QEMU USB Audio|/dev/bus/usb/' | head -n 3)"
say ""
say "Verdict, Android $release (API $sdk):"
say "  kernel: DAC in sysfs: $(yn "$dac"); its /dev/bus/usb node: $(yn "$node"); ALSA card: $(yn "$card")"
say "  apps: USB host feature: $(yn "$feature"); UsbManager lists it: $(yn "$listed")"

if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
	{
		echo "### Android $release (API $sdk)"
		echo
		echo "- Kernel: DAC in sysfs: $(yn "$dac"); /dev/bus/usb node: $(yn "$node"); ALSA card: $(yn "$card")"
		echo "- Apps: USB host feature: $(yn "$feature"); UsbManager lists it: $(yn "$listed")"
		echo
		echo '<details><summary>Everything the probe read</summary>'
		echo
		echo '```'
		cat "$out"
		echo '```'
		echo '</details>'
	} >>"$GITHUB_STEP_SUMMARY"
fi
