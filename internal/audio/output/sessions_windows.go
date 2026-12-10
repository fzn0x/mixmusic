//go:build windows && (amd64 || arm64)

package output

// The audio sessions of a device (audiopolicy.h): each app that plays on
// a device has a session, whose state, mute and peak meter tell whether it
// makes sound. The session manager also tells when a call opens a
// communications stream, as the system turns the others' volume down.

import (
	"syscall"
	"unsafe"
)

var (
	iidIAudioSessionManager2    = guid{0x77AA99A0, 0x1BD6, 0x484F, [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F}}
	iidIAudioSessionControl2    = guid{0xBFB7FF88, 0x7239, 0x4FC9, [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D}}
	iidIAudioMeterInformation   = guid{0xC02216F6, 0x8C67, 0x4B5B, [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}
	iidISimpleAudioVolume       = guid{0x87CE5498, 0x68D6, 0x44E5, [8]byte{0x92, 0x15, 0x6D, 0xA4, 0x7E, 0xF8, 0x83, 0xD8}}
	iidIAudioVolumeDuckNotifier = guid{0xC3B284D4, 0x6D39, 0x4359, [8]byte{0xB3, 0xCF, 0xB5, 0x6D, 0xDB, 0x3B, 0xB3, 0x9C}}
)

const (
	// eCommunications is the role of the device calls play on.
	eCommunications = 2
	// audioSessionStateActive is AudioSessionStateActive: the session has
	// a stream that runs.
	audioSessionStateActive = 1
)

type iAudioSessionManager2 struct{ vtbl *iAudioSessionManager2Vtbl }

type iAudioSessionManager2Vtbl struct {
	iUnknownVtbl
	getAudioSessionControl, getSimpleAudioVolume, getSessionEnumerator,
	registerSessionNotification, unregisterSessionNotification,
	registerDuckNotification, unregisterDuckNotification uintptr
}

type iAudioSessionEnumerator struct{ vtbl *iAudioSessionEnumeratorVtbl }

type iAudioSessionEnumeratorVtbl struct {
	iUnknownVtbl
	getCount, getSession uintptr
}

type iAudioSessionControl struct{ vtbl *iAudioSessionControlVtbl }

// iAudioSessionControlVtbl is the vtable of IAudioSessionControl2, which
// begins with that of IAudioSessionControl.
type iAudioSessionControlVtbl struct {
	iUnknownVtbl
	getState, getDisplayName, setDisplayName, getIconPath, setIconPath,
	getGroupingParam, setGroupingParam, registerAudioSessionNotification,
	unregisterAudioSessionNotification,
	getSessionIdentifier, getSessionInstanceIdentifier, getProcessID,
	isSystemSoundsSession, setDuckingPreference uintptr
}

type iAudioMeterInformation struct{ vtbl *iAudioMeterInformationVtbl }

type iAudioMeterInformationVtbl struct {
	iUnknownVtbl
	getPeakValue, getMeteringChannelCount, getChannelsPeakValues, queryHardwareSupport uintptr
}

type iSimpleAudioVolume struct{ vtbl *iSimpleAudioVolumeVtbl }

type iSimpleAudioVolumeVtbl struct {
	iUnknownVtbl
	setMasterVolume, getMasterVolume, setMute, getMute uintptr
}

func (m *iAudioSessionManager2) release()   { release(unsafe.Pointer(m), &m.vtbl.iUnknownVtbl) }
func (s *iAudioSessionEnumerator) release() { release(unsafe.Pointer(s), &s.vtbl.iUnknownVtbl) }
func (c *iAudioSessionControl) release()    { release(unsafe.Pointer(c), &c.vtbl.iUnknownVtbl) }
func (m *iAudioMeterInformation) release()  { release(unsafe.Pointer(m), &m.vtbl.iUnknownVtbl) }
func (v *iSimpleAudioVolume) release()      { release(unsafe.Pointer(v), &v.vtbl.iUnknownVtbl) }

// queryInterface asks the COM object p, whose vtable is vtbl, for the
// interface iid.
func queryInterface(p unsafe.Pointer, vtbl *iUnknownVtbl, iid *guid) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	r, _, _ := syscall.SyscallN(vtbl.queryInterface, uintptr(p), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := check(r); err != nil {
		return nil, err
	}
	return out, nil
}

// renderRole returns the default render endpoint of the role.
func (e *iMMDeviceEnumerator) renderRole(role uintptr) (*iMMDevice, error) {
	var d *iMMDevice
	r, _, _ := syscall.SyscallN(e.vtbl.getDefaultAudioEndpoint, uintptr(unsafe.Pointer(e)),
		eRender, role, uintptr(unsafe.Pointer(&d)))
	if err := check(r); err != nil {
		return nil, err
	}
	return d, nil
}

// sessionManager returns the manager of the audio sessions of the device.
func (d *iMMDevice) sessionManager() (*iAudioSessionManager2, error) {
	var m *iAudioSessionManager2
	r, _, _ := syscall.SyscallN(d.vtbl.activate, uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), clsctxAll, 0, uintptr(unsafe.Pointer(&m)))
	if err := check(r); err != nil {
		return nil, err
	}
	return m, nil
}

// sessions returns the sessions the device has now.
func (m *iAudioSessionManager2) sessions() (*iAudioSessionEnumerator, error) {
	var s *iAudioSessionEnumerator
	r, _, _ := syscall.SyscallN(m.vtbl.getSessionEnumerator, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&s)))
	if err := check(r); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *iAudioSessionEnumerator) count() (int, error) {
	var n int32
	r, _, _ := syscall.SyscallN(s.vtbl.getCount, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&n)))
	return int(n), check(r)
}

func (s *iAudioSessionEnumerator) item(i int) (*iAudioSessionControl, error) {
	var c *iAudioSessionControl
	r, _, _ := syscall.SyscallN(s.vtbl.getSession, uintptr(unsafe.Pointer(s)), uintptr(i), uintptr(unsafe.Pointer(&c)))
	if err := check(r); err != nil {
		return nil, err
	}
	return c, nil
}

// asControl2 returns the session's IAudioSessionControl2, which GetSession
// returns as the IAudioSessionControl it extends: the same object, its
// own vtable. It adds a reference, which the caller releases.
func (c *iAudioSessionControl) asControl2() (*iAudioSessionControl, error) {
	p, err := queryInterface(unsafe.Pointer(c), &c.vtbl.iUnknownVtbl, &iidIAudioSessionControl2)
	if err != nil {
		return nil, err
	}
	return (*iAudioSessionControl)(p), nil
}

// state returns the session's AudioSessionState.
func (c *iAudioSessionControl) state() (uint32, error) {
	var st uint32
	r, _, _ := syscall.SyscallN(c.vtbl.getState, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&st)))
	return st, check(r)
}

// processID returns the process the session belongs to.
func (c *iAudioSessionControl) processID() (uint32, error) {
	var pid uint32
	r, _, _ := syscall.SyscallN(c.vtbl.getProcessID, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&pid)))
	return pid, check(r)
}

// systemSounds reports whether the session is the one of the system's
// sounds: IsSystemSoundsSession answers S_OK for it, S_FALSE for others.
func (c *iAudioSessionControl) systemSounds() bool {
	r, _, _ := syscall.SyscallN(c.vtbl.isSystemSoundsSession, uintptr(unsafe.Pointer(c)))
	return r == sOK
}

// meter returns the session's peak meter, which the session's object
// answers to, as IAudioMeterInformation.
func (c *iAudioSessionControl) meter() (*iAudioMeterInformation, error) {
	p, err := queryInterface(unsafe.Pointer(c), &c.vtbl.iUnknownVtbl, &iidIAudioMeterInformation)
	if err != nil {
		return nil, err
	}
	return (*iAudioMeterInformation)(p), nil
}

// volume returns the session's own volume and mute.
func (c *iAudioSessionControl) volume() (*iSimpleAudioVolume, error) {
	p, err := queryInterface(unsafe.Pointer(c), &c.vtbl.iUnknownVtbl, &iidISimpleAudioVolume)
	if err != nil {
		return nil, err
	}
	return (*iSimpleAudioVolume)(p), nil
}

// peak returns the highest sample of the last period of the device, from 0
// to 1.
func (m *iAudioMeterInformation) peak() (float32, error) {
	var v float32
	r, _, _ := syscall.SyscallN(m.vtbl.getPeakValue, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&v)))
	return v, check(r)
}

// masterVolume returns the session's own volume, from 0 to 1.
func (v *iSimpleAudioVolume) masterVolume() (float32, error) {
	var l float32
	r, _, _ := syscall.SyscallN(v.vtbl.getMasterVolume, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&l)))
	return l, check(r)
}

func (v *iSimpleAudioVolume) muted() (bool, error) {
	var m int32
	r, _, _ := syscall.SyscallN(v.vtbl.getMute, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&m)))
	return m != 0, check(r)
}

func (m *iAudioSessionManager2) registerDuck(n *duckNotifier) error {
	r, _, _ := syscall.SyscallN(m.vtbl.registerDuckNotification, uintptr(unsafe.Pointer(m)), 0, uintptr(unsafe.Pointer(n)))
	return check(r)
}

func (m *iAudioSessionManager2) unregisterDuck(n *duckNotifier) {
	syscall.SyscallN(m.vtbl.unregisterDuckNotification, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(n)))
}
