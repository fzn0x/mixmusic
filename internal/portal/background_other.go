//go:build !(linux && (amd64 || arm64)) || android

package portal

import "context"

func requestBackground(context.Context, Background) (Answer, error) {
	return Answer{}, ErrUnsupported
}

func nameHasOwner(string) (bool, error) { return false, ErrUnsupported }

func nameApp(string) error { return ErrUnsupported }
