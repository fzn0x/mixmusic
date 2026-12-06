//go:build windows && (amd64 || arm64)

package output

import (
	"errors"
	"testing"
	"unsafe"
)

// TestMicError: WASAPI's errors of a microphone missing, held by another
// app, or kept from desktop apps are the microphone's.
func TestMicError(t *testing.T) {
	for _, c := range []struct {
		in   error
		want error
	}{
		{hresult(eNotFound), ErrNoMicrophone},
		{hresult(audclntEDeviceInUse), ErrMicrophoneBusy},
		{hresult(eAccessDenied), ErrMicrophoneRefused},
	} {
		if got := micError(c.in); !errors.Is(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.in, got, c.want)
		}
	}
	for _, err := range []error{hresult(audclntEInvalidated), errors.New("other")} {
		got := micError(err)
		if errors.Is(got, ErrNoMicrophone) || errors.Is(got, ErrMicrophoneBusy) || errors.Is(got, ErrMicrophoneRefused) {
			t.Errorf("%v: got %v", err, got)
		}
	}
}

// TestPropBool reads a VT_BOOL, and nothing of another type.
func TestPropBool(t *testing.T) {
	v := propVariant{vt: vtBool}
	*(*int16)(unsafe.Pointer(&v.str)) = -1
	if !propBool(&v) {
		t.Error("VARIANT_TRUE read false")
	}
	*(*int16)(unsafe.Pointer(&v.str)) = 0
	if propBool(&v) {
		t.Error("VARIANT_FALSE read true")
	}
	if propBool(&propVariant{vt: vtLPWSTR}) {
		t.Error("a string read true")
	}
}
