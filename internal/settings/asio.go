package settings

import "strings"

// ASIO drivers on Windows (#928): an output device whose ID names one, as
// output.ASIODrivers lists them, plays through the driver, to the device
// alone, as Exclusive mode plays (PlaysExclusive), on the two outputs of
// the driver its FirstOutput names. ASIODrivers, in asio_windows.go and
// asio_off.go, tells which builds play through them.

// asioPrefix starts the ID of an ASIO driver, as package output gives it:
// "asio:" and the CLSID of the driver's class.
const asioPrefix = "asio:"

// MaxFirstOutput is the last FirstOutput kept: the first of the 511th
// pair of outputs, far past those of any interface, so that the pairs a
// choice lists stay few.
const MaxFirstOutput = 1020

// IsASIO reports whether d is an ASIO driver, by its ID, whether or not
// this build plays through one.
func (d OutputDevice) IsASIO() bool { return strings.HasPrefix(d.ID, asioPrefix) }

// PlaysASIO reports whether MixMusic's own player plays through the ASIO
// driver d: d is one, and this build plays through ASIO drivers.
func (d OutputDevice) PlaysASIO() bool { return ASIODrivers && d.IsASIO() }
