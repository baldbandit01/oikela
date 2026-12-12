package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControllerEnrollmentBundleIncludesWebAssets(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(executable, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	bundle, err := controllerBundle(executable, "")
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(bundle))
	found := map[string]bool{}
	for {
		entry, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found[entry.Name] = true
	}
	for _, want := range []string{"oikela", "brand/css/tokens.css", "brand/fonts/outfit-OFL.txt",
		"brand/fonts/dm-sans.woff2", "brand/logos/horizontal-dark.svg"} {
		if !found[want] {
			t.Errorf("enrollment bundle omitted %s", want)
		}
	}
}

func TestBrowserHandoffUsesTheLaunchLocation(t *testing.T) {
	var output bytes.Buffer
	printBrowserHandoff(&output, "127.0.0.1:18794", "fixture", false)
	if !strings.Contains(output.String(), "on this computer") || strings.Contains(output.String(), "Termius") {
		t.Fatal("workstation enrollment must use its local browser tunnel")
	}
	output.Reset()
	printBrowserHandoff(&output, "127.0.0.1:18794", "fixture", true)
	for _, expected := range []string{"If your browser is on another computer", "destination address", "18794", "127.0.0.1", "/claim"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("host enrollment did not explain %s", expected)
		}
	}
}
