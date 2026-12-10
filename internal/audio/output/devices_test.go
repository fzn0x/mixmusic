package output

import (
	"slices"
	"testing"
	"time"
)

// TestEndpointDevices lists WASAPI's endpoints by their friendly names,
// sorted as people read them, the default one marked: an endpoint without
// a name shows its ID, and one without an ID isn't listed.
func TestEndpointDevices(t *testing.T) {
	got := endpointDevices([]Device{
		{ID: "{0.0.0.00000000}.{b}", Name: "Speakers (Realtek(R) Audio)"},
		{ID: "{0.0.0.00000000}.{a}", Name: "headphones (USB DAC)"},
		{ID: "{0.0.0.00000000}.{c}"},
		{Name: "No ID"},
	}, "{0.0.0.00000000}.{b}")
	want := []Device{
		{ID: "{0.0.0.00000000}.{a}", Name: "headphones (USB DAC)"},
		{ID: "{0.0.0.00000000}.{b}", Name: "Speakers (Realtek(R) Audio)", Default: true},
		{ID: "{0.0.0.00000000}.{c}", Name: "{0.0.0.00000000}.{c}"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("devices %+v, want %+v", got, want)
	}
}

// TestCoreAudioDevices lists Core Audio's devices that have output
// channels, by name, the default output marked: a microphone, a device
// hidden from the system's settings, as a private aggregate device is, and
// one without a UID aren't listed.
func TestCoreAudioDevices(t *testing.T) {
	got := coreAudioDevices([]coreAudioDevice{
		{id: 41, uid: "BuiltInMicrophoneDevice", name: "MacBook Pro Microphone", outputs: 0},
		{id: 48, uid: "BuiltInSpeakerDevice", name: "MacBook Pro Speakers", outputs: 2},
		{id: 90, uid: "BlackHole2ch_UID", name: "BlackHole 2ch", outputs: 2},
		{id: 95, uid: "F2-8C-1E-AA-00-01:output", name: "AirPods Pro", outputs: 2},
		{id: 120, uid: "AggregateTap-1", name: "MixMusic's visualizer", outputs: 2, hidden: true},
		{id: 130, name: "No UID", outputs: 2},
		{id: 140, uid: "Unnamed_UID", outputs: 6},
	}, 48)
	want := []Device{
		{ID: "F2-8C-1E-AA-00-01:output", Name: "AirPods Pro"},
		{ID: "BlackHole2ch_UID", Name: "BlackHole 2ch"},
		{ID: "BuiltInSpeakerDevice", Name: "MacBook Pro Speakers", Default: true},
		{ID: "Unnamed_UID", Name: "Unnamed_UID"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("devices %+v, want %+v", got, want)
	}
}

// TestPulseDevices lists PulseAudio's sinks by their descriptions, the
// default sink marked.
func TestPulseDevices(t *testing.T) {
	got := pulseDevices([]pulseSink{
		{name: "alsa_output.pci-0000_00_1f.3.analog-stereo", description: "Built-in Audio Analog Stereo"},
		{name: "bluez_output.AA_BB_CC_DD_EE_FF.1", description: "WH-1000XM4"},
		{name: "auto_null"},
		{description: "No name"},
	}, "bluez_output.AA_BB_CC_DD_EE_FF.1")
	want := []Device{
		{ID: "auto_null", Name: "auto_null"},
		{ID: "alsa_output.pci-0000_00_1f.3.analog-stereo", Name: "Built-in Audio Analog Stereo"},
		{ID: "bluez_output.AA_BB_CC_DD_EE_FF.1", Name: "WH-1000XM4", Default: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("devices %+v, want %+v", got, want)
	}
}

// TestALSADevices lists the hints of `aplay -L` on a computer of an Intel
// card with HDMI, a USB DAC and a device of the user's own: each card's
// default device once, its HDMI and S/PDIF outputs and the user's device,
// and none of the raw devices, the per-channel ones, the plugins or the
// microphones.
func TestALSADevices(t *testing.T) {
	hints := []alsaHint{
		{"null", "Discard all samples (playback) or generate zero samples (capture)", ""},
		{"default", "Default ALSA Output (currently PipeWire Media Server)", ""},
		{"mydac", "My DAC, with its own settings", "Output"},
		{"default:CARD=PCH", "HDA Intel PCH, ALC892 Analog\nDefault Audio Device", ""},
		{"sysdefault:CARD=PCH", "HDA Intel PCH, ALC892 Analog\nDefault Audio Device", ""},
		{"front:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nFront output / input", ""},
		{"surround51:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\n5.1 Surround output to Front, Center, Rear and Subwoofer speakers", "Output"},
		{"iec958:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Digital\nIEC958 (S/PDIF) Digital Audio Output", "Output"},
		{"hdmi:CARD=PCH,DEV=0", "HDA Intel PCH, HDMI 0\nHDMI Audio Output", "Output"},
		{"dmix:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nDirect sample mixing device", "Output"},
		{"dsnoop:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nDirect sample snooping device", "Input"},
		{"hw:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nDirect hardware device without any conversions", ""},
		{"plughw:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nHardware device with all software conversions", ""},
		{"sysdefault:CARD=DAC", "USB Audio DAC, USB Audio\nDefault Audio Device", ""},
		{"usbstream:CARD=DAC", "USB Audio DAC\nUSB Stream Output", ""},
		{"sysdefault:CARD=Mic", "Webcam Microphone, USB Audio\nDefault Audio Device", "Input"},
	}
	got := alsaDevices(hints)
	want := []Device{
		{ID: "alsa:default:CARD=PCH", Name: "HDA Intel PCH, ALC892 Analog · Default Audio Device"},
		{ID: "alsa:iec958:CARD=PCH,DEV=0", Name: "HDA Intel PCH, ALC892 Digital · IEC958 (S/PDIF) Digital Audio Output"},
		{ID: "alsa:hdmi:CARD=PCH,DEV=0", Name: "HDA Intel PCH, HDMI 0 · HDMI Audio Output"},
		{ID: "alsa:mydac", Name: "My DAC, with its own settings"},
		{ID: "alsa:sysdefault:CARD=DAC", Name: "USB Audio DAC, USB Audio · Default Audio Device"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("devices:\n%+v\nwant\n%+v", got, want)
	}
	if got := alsaName(alsaHint{name: "plain"}); got != "plain" {
		t.Errorf("a device without a description is named %q", got)
	}
}

// TestRawDevices checks the raw devices listed while exclusive mode is on
// (#659): each card's hw: devices that play, by their names, and the card
// and the device of their names as ALSA writes them.
func TestRawDevices(t *testing.T) {
	hints := []alsaHint{
		{"default", "Default ALSA Output (currently PipeWire Media Server)", ""},
		{"hw:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nDirect hardware device without any conversions", ""},
		{"plughw:CARD=PCH,DEV=0", "HDA Intel PCH, ALC892 Analog\nHardware device with all software conversions", ""},
		{"hw:CARD=PCH,DEV=3", "HDA Intel PCH, HDMI 0\nDirect hardware device without any conversions", ""},
		{"hw:CARD=Mic,DEV=0", "Webcam Microphone, USB Audio\nDirect hardware device without any conversions", "Input"},
		{"hw:CARD=DAC,DEV=0", "USB Audio DAC, USB Audio\nDirect hardware device without any conversions", ""},
	}
	want := []Device{
		{ID: "alsa:hw:CARD=PCH,DEV=0", Name: "HDA Intel PCH, ALC892 Analog · Direct hardware device without any conversions"},
		{ID: "alsa:hw:CARD=PCH,DEV=3", Name: "HDA Intel PCH, HDMI 0 · Direct hardware device without any conversions"},
		{ID: "alsa:hw:CARD=DAC,DEV=0", Name: "USB Audio DAC, USB Audio · Direct hardware device without any conversions"},
	}
	if got := rawDevices(hints); !slices.Equal(got, want) {
		t.Errorf("raw devices:\n%+v\nwant\n%+v", got, want)
	}
	for _, c := range []struct {
		name   string
		card   string
		device int
		ok     bool
	}{
		{"hw:CARD=DAC,DEV=1", "DAC", 1, true},
		{"hw:CARD=DAC", "DAC", 0, true},
		{"hw:DAC,2", "DAC", 2, true},
		{"hw:1", "1", 0, true},
		{"plughw:CARD=DAC,DEV=0", "", 0, false},
		{"hw:", "", 0, false},
		{"hw:CARD=DAC,DEV=x", "", 0, false},
		{"hw:CARD=DAC,DEV=0,SUBDEV=1", "", 0, false},
	} {
		card, device, ok := rawCard(c.name)
		if card != c.card || device != c.device || ok != c.ok {
			t.Errorf("%q: %q, %d, %v; want %q, %d, %v", c.name, card, device, ok, c.card, c.device, c.ok)
		}
	}
}

// TestCardSink checks the sound server's sink a raw device's card plays
// through while the card can't be had: the sink of its device, else of
// another device of the card, none of another card.
func TestCardSink(t *testing.T) {
	sinks := []pulseSink{
		{name: "bluez", card: -1, device: -1},
		{name: "pch.hdmi", card: 0, device: 3},
		{name: "pch.analog", card: 0, device: 0},
		{name: "dac", card: 1, device: 0},
	}
	for _, c := range []struct {
		card, device int
		want         string
	}{
		{0, 0, "pch.analog"},
		{0, 3, "pch.hdmi"},
		{0, 7, "pch.hdmi"},
		{1, 0, "dac"},
		{2, 0, ""},
		{-1, -1, ""},
	} {
		if got := cardSink(sinks, c.card, c.device); got != c.want {
			t.Errorf("card %d, device %d: %q, want %q", c.card, c.device, got, c.want)
		}
	}
}

// TestProcAsound checks what a card's PCM device tells in /proc/asound:
// the rate it plays at, and the process that has it open; and the sound
// server a process or a PulseAudio server is.
func TestProcAsound(t *testing.T) {
	params := "access: MMAP_INTERLEAVED\nformat: S24_3LE\nsubformat: STD\nchannels: 2\nrate: 96000 (96000/1)\nperiod_size: 1024\nbuffer_size: 4096\n"
	if got := hwParamsRate(params); got != 96000 {
		t.Errorf("rate %d, want 96000", got)
	}
	if got := hwParamsRate("closed\n"); got != 0 {
		t.Errorf("a closed device plays at %d Hz", got)
	}
	status := "state: RUNNING\nowner_pid   : 1834\ntrigger_time: 6031.581\n"
	if got := statusOwner(status); got != 1834 {
		t.Errorf("owner %d, want 1834", got)
	}
	if got := statusOwner("closed\n"); got != 0 {
		t.Errorf("a closed device has owner %d", got)
	}
	for comm, want := range map[string]string{"pipewire\n": "PipeWire", "pipewire-pulse": "PipeWire", "wireplumber": "PipeWire",
		"pulseaudio": "PulseAudio", "jackd": "", "mpv": ""} {
		if got := serverOf(comm); got != want {
			t.Errorf("%q is %q, want %q", comm, got, want)
		}
	}
	if got := serverNamed("PulseAudio (on PipeWire 1.2.7)"); got != "PipeWire" {
		t.Errorf("PipeWire's server is %q", got)
	}
	if got := serverNamed("pulseaudio"); got != "PulseAudio" {
		t.Errorf("PulseAudio's server is %q", got)
	}
}

// TestMover tells Moved where a stream that asks for a device plays, as it
// starts and as that changes, once for each change, and never for a
// stream of the default device.
func TestMover(t *testing.T) {
	var told []bool
	m := newMover(Options{Device: "headphones", Moved: func(fallback bool) { told = append(told, fallback) }})
	for _, fallback := range []bool{false, false, true, true, false} {
		m.tell(fallback)
	}
	if want := []bool{false, true, false}; !slices.Equal(told, want) {
		t.Errorf("told %v, want %v", told, want)
	}
	told = nil
	m = newMover(Options{Moved: func(fallback bool) { told = append(told, fallback) }})
	m.tell(false)
	m.tell(true)
	if told != nil {
		t.Errorf("a stream of the default device told %v", told)
	}
	newMover(Options{Device: "headphones"}).tell(true) // without Moved
}

// TestAvoid keeps a stream off the device it asks for for a while after
// the device failed to open.
func TestAvoid(t *testing.T) {
	var a avoid
	now := time.Now()
	if !a.may(now) {
		t.Fatal("a device that never failed is avoided")
	}
	a.failed(now)
	if a.may(now.Add(avoidFor - time.Millisecond)) {
		t.Error("a device that failed is tried again at once")
	}
	if !a.may(now.Add(avoidFor)) {
		t.Errorf("a device that failed isn't tried again after %v", avoidFor)
	}
}
