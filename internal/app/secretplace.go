package app

import (
	"errors"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
)

// The places MixMusic keeps a sign-in, as the words of the texts that tell
// where it is (locales.SecretWhere selects on them).
const (
	// secretWindows is the Windows Credential Manager.
	secretWindows = "windows"
	// secretWindowsFile is a file sealed for the Windows user with DPAPI,
	// where the Credential Manager isn't available.
	secretWindowsFile = "windowsfile"
	// secretMacOS is the Keychain.
	secretMacOS = "macos"
	// secretLinux is the Secret Service: GNOME Keyring, KWallet and others.
	secretLinux = "linux"
	// secretFile is a file only the user can read, kept without encrypting
	// it: Linux without a Secret Service.
	secretFile = "file"
	// secretAndroid is Android's keystore, secretIOS the iOS Keychain.
	secretAndroid = "android"
	secretIOS     = "ios"
)

// secretWhereOn is the place a system keeps sign-ins in: goos is its
// operating system, stored whether its credential store answers.
func secretWhereOn(goos string, stored bool) string {
	switch goos {
	case "windows":
		if stored {
			return secretWindows
		}
		return secretWindowsFile
	case "darwin":
		return secretMacOS
	case "android":
		return secretAndroid
	case "ios":
		return secretIOS
	}
	if stored {
		return secretLinux
	}
	return secretFile
}

// passwordPromptOn tells whether reading a browser's cookies may ask the
// user's password: macOS's Keychain does, for the browser's key.
func passwordPromptOn(goos string) bool { return goos == "darwin" }

// MacPasswordPrompt is "macos" where reading a browser's cookies may ask
// for the user's password, else "other", for the text that tells of it.
func MacPasswordPrompt() string {
	if passwordPromptOn(runtime.GOOS) {
		return "macos"
	}
	return "other"
}

var (
	probeOnce   sync.Once
	probeStored bool
)

// storeAnswers tells whether the system's credential store answers, found
// out once a run: a probe read of a key nothing keeps, as asking each
// time the window draws would wake the keyring.
func storeAnswers() bool {
	probeOnce.Do(func() {
		_, err := mygo.Secrets.Get("store-probe")
		probeStored = err == nil || errors.Is(err, mygo.ErrSecretNotFound) || !unavailable(err)
	})
	return probeStored
}

// SecretWhere is where this system keeps the user's sign-ins and keys, for
// the texts that tell where they are: one of the places above.
func SecretWhere() string { return secretWhereOn(runtime.GOOS, storeAnswers()) }
