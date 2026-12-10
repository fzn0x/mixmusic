//go:build darwin && !ios && (amd64 || arm64)

package app

import (
	"bytes"
	"sync"

	"github.com/ebitengine/purego"
)

// sharingName returns the computer's name that Sharing, in System
// Settings, gives it, such as "Ada's MacBook Air": the name its Spotify
// app takes as a Spotify Connect device, which the host name, such as
// "Adas-MacBook-Air.local", only spells after it. "" when macOS doesn't
// tell it.
var sharingName = sync.OnceValue(func() string {
	sc, err := purego.Dlopen("/System/Library/Frameworks/SystemConfiguration.framework/SystemConfiguration", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return ""
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return ""
	}
	var (
		copyComputerName func(store, encoding uintptr) uintptr
		getCString       func(s uintptr, buf *byte, size int, encoding uint32) bool
		release          func(cf uintptr)
	)
	purego.RegisterLibFunc(&copyComputerName, sc, "SCDynamicStoreCopyComputerName")
	purego.RegisterLibFunc(&getCString, cf, "CFStringGetCString")
	purego.RegisterLibFunc(&release, cf, "CFRelease")
	name := copyComputerName(0, 0)
	if name == 0 {
		return ""
	}
	defer release(name)
	const utf8 = 0x08000100 // kCFStringEncodingUTF8
	buf := make([]byte, 1024)
	if !getCString(name, &buf[0], len(buf), utf8) {
		return ""
	}
	if n := bytes.IndexByte(buf, 0); n >= 0 {
		buf = buf[:n]
	}
	return string(buf)
})
