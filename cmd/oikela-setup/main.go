// oikela-setup is a workstation-only, standalone release downloader.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"
	"oikela/internal/setup"
)

var releaseVersion = "development"
var newClient = setup.New

func credentials(private bool) (string, error) {
	for _, key := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := os.Getenv(key); token != "" {
			return token, nil
		}
	}
	if !private {
		return "", nil
	}
	// Reuse an existing workstation session if available, without requiring CLI.
	if path, err := exec.LookPath("gh"); err == nil {
		cmd := exec.Command(path, "auth", "token", "--hostname", "github.com")
		if data, err := cmd.Output(); err == nil && strings.TrimSpace(string(data)) != "" {
			return strings.TrimSpace(string(data)), nil
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf("private access needs a terminal or GH_TOKEN in the workstation environment")
	}
	fmt.Println("Private build access: use a GitHub token with read-only Contents access to baldbandit01/oikela. It is used only for this download and is never saved.")
	fmt.Print("GitHub token (hidden): ")
	data, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil || len(data) == 0 {
		return "", fmt.Errorf("no credential supplied; retry with private repository access")
	}
	return strings.TrimSpace(string(data)), nil
}

func prerequisite() error {
	missing := []string{}
	for _, tool := range []string{"ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if runtime.GOOS == "windows" {
		return fmt.Errorf("OpenSSH Client is needed (%s missing). Open Windows Settings → System → Optional features → View features, add OpenSSH Client, then reopen Oikela Setup. If your organization manages optional features, ask its administrator", strings.Join(missing, ", "))
	}
	return fmt.Errorf("OpenSSH Client is needed (%s missing). On Ubuntu/Debian run: sudo apt install openssh-client. On Fedora run: sudo dnf install openssh-clients. Then reopen Oikela Setup", strings.Join(missing, ", "))
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("oikela-setup", flag.ContinueOnError)
	flags.SetOutput(out)
	channel := flags.String("channel", "stable", "stable, experimental, or an exact version tag")
	public := flags.Bool("public", false, "anonymous download; ignore workstation credentials")
	private := flags.Bool("private", false, "use private repository access on this workstation")
	verifyOnly := flags.Bool("verify-only", false, "download and verify without enrollment")
	kit := flags.String("kit", "", "reuse a saved setup folder; never use a shared or untrusted folder")
	version := flags.Bool("version", false, "show setup program version")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *version {
		fmt.Fprintln(out, releaseVersion)
		return nil
	}
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "windows" && runtime.GOOS != "linux") {
		return fmt.Errorf("use a Windows or Linux 64-bit AMD64 computer")
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return fmt.Errorf("open Setup as your regular workstation user; use the separate host guide for server installation")
	}
	if !*verifyOnly {
		if err := prerequisite(); err != nil {
			return err
		}
	}
	reader := bufio.NewReader(in)
	interactive := len(args) == 0 && term.IsTerminal(int(os.Stdin.Fd()))
	if interactive {
		fmt.Fprintln(out, "Oikela Setup\n1. Stable (recommended)\n2. Experimental (test sites only)\n3. Exact version")
		fmt.Fprint(out, "Choose [1]: ")
		choice, _ := reader.ReadString('\n')
		switch strings.TrimSpace(choice) {
		case "", "1":
		case "2":
			*channel = "experimental"
		case "3":
			fmt.Fprint(out, "Version tag: ")
			line, _ := reader.ReadString('\n')
			*channel = strings.TrimSpace(line)
		default:
			return fmt.Errorf("choose 1, 2, or 3 and retry")
		}
		fmt.Fprint(out, "Private development download? [y/N]: ")
		line, _ := reader.ReadString('\n')
		*private = strings.EqualFold(strings.TrimSpace(line), "y")
		*public = !*private
	}
	if *public && *private {
		return fmt.Errorf("choose either private or public access")
	}
	token := ""
	var err error
	if !*public {
		token, err = credentials(*private)
		if err != nil {
			return err
		}
	}
	client := newClient(token, out)
	fmt.Fprintln(out, "Checking the selected release…")
	r, err := client.Resolve(ctx, *channel)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Selected %s (commit %s).\n", r.Tag, r.Revision)
	if r.Prerelease {
		fmt.Fprintln(out, "Experimental build: disposable test sites and synthetic data only. Physical installation and household usability still need qualification.")
	}
	if interactive {
		fmt.Fprint(out, "Download and continue? [y/N]: ")
		line, _ := reader.ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(line), "y") {
			return nil
		}
	}
	suffix := "linux-amd64.tar.gz"
	if runtime.GOOS == "windows" {
		suffix = "windows-amd64.zip"
	}
	a, err := r.Asset("oikela-" + strings.TrimPrefix(r.Tag, "v") + "-" + suffix)
	if err != nil {
		return err
	}
	if *kit == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return fmt.Errorf("cannot find your private download folder")
		}
		base = filepath.Join(base, "Oikela")
		if err = os.MkdirAll(base, 0700); err != nil {
			return fmt.Errorf("cannot create private setup folder; check disk space and permissions")
		}
		*kit, err = os.MkdirTemp(base, "setup-"+r.Tag+"-")
		if err != nil {
			return err
		}
		if err = setup.ProtectFolder(*kit); err != nil {
			return fmt.Errorf("cannot protect your private setup folder")
		}
	}
	*kit, err = filepath.Abs(*kit)
	if err != nil {
		return err
	}
	if !setup.PrivateFolder(*kit) {
		return fmt.Errorf("use a private setup folder owned by your workstation account")
	}
	fmt.Fprintf(out, "Keep this setup folder for retry and offline recovery: %s\n", *kit)
	archive, err := client.Download(ctx, *kit, a)
	if err != nil {
		return err
	}
	if err = setup.Record(*kit, r, a); err != nil {
		return err
	}
	unpack, err := os.MkdirTemp(*kit, "verified-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(unpack)
	fmt.Fprintln(out, "Checking all installation files…")
	if err = setup.Extract(archive, unpack, r.Tag, r.Revision, runtime.GOOS == "windows"); err != nil {
		return err
	}
	// Keep the verified kit including source and licenses for offline recovery.
	saved, err := os.MkdirTemp(*kit, "ready-")
	if err != nil {
		return err
	}
	os.Remove(saved)
	if err = os.Rename(unpack, saved); err != nil {
		return err
	}
	fmt.Fprintf(out, "Verified installation files: %s\n", saved)
	if *verifyOnly {
		fmt.Fprintln(out, "Verification complete. No enrollment or server changes were made.")
		return nil
	}
	binary := "oikela-linux-amd64"
	if runtime.GOOS == "windows" {
		binary = "oikela-enroll.exe"
	}
	childArgs := append([]string{"enroll", "--binary", filepath.Join(saved, "oikela-linux-amd64")}, flags.Args()...)
	cmd := exec.CommandContext(ctx, filepath.Join(saved, binary), childArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = out
	cmd.Stderr = out
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GITHUB_ACTIONS", "ACTIONS_RUNTIME_TOKEN":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("setup paused. Keep the printed enrollment folder; inspect the last operation before retrying with -- --resume FOLDER. Your verified kit is saved at %s", saved)
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Oikela:", err)
	}
	if len(os.Args) == 1 && term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Print("Press Enter to close…")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}
