package resident

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"oikela/internal/backup"
)

func TestBackupServiceRestoreAndRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	binary, binding, restart, stop := disposableRepository(t, ctx, dir)
	const id = "0123456789abcdef01234567"
	const proof = "synthetic verification contents"
	verify := func(contents string) (string, error) {
		t.Helper()
		client, err := backup.NewClient(binary, filepath.Join(dir, "test-client"), binding)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		return client.VerifyDestination(ctx, id, contents)
	}
	stop()
	if result, err := verify(proof); err == nil || result != "" {
		t.Fatal("unreachable destination passed")
	}
	restart()
	first, err := verify(proof)
	if err != nil || first == "" {
		t.Fatalf("restore failed: %v", err)
	}
	if result, err := verify("unrelated contents"); err == nil || result != "" {
		t.Fatal("different proof accepted")
	}
	if again, err := verify(proof); err != nil || again != first {
		t.Fatalf("retry did not recover the original snapshot: %v", err)
	}
}
