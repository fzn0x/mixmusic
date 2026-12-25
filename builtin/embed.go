// Package builtin holds the add-ons MixMusic ships with, laid out as the
// add-ons folder of the user: themes/<id>/theme.json and its files.
package builtin

import "embed"

var (
	// FS holds the built-in add-ons.
	//
	//go:embed themes
	FS embed.FS
	// ClarityLicense is the license of the theme Clarity, whose player bar
	// the Glass layout's is after: copies must reproduce it.
	//
	//go:embed LICENSE.clarity
	ClarityLicense string
)
