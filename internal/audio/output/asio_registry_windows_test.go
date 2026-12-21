//go:build windows && (amd64 || arm64) && !noasio

package output

import "testing"

// TestReadASIODrivers is a smoke test of the registry's reading: it lists
// the drivers of this computer's registry, which it loads none of, and
// checks only that each has an ID of its CLSID and a name. asio_test.go
// checks the rules of the list.
func TestReadASIODrivers(t *testing.T) {
	drivers, err := readASIODrivers()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range drivers {
		if _, ok := asioCLSID(d.ID); !ok || d.Name == "" {
			t.Errorf("driver %+v", d)
		}
	}
	t.Logf("%d drivers: %+v", len(drivers), drivers)
}
