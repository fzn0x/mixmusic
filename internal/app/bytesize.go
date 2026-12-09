package app

import (
	"strconv"

	"github.com/fzn0x/mixmusic/locales"
)

// ByteSize writes a size as "512 MB": a figure of one decimal below ten,
// of none above.
func ByteSize(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v < 10 && i > 0 {
		return locales.FormatBytes(strconv.FormatFloat(v, 'f', 1, 64), units[i])
	}
	return locales.FormatBytes(strconv.FormatFloat(v, 'f', 0, 64), units[i])
}
