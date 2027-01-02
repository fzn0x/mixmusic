//go:build !amd64 && !arm64

package ape

func dotAdapt(m, in, by []int16, s int32) int32 { return dotAdaptGo(m, in, by, s) }
