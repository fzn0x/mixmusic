// Package usbaudio is the part of MixMusic's own driver of USB audio
// devices (#1209) that needs no device. It reads the descriptors of a USB
// Audio Class 1 or 2 device, lists the format of each alt setting of its
// streaming interfaces, and finds the alt setting that plays a format at
// a rate, the rule internal/audio/output's choose is to try each format
// and rate by, in the order it tries them on computers. It builds the control requests that set and read
// the rate, and paces the frames of each isochronous packet: at the
// nominal rate, or at the rate an asynchronous DAC's feedback asks for.
// It finds the volume a DAC plays a stream at itself, in the feature units
// on the way to its outputs, and reads and sets it.
//
// It is plain Go, without cgo, built and tested on every system. Later
// pull requests add, on Android: the usbfs transport, ioctls on the file
// descriptor that Kotlin opens (isochronous URBs submitted, reaped and
// discarded, control transfers, set interface); the stream itself, which
// internal/audio/output plays to as an Exclusive device where Android
// lists no bit-perfect format for it; the volume bar and the volume keys
// on the DAC's own volume; UAC1 playback; and handing the DAC back to
// Android.
// Implicit feedback, DSD and USB Audio Class 3 come after.
//
// What it reads is defined by the USB-IF's specifications: USB 2.0
// (chapter 9, and 5.12.4.2 for feedback), and the Audio Device Class 1.0
// and 2.0 with their Formats documents. Linux's snd-usb-audio, under the
// GPL, was read for how hosts treat devices in practice, such as the
// shift of feedback values; none of its code is used.
package usbaudio
