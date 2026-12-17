package main

// deviceWords says a text of this device: the one of a phone or a tablet,
// which names the device, on a phone or a tablet, and the one of a computer,
// which names the computer, on a computer (#1300).
func deviceWords(computer, device func() string) string {
	if onPhone {
		return device()
	}
	return computer()
}
