package main

import (
	"os/signal"
	"syscall"
)

// Android's vold, unmounting an SD card or a USB drive as the user ejects
// it, first sends SIGINT to each process that still has a file open there
// (PublicVolume::doUnmount, KillProcessesUsingPath), and only 5 seconds
// later SIGTERM, then SIGKILL. It tells the system of the eject at the
// same time, and apps hear of it (ACTION_MEDIA_EJECT) after: a download
// that plays from the card may still be open when SIGINT comes. MyGo
// quits on SIGINT, but for a signal ignored already (quitOnSignals), and
// nothing else sends one to an app on Android: ignored, MixMusic closes
// its files on the card as it hears of the eject, within those seconds
// (#1440).
func init() { signal.Ignore(syscall.SIGINT) }
