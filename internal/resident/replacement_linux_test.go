package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"oikela/internal/backup"
)

func TestReplacementRejectsUnsafeArchiveEntries(t *testing.T) {
	for _, entry := range []tar.Header{
		{Name: "../outside", Typeflag: tar.TypeReg},
		{Name: "/guest/absolute", Typeflag: tar.TypeReg},
		{Name: "guest/../controller/key", Typeflag: tar.TypeReg},
		{Name: "guest/link", Linkname: "/outside", Typeflag: tar.TypeSymlink},
		{Name: "guest/link", Linkname: "capture-complete", Typeflag: tar.TypeLink},
	} {
		t.Run(entry.Name, func(t *testing.T) {
			var data bytes.Buffer
			archive := tar.NewWriter(&data)
			if err := archive.WriteHeader(&entry); err != nil {
				t.Fatal(err)
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			if err := extractRecovery(&data, t.TempDir()); err == nil {
				t.Fatal("accepted an unsafe archive entry")
			}
		})
	}
}

func disposableRepository(t *testing.T, ctx context.Context, lab string) (string, backup.Binding, func() func(), func()) {
	t.Helper()
	release := os.Getenv("OIKELA_TEST_KOPIA")
	if release == "" {
		t.Skip("set OIKELA_TEST_KOPIA to the pinned Kopia release executable")
	}
	repository := filepath.Join(lab, "repository")
	if err := os.Mkdir(repository, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(lab, "tools"), 0700); err != nil {
		t.Fatal(err)
	}
	pinned := filepath.Join(lab, "tools", "kopia-"+backup.Version)
	data, err := os.ReadFile(release)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pinned, data, 0700); err != nil {
		t.Fatal(err)
	}
	binary, err := backup.EnsureBinary(ctx, filepath.Dir(pinned))
	if err != nil {
		t.Fatal(err)
	}
	admin := func(args ...string) *exec.Cmd {
		flags := []string{"--config-file=" + filepath.Join(repository, "kopia.config"),
			"--disable-file-logging", "--no-use-keyring", "--no-persist-credentials", "--no-progress"}
		cmd := exec.CommandContext(ctx, binary, append(flags, args...)...)
		cmd.Env = append(os.Environ(), "KOPIA_PASSWORD=synthetic-only-repository-password",
			"XDG_CACHE_HOME="+filepath.Join(repository, "cache"),
			"XDG_CONFIG_HOME="+filepath.Join(repository, "config"),
			"KOPIA_LOG_DIR="+filepath.Join(repository, "logs"))
		return cmd
	}
	run := func(args ...string) {
		t.Helper()
		if output, err := admin(args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", args[0], err, output)
		}
	}
	run("repository", "create", "filesystem", "--path="+filepath.Join(repository, "objects"), "--no-enable-actions")
	const password = "synthetic-only-delegated-password"
	run("server", "users", "add", "household@controller", "--user-password="+password)
	run("server", "users", "add", "neighbor@controller", "--user-password="+password)
	listener := loopbackTestListener(t)
	addr := listener.Addr().String()
	listener.Close()
	fixtureTLS := httptest.NewTLSServer(http.NotFoundHandler())
	cert := fixtureTLS.TLS.Certificates[0]
	fixtureTLS.Close()
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath, keyPath := filepath.Join(repository, "cert.pem"), filepath.Join(repository, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(cert.Certificate[0])
	fingerprint := hex.EncodeToString(hash[:])
	startRepository := func() func() {
		t.Helper()
		cmd := admin("server", "start", "--address=https://"+addr, "--tls-cert-file="+certPath, "--tls-key-file="+keyPath, "--no-ui", "--no-control-api")
		var serverLog bytes.Buffer
		cmd.Stdout, cmd.Stderr = &serverLog, &serverLog
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stopped := false
		stop := func() {
			if !stopped {
				stopped = true
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				if t.Failed() {
					t.Log(serverLog.String())
				}
			}
		}
		t.Cleanup(stop)
		for limit := time.Now().Add(15 * time.Second); time.Now().Before(limit); {
			conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
			if err == nil {
				conn.Close()
				return stop
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("disposable Kopia server did not become reachable")
		return nil
	}
	stopRepository := startRepository()
	binding, err := backup.NewBinding("https://"+addr, fingerprint, "household", "controller", password)
	if err != nil {
		t.Fatal(err)
	}
	return binary, binding, startRepository, stopRepository
}

// Exercise the published command with the same synthetic repository and
// independently held receipt as the replacement drill. A successful notice
// must never turn a failed extraction into an apparent recovery.
func checkRecoveryNotice(t *testing.T, ctx context.Context, binding backup.Binding, point backup.Receipt, cache string) {
	t.Helper()
	output := filepath.Join(t.TempDir(), "recovered")
	bin := filepath.Join(t.TempDir(), "oikela")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/oikela")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
	if result, err := build.CombinedOutput(); err != nil {
		t.Fatalf("could not build recovery command: %v: %s", err, result)
	}
	raw, err := json.Marshal(binding)
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range []string{strings.Repeat("0", 64), point.SHA256} {
		cmd := exec.CommandContext(ctx, bin, "recover-household", "--output", output, "--snapshot", point.SnapshotID,
			"--sha256", digest, "--max-bytes", "1048576", "--tool-cache", cache)
		cmd.Stdin = bytes.NewReader(raw)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		message := stderr.String()
		if stdout.Len() != 0 || strings.Contains(message, binding.Password) || strings.Contains(message, point.SnapshotID) || strings.Contains(message, digest) {
			t.Fatal("unexpected output or private recovery information")
		}
		if digest != point.SHA256 {
			if err == nil || !strings.Contains(message, "did not match") || strings.Contains(message, "Archive verified") ||
				strings.Contains(message, "No services were started") || strings.Contains(message, "An older backup") {
				t.Fatal("failed recovery reported the wrong outcome")
			}
			if _, err := os.Lstat(output); !os.IsNotExist(err) {
				t.Fatal("failed command published output")
			}
			continue
		}
		if err != nil || strings.Count(message, "\n") != 2 || !strings.Contains(message, "No services were started") ||
			!strings.Contains(message, "someone you removed") || !strings.Contains(message, "offline") {
			t.Fatal("missing access review after successful extraction", err)
		}
		if data, err := os.ReadFile(filepath.Join(output, "guest/library/example.jpg")); err != nil || string(data) != "synthetic original photo" {
			t.Fatal("missing recovered photo")
		}
	}
}

func TestReplacementRecoversFromDisposableKopia(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	lab := t.TempDir()
	binary, binding, startRepository, stopRepository := disposableRepository(t, ctx, lab)
	source := filepath.Join(lab, "original-controller")
	client, err := backup.NewClient(binary, source, binding)
	if err != nil {
		t.Fatal(err)
	}
	const id = "abcdef0123456789abcdef01"
	const ownerPassword = "fixture owner recovery password"
	verifier, err := prepareRecoveryVerifier(ownerPassword)
	if err != nil {
		t.Fatal(err)
	}
	// The tables are synthetic. This checks recovery point selection and replay,
	// not provider authorization or membership policy.
	pg := os.Getenv("OIKELA_TEST_POSTGRES")
	var call func(string, ...string) []byte
	var stop func()
	if pg != "" {
		call, stop = recoveryPostgres(t, ctx, pg, filepath.Join(source, "pg"))
		call("createdb", "photos")
		call("createdb", "identity")
		call("psql", "--dbname=photos", "-c", "CREATE TABLE photos (original text PRIMARY KEY, viewer text); INSERT INTO photos VALUES ('example.jpg','fixture-member');")
		call("psql", "--dbname=identity", "-c", "CREATE TABLE members (subject text PRIMARY KEY, active boolean); INSERT INTO members VALUES ('fixture-owner',true),('fixture-member',true);")
	}
	capture := func(id, series string, profile householdArchiveProfile) backup.Receipt {
		t.Helper()
		dump := func(db string) []byte {
			if call == nil {
				return []byte("PGDMP" + strings.Repeat("x", 1024))
			}
			return call("pg_dump", "--dbname="+db, "-Fc", "--no-owner", "--no-privileges")
		}
		photosDump, identityDump := dump("photos"), dump("identity")
		receipt, err := client.Capture(ctx, id, series, func(dst io.Writer) error {
			archive := tar.NewWriter(dst)
			if err := archive.WriteHeader(&tar.Header{Name: "guest/library", Typeflag: tar.TypeDir}); err != nil {
				return err
			}
			entries := map[string]string{
				"guest/photos.dump":         string(photosDump),
				"guest/identity.dump":       string(identityDump),
				"guest/library/example.jpg": "synthetic original photo",
				"guest/guest-capture":       id + "\n", "capture-complete": id + "\n",
				"controller/recovery.sha256": verifier,
			}
			for _, name := range []string{"guest/compose.yaml", "guest/compose.access.yaml", "guest/photos-config.json", "guest/identity/compose.yaml", "guest/identity/.env", "guest/login-client.pat", "controller/" + providerStateFile, "controller/" + providerSecretsFile, "controller/" + oidcSettingsFile, "controller/" + householdCertificateFile, "controller/" + householdIdentityFile, "controller/" + dnsCredentialsFile} {
				entries[name] = "synthetic configuration"
			}
			if profile == coreWithPhotosArchive {
				entries["guest/archive-profile"] = string(profile) + "\n"
				for _, name := range []string{
					"guest/identity/routes.yaml", "guest/identity/ca.pem", "guest/identity/tls.pem", "guest/identity/tls.key",
					"guest/oikela-home-portal/operation", "guest/oikela-home-portal/config.json",
					"guest/oikela-home-portal/oikela", "guest/oikela-home-portal.service",
					"guest/.env", "guest/.photos-admin.json", "guest/oauth-ca.pem",
				} {
					entries[name] = "synthetic configuration"
				}
			}
			for name, value := range entries {
				if err := writeCaptureEntry(archive, name, []byte(value)); err != nil {
					return err
				}
			}
			return archive.Close()
		}, func(r io.Reader) error {
			return verifyHouseholdArchiveProfile(r, id, verifier, profile == coreWithPhotosArchive, profile)
		})
		if err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	legacy := capture(id, "", legacyPhotosArchive)
	const series = "1234567890abcdef12345678"
	const beforeID = "111111111111111111111111"
	before := capture(beforeID, series, coreWithPhotosArchive)
	if call != nil {
		changed := func(db, sql, want string) {
			t.Helper()
			if got := strings.TrimSpace(string(call("psql", "--dbname="+db, "-Atq", "-c", sql))); got != want {
				t.Fatalf("expected one current grant in %s, got %q", db, got)
			}
		}
		changed("photos", "UPDATE photos SET viewer=NULL WHERE viewer='fixture-member' RETURNING original", "example.jpg")
		changed("identity", "UPDATE members SET active=false WHERE subject='fixture-member' AND active RETURNING subject", "fixture-member")
	}
	const afterID = "222222222222222222222222"
	receipt := capture(afterID, series, coreWithPhotosArchive)
	if stop != nil {
		stop()
	}
	if before.SnapshotID == receipt.SnapshotID || before.SHA256 == receipt.SHA256 {
		t.Fatal("distinct recovery points collapsed")
	}
	// A retry must find the original operation even after a newer capture.
	for _, point := range []struct {
		id   string
		want backup.Receipt
	}{{beforeID, before}, {afterID, receipt}} {
		got, err := client.Capture(ctx, point.id, series, func(io.Writer) error {
			return fmt.Errorf("retry attempted another write")
		}, func(r io.Reader) error {
			return verifyHouseholdArchiveProfile(r, point.id, verifier, true, coreWithPhotosArchive)
		})
		if err != nil || got != point.want {
			t.Fatalf("retry changed recovery point %s: %v", point.id, err)
		}
	}
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	attempt := func(binding backup.Binding, receipt backup.Receipt, maxBytes int64, want string) string {
		t.Helper()
		root := t.TempDir()
		destination := filepath.Join(root, "replacement")
		err := RecoverHouseholdArchive(ctx, binding, receipt, destination, filepath.Dir(binary), maxBytes)
		if want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %q, got %v", want, err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("failed recovery published files")
			}
		}
		return destination
	}
	stopRepository()
	attempt(binding, receipt, 1<<20, "could not connect")
	startRepository()
	attempt(binding, legacy, 1<<20, "")
	attempt(binding, backup.Receipt{SnapshotID: before.SnapshotID, SHA256: receipt.SHA256}, 1<<20, "did not match")
	prior := attempt(binding, before, 1<<20, "")
	if marker, err := os.ReadFile(filepath.Join(prior, "capture-complete")); err != nil || string(marker) != beforeID+"\n" {
		t.Fatal("the earlier receipt did not restore its own capture")
	}
	recovered := attempt(binding, receipt, 1<<20, "")
	if marker, err := os.ReadFile(filepath.Join(recovered, "capture-complete")); err != nil || string(marker) != afterID+"\n" {
		t.Fatal("wrong capture restored")
	}
	value, err := os.ReadFile(filepath.Join(recovered, "guest/library/example.jpg"))
	if err != nil || string(value) != "synthetic original photo" {
		t.Fatalf("original photo unavailable: %v", err)
	}
	value, err = os.ReadFile(filepath.Join(recovered, "controller/recovery.sha256"))
	if err != nil || !matchesRecoveryPassword(string(value), ownerPassword) {
		t.Fatalf("recovery verifier unavailable: %v", err)
	}
	info, err := os.Stat(filepath.Join(recovered, "controller/recovery.sha256"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("recovery credentials are not private: %v", err)
	}
	if pg != "" {
		oldCall, oldStop := recoveryPostgres(t, ctx, pg, filepath.Join(lab, "prior-pg"))
		for _, table := range []struct{ db, query, want string }{
			{"photos", "SELECT original, viewer FROM photos", "example.jpg|fixture-member"},
			{"identity", "SELECT subject, active FROM members ORDER BY subject", "fixture-member|t\nfixture-owner|t"},
		} {
			oldCall("createdb", table.db)
			oldCall("pg_restore", "--exit-on-error", "--dbname="+table.db, filepath.Join(prior, "guest", table.db+".dump"))
			if got := strings.TrimSpace(string(oldCall("psql", "--dbname="+table.db, "-At", "-c", table.query))); got != table.want {
				t.Fatalf("prior %s replay produced %q", table.db, got)
			}
		}
		oldStop()
		call, stop := recoveryPostgres(t, ctx, pg, filepath.Join(lab, "replacement-pg"))
		defer stop()
		for _, table := range []struct{ db, query, want string }{
			{"photos", "SELECT original, viewer IS NULL FROM photos", "example.jpg|t"},
			{"identity", "SELECT subject, active FROM members ORDER BY subject", "fixture-member|f\nfixture-owner|t"},
		} {
			call("createdb", table.db)
			call("pg_restore", "--exit-on-error", "--dbname="+table.db, filepath.Join(recovered, "guest", table.db+".dump"))
			if got := strings.TrimSpace(string(call("psql", "--dbname="+table.db, "-At", "-c", table.query))); got != table.want {
				t.Fatalf("%s replay produced %q", table.db, got)
			}
		}
		t.Log("replayed both PostgreSQL custom-format dumps into a distinct empty cluster")
	}
	if err := RecoverHouseholdArchive(ctx, binding, receipt, recovered, filepath.Dir(binary), 1<<20); err == nil {
		t.Fatal("existing destination was accepted")
	}
	mismatch := receipt
	mismatch.SHA256 = strings.Repeat("0", 64)
	attempt(binding, mismatch, 1<<20, "did not match")
	other := binding
	other.Username = "neighbor"
	attempt(other, receipt, 1<<20, "unavailable to this recovery account")
	untrusted := binding
	untrusted.Fingerprint = strings.Repeat("0", 64)
	attempt(untrusted, receipt, 1<<20, "could not connect")
	attempt(binding, receipt, 512, "size limit")
	checkRecoveryNotice(t, ctx, binding, receipt, filepath.Dir(binary))
}

func TestRefreshHTTPDoesNotFollowClaimRedirect(t *testing.T) {
	server := &httptest.Server{Listener: loopbackTestListener(t), Config: &http.Server{}}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/claim" {
			t.Error("followed claim redirect")
		}
		w.Header().Set("X-Oikela-Controller", "resident")
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
	})
	server.Start()
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	if err := CheckRefreshHTTP(context.Background(), port, http.StatusSeeOther); err != nil {
		t.Fatal(err)
	}
}

// recoveryPostgres listens on a private directory's Unix socket, with TCP disabled.
func recoveryPostgres(t *testing.T, ctx context.Context, bin, root string) (func(string, ...string) []byte, func()) {
	t.Helper()
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "data")
	socket, err := os.MkdirTemp("", "oikela-pg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socket) })
	command := func(name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, filepath.Join(bin, name), args...)
		cmd.Env = append(os.Environ(), "PGHOST="+socket, "PGPORT=5432", "PGUSER=fixture", "PGDATABASE=postgres", "LC_ALL=C")
		return cmd
	}
	call := func(name string, args ...string) []byte {
		t.Helper()
		var stderr bytes.Buffer
		cmd := command(name, args...)
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s failed: %v: %s", name, err, stderr.String())
		}
		return output
	}
	call("initdb", "-D", dir, "-U", "fixture", "-A", "trust", "--locale=C", "--encoding=UTF8", "--no-instructions")
	cmd := command("postgres", "-D", dir, "-h", "", "-k", socket)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			_ = cmd.Process.Signal(syscall.SIGINT)
			if err := cmd.Wait(); err != nil {
				t.Errorf("postgres shutdown failed: %v: %s", err, log.String())
			}
		}
	}
	t.Cleanup(stop)
	for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); {
		if command("pg_isready", "-q").Run() == nil {
			return call, stop
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	t.Fatalf("postgres did not become ready: %s", log.String())
	return nil, nil
}
