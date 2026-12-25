// Command fdroid prints the address of MixMusic's F-Droid repository (#1465)
// and draws docs/fdroid.png, the code a phone scans to add it.
//
// The repository is https://github.com/fzn0x/fdroid, which publishes each
// release's APK by itself. The address holds the fingerprint of the key that
// signs its index: F-Droid adds the repository only when they match, so a
// wrong letter in it keeps everybody out.
//
// Its test checks that the READMEs, the docs and the site's page have the
// address, and that the code holds it: after a change here, put what this
// prints there.
//
//	go run ./tools/fdroid
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"rsc.io/qr"
)

// repository is where the repository is: site/worker.mjs answers there with
// GitHub Pages' files. It can't move, and neither can the address it had
// first, https://fzn0x.github.io/fdroid/repo: F-Droid follows no redirects.
const repository = "https://mixmusic.functionx.dev/fdroid/repo"

// fingerprint is the SHA-256 of the key's certificate, fingerprint.txt of
// fzn0x/fdroid without its colons.
const fingerprint = "3D6FE8C1C678DEA97A8967DFFC47359D90D133B56DF4D212D060072A1D7083A8"

// address is what a listener adds to F-Droid.
const address = repository + "?fingerprint=" + fingerprint

// code draws the address as a PNG.
func code() ([]byte, error) {
	c, err := qr.Encode(address, qr.M)
	if err != nil {
		return nil, err
	}
	c.Scale = 8
	return c.PNG(), nil
}

func main() {
	out := flag.String("o", "docs/fdroid.png", "where the code goes")
	flag.Parse()
	png, err := code()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, png, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(address)
}
