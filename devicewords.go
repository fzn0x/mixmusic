package main

// deviceWords says a text of this device: the one that names the device
// where MixMusic runs on a phone, a tablet or a TV, and the one that names
// the computer on a computer (#1300).
func deviceWords(computer, device func() string) string {
	if onPhone {
		return device()
	}
	return computer()
}
