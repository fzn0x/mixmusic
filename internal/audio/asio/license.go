//go:build windows && !noasio

// This file is part of MixMusic's asio package, under the GNU General Public
// License, version 3 only (LICENSE).

package asio

import _ "embed"

var (
	//go:embed LICENSE
	packageLicense string
	//go:embed LICENSE.asiosdk
	sdkLicense string
)

// License is this package's license, the GPL version 3 only, then the
// ASIO SDK's, which it derives from: a program built with the package
// shows them, as it is under the GPL version 3 as a whole.
var License = packageLicense + "\n" + sdkLicense
