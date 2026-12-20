package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginalReceiptNeedsIndependentAccess(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "recovered")
	args := []string{"--snapshot", strings.Repeat("a", 32), "--sha256", strings.Repeat("b", 64), "--max-bytes", "10000", "--output", dest}
	for _, raw := range []string{"", "{}", "null", `{"SnapshotID":"fixture-receipt","SHA256":"fixture-checksum"}`} {
		err := recoverWithInput(t.Context(), args, strings.NewReader(raw))
		if err == nil || !strings.Contains(err.Error(), "receipt alone") || !strings.Contains(err.Error(), "credentials") || strings.Contains(err.Error(), "fixture-") {
			t.Fatal("missing or unsafe recovery instructions")
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("recovery published without independent access")
		}
	}
}
