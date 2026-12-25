//go:build windows

package soloist

import (
	"context"
	"crypto/x509"
	"fmt"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// signer is the organization that signs Soloist for Windows.
const signer = "Spotify AB"

// verify checks that the program at path is signed by Spotify, with a
// certificate Windows trusts, and unchanged since: ErrNotSpotifys if not. It
// is a variable for tests.
var verify = func(ctx context.Context, path string) error {
	cert, err := signedBy(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSpotifys, err)
	}
	if !slices.Contains(cert.Subject.Organization, signer) {
		return fmt.Errorf("%w, but by %s", ErrNotSpotifys, cert.Subject)
	}
	return nil
}

var (
	wintrust        = windows.NewLazySystemDLL("wintrust.dll")
	provDataOfState = wintrust.NewProc("WTHelperProvDataFromStateData")
	signerOfChain   = wintrust.NewProc("WTHelperGetProvSignerFromChain")
	certOfSigner    = wintrust.NewProc("WTHelperGetProvCertFromChain")
)

// provCert is the start of a CRYPT_PROVIDER_CERT.
type provCert struct {
	size uint32
	cert *windows.CertContext
}

// signedBy returns the certificate that signed the file at path, once Windows
// trusts the signature: that of its first signer, which Windows checked, as a
// file may carry any other certificate beside it. Whether it was revoked
// isn't asked, which takes a server that a proxy may keep out of reach.
func signedBy(path string) (*x509.Certificate, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	data := &windows.WinTrustData{
		Size:             uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:         windows.WTD_UI_NONE,
		RevocationChecks: windows.WTD_REVOKE_NONE,
		UnionChoice:      windows.WTD_CHOICE_FILE,
		StateAction:      windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&windows.WinTrustFileInfo{
			Size:     uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})),
			FilePath: name,
		}),
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	}()
	if err != nil {
		return nil, err
	}
	// Each belongs to the state, until it is closed.
	prov, _, _ := provDataOfState.Call(uintptr(data.StateData))
	if prov == 0 {
		return nil, fmt.Errorf("the signature has no state")
	}
	sgnr, _, _ := signerOfChain.Call(prov, 0, 0, 0)
	if sgnr == 0 {
		return nil, fmt.Errorf("the signature has no signer")
	}
	leaf, _, _ := certOfSigner.Call(sgnr, 0)
	if leaf == 0 {
		return nil, fmt.Errorf("the signer has no certificate")
	}
	c := (*(**provCert)(unsafe.Pointer(&leaf))).cert
	return x509.ParseCertificate(slices.Clone(unsafe.Slice(c.EncodedCert, c.Length)))
}
