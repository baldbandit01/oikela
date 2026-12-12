package setup

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Extract accepts only regular relative files in a fresh private directory.
// Verify the outer archive digest before calling it. Internal hashes are an
// additional consistency check, never an independent publisher signature.
func Extract(archive, dir, tag, revision string, windows bool) error {
	total := int64(0)
	count := 0
	put := func(name string, size int64, reader io.Reader) error {
		count++
		total += size
		if count > 10000 || size < 0 || size > 2<<30 || total < 0 || total > 2<<30 || !safeName(name) {
			return fmt.Errorf("unsafe release archive")
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("duplicate or unsafe archive entry")
		}
		n, err := io.Copy(f, io.LimitReader(reader, size+1))
		cerr := f.Close()
		if err != nil || cerr != nil || n != size {
			return fmt.Errorf("incomplete archive entry")
		}
		return nil
	}
	if windows {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return fmt.Errorf("invalid release ZIP")
		}
		defer z.Close()
		for _, f := range z.File {
			if !f.Mode().IsRegular() {
				return fmt.Errorf("unsupported ZIP entry")
			}
			reader, err := f.Open()
			if err != nil {
				return err
			}
			err = put(f.Name, int64(f.UncompressedSize64), reader)
			reader.Close()
			if err != nil {
				return err
			}
		}
	} else {
		f, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("invalid release archive")
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("invalid release archive")
			}
			if h.Typeflag != tar.TypeReg {
				return fmt.Errorf("unsupported archive entry")
			}
			if err = put(h.Name, h.Size, tr); err != nil {
				return err
			}
		}
	}
	manifest, err := os.Open(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return fmt.Errorf("missing internal checksums")
	}
	defer manifest.Close()
	seen := map[string]bool{"SHA256SUMS": true}
	scanner := bufio.NewScanner(manifest)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), "  ", 2)
		if len(parts) != 2 || !checksum.MatchString("sha256:"+parts[0]) || seen[parts[1]] {
			return fmt.Errorf("invalid internal checksum record")
		}
		name := parts[1]
		if !safeName(name) {
			return fmt.Errorf("unsafe internal checksum path")
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("missing release file")
		}
		a := Asset{Size: info.Size(), Digest: "sha256:" + parts[0]}
		if !verify(path, a) {
			return fmt.Errorf("internal integrity verification failed")
		}
		seen[name] = true
	}
	if err = scanner.Err(); err != nil {
		return err
	}
	if len(seen) != count {
		return fmt.Errorf("archive contains unverified files")
	}
	meta, err := os.ReadFile(filepath.Join(dir, "RELEASE"))
	if err != nil {
		return err
	}
	platform := "linux/amd64"
	if windows {
		platform = "windows/amd64"
	}
	lines := "\n" + string(meta)
	if !strings.Contains(lines, "\nbinary_revision="+revision+"\n") || !strings.Contains(lines, "\nversion="+strings.TrimPrefix(tag, "v")+"\n") || !strings.Contains(lines, "\nplatform="+platform+"\n") {
		return fmt.Errorf("wrong release version or platform")
	}
	binary := "oikela-linux-amd64"
	if windows {
		binary = "oikela-enroll.exe"
	}
	for _, name := range []string{binary, "oikela-linux-amd64"} {
		if !seen[name] {
			return fmt.Errorf("missing executable")
		}
	}
	return os.Chmod(filepath.Join(dir, binary), 0700)
}

// Record stores public verification facts only; never authentication material.
func Record(dir string, r Release, a Asset) error {
	content := fmt.Sprintf("release=%s\nrevision=%s\nasset=%s\n%s\n", r.Tag, r.Revision, a.Name, a.Digest)
	// Revision is informational; do not permit release metadata to forge records.
	if strings.ContainsAny(r.Revision, "\r\n") {
		return fmt.Errorf("invalid release revision")
	}
	return os.WriteFile(filepath.Join(dir, "VERIFIED.txt"), []byte(content), 0600)
}

// Win32 trims trailing dots/spaces in path components. Reject those aliases on
// every platform so a kit cannot turn ".. " into parent traversal on Windows.
func safeName(name string) bool {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) || !filepath.IsLocal(filepath.FromSlash(name)) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.TrimRight(part, " .") != part {
			return false
		}
	}
	return true
}
