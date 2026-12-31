//go:build linux

package soloist

import "fmt"

// programOf returns the path of the program the process pid runs, as the
// system's link to it, which leads there even once the file is gone.
func programOf(pid int) (string, error) { return fmt.Sprintf("/proc/%d/exe", pid), nil }
