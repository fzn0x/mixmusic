//go:build windows && (amd64 || arm64) && !noasio

package output

// The ASIO drivers installed, as the registry lists them (#928): each
// under HKEY_LOCAL_MACHINE\SOFTWARE\ASIO, a key of its name holding its
// Description and the CLSID of its COM class, whose InprocServer32 names
// its file. A driver for 32-bit apps registers in the registry's 32-bit
// view, which a 64-bit app reads apart.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	// keyWow6464Key and keyWow6432Key open a key in the registry's 64-bit
	// view, and in its 32-bit one.
	keyWow6464Key = 0x0100
	keyWow6432Key = 0x0200
	// asioKey holds the drivers, in HKEY_LOCAL_MACHINE.
	asioKey = `SOFTWARE\ASIO`
)

// listASIO lists the drivers the registry tells of: tests list others.
var listASIO = readASIODrivers

// readASIODrivers returns the ASIO drivers the registry lists.
func readASIODrivers() ([]ASIODriver, error) {
	return asioDriverList(readASIOEntries(), asioServer, fileExists), nil
}

// registryView is the flag that opens a key in the 32-bit view of the
// registry for wow32, else in the 64-bit one.
func registryView(wow32 bool) uint32 {
	if wow32 {
		return keyWow6432Key
	}
	return keyWow6464Key
}

// readASIOEntries returns the drivers under SOFTWARE\ASIO, in both views.
func readASIOEntries() []asioEntry {
	var out []asioEntry
	for _, wow32 := range []bool{false, true} {
		root, ok := openRegistryKey(syscall.HKEY_LOCAL_MACHINE, asioKey, registryView(wow32))
		if !ok {
			continue
		}
		for _, name := range registryKeys(root) {
			k, ok := openRegistryKey(root, name, registryView(wow32))
			if !ok {
				continue
			}
			out = append(out, asioEntry{key: name, description: registryText(k, "Description"),
				clsid: registryText(k, "CLSID"), wow32: wow32})
			syscall.RegCloseKey(k)
		}
		syscall.RegCloseKey(root)
	}
	return out
}

// asioServer returns the file of the COM class of clsid, in the 32-bit
// view of the registry for wow32, else in the 64-bit one: "" for none.
func asioServer(clsid string, wow32 bool) string {
	k, ok := openRegistryKey(syscall.HKEY_CLASSES_ROOT, `CLSID\`+clsid+`\InprocServer32`, registryView(wow32))
	if !ok {
		return ""
	}
	defer syscall.RegCloseKey(k)
	return registryText(k, "")
}

// fileExists reports whether the file a class names is there: one without
// a folder, which Windows looks for along its path, is taken to be.
func fileExists(file string) bool {
	file = expandPercent(strings.Trim(strings.TrimSpace(file), `"`))
	if !filepath.IsAbs(file) {
		return true
	}
	_, err := os.Stat(file)
	return err == nil
}

// expandPercent replaces the %NAME% of s with the environment's values,
// as Windows expands a REG_EXPAND_SZ, leaving those it hasn't.
func expandPercent(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			break
		}
		name := s[i+1 : i+1+j]
		v, ok := os.LookupEnv(name)
		if !ok || name == "" {
			v = s[i : i+2+j]
		}
		b.WriteString(s[:i])
		b.WriteString(v)
		s = s[i+2+j:]
	}
	b.WriteString(s)
	return b.String()
}

// openRegistryKey opens the key path of root to read, in the view of the
// flag view.
func openRegistryKey(root syscall.Handle, path string, view uint32) (syscall.Handle, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ|view, &h) != nil {
		return 0, false
	}
	return h, true
}

// registryKeys lists the keys of k.
func registryKeys(k syscall.Handle) []string {
	// Windows wants the keys listed from one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var names []string
	for i := uint32(0); i < 1024; i++ {
		buf := make([]uint16, 256) // the longest name a key has, and its end
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(k, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			break
		}
		names = append(names, syscall.UTF16ToString(buf[:n]))
	}
	return names
}

// registryText reads a text value of k, "" for the key's default: "" for
// none.
func registryText(k syscall.Handle, name string) string {
	n16, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var typ, size uint32
	if syscall.RegQueryValueEx(k, n16, nil, &typ, nil, &size) != nil || size == 0 || size > 1<<16 {
		return ""
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(k, n16, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
