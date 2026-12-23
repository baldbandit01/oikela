//go:build linux

package managedhome

import "testing"

func TestParseDebianInstalledState(t *testing.T) {
	for _, test := range []struct {
		state, version     string
		installed, invalid bool
	}{
		{"install ok installed\t6.0.4-2+deb13u12", "6.0.4-2+deb13u12", true, false},
		{"unknown ok not-installed\t", "", false, false},
		{"deinstall ok config-files\t1.0", "", false, false},
		{"install ok half-configured\t1.0", "", false, true},
		{"install ok installed\t", "", false, true},
	} {
		version, installed, err := parseDebianInstalledState([]byte(test.state))
		if version != test.version || installed != test.installed || (err != nil) != test.invalid {
			t.Fatalf("state %q: version=%q installed=%v err=%v", test.state, version, installed, err)
		}
	}
}
