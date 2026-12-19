//go:build windows && amd64 && !noasio

package output

import "testing"

// TestReadASIODrivers reads the registry's drivers, of this computer: it
// loads none.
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
