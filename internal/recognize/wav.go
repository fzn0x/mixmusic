package recognize

import (
	"encoding/binary"
	"errors"
	"math"
	"time"
)

// SilentLevel is the RMS under which sound is taken for silence, and
// never sent.
const SilentLevel = 0.0015

const (
	// wavHeader is the size of a WAV file's header of PCM.
	wavHeader = 44
	// minClip and maxClip bound the sound a clip holds.
	minClip = time.Second
	maxClip = 20 * time.Second
)

// errClip is why a clip isn't sent: one this package made wrong.
var errClip = errors.New("recognize: the clip isn't 1 to 20 seconds of 16 kHz mono WAV")

// level returns the RMS of samples, 0 for none.
func level(samples []float32) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, v := range samples {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(samples)))
}

// Level returns the RMS of samples, from 0 to 1, as a level meter shows
// it.
func Level(samples []float32) float64 { return min(level(samples), 1) }

// wav returns samples, 16 kHz mono, as a WAV file of 16-bit PCM.
func wav(samples []float32) []byte {
	data := 2 * len(samples)
	b := make([]byte, wavHeader+data)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], Rate)
	binary.LittleEndian.PutUint32(b[28:], Rate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	for i, v := range samples {
		s := math.Round(float64(v) * 32767)
		s = max(-32768, min(32767, s))
		binary.LittleEndian.PutUint16(b[wavHeader+2*i:], uint16(int16(s)))
	}
	return b
}

// checkClip checks a clip before it goes: a WAV file of 16 kHz mono
// 16-bit PCM, as wav makes, of 1 to 20 seconds, whose sizes agree.
func checkClip(b []byte) error {
	if len(b) < wavHeader || string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
		return errClip
	}
	le := binary.LittleEndian
	data := int(le.Uint32(b[40:]))
	if le.Uint16(b[20:]) != 1 || le.Uint16(b[22:]) != 1 || le.Uint32(b[24:]) != Rate || le.Uint16(b[34:]) != 16 ||
		int(le.Uint32(b[4:])) != 36+data || len(b) != wavHeader+data {
		return errClip
	}
	if d := time.Duration(data/2) * time.Second / Rate; d < minClip || d > maxClip {
		return errClip
	}
	return nil
}
