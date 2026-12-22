import Foundation

// MixMusic's own driver of USB DACs is Android's alone (#1209): an iPhone
// or iPad plays to a USB DAC through the audio session's route, as to
// headphones, so USB has no implementation here, and NewUSB returns
// errors.ErrUnsupported.

func makeUSB() throws -> any USB { throw NativeError.unsupported }
