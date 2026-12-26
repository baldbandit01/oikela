package proxmox

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const debianCloud = "https://cdimage.debian.org/images/cloud/trixie/"
const MaxImageBytes int64 = 4 << 30

var debianBuild = regexp.MustCompile(`href="([0-9]{8}-[0-9]+)/"`)

func publisherClient(artifact bool) *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil ||
				req.URL.RawQuery != "" || (!artifact && req.URL.Host != via[0].URL.Host) ||
				(artifact && req.URL.Path != via[0].URL.Path) {
				return fmt.Errorf("unexpected Debian publisher redirect")
			}
			return nil
		},
	}
}

func publisherGet(ctx context.Context, address string, artifact bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := publisherClient(artifact).Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("Debian publisher returned HTTP %d", response.StatusCode)
	}
	return response, nil
}

func metadata(ctx context.Context, address string) ([]byte, error) {
	response, err := publisherGet(ctx, address, false)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err == nil && len(data) > limit {
		err = fmt.Errorf("Debian metadata exceeds the size limit")
	}
	return data, err
}

func manifestHash(manifest []byte, filename string) string {
	var hash string
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == filename {
			if len(fields) != 2 || hash != "" || len(fields[0]) != 128 || !checksum.MatchString(fields[0]) {
				return ""
			}
			hash = fields[0]
		}
	}
	return hash
}

// Distinguish a clean nonmatch from a malformed or duplicate matching row.
// The latest-alias fallback may try an older build only after a clean nonmatch.
func fallbackManifestHash(manifest []byte, filename string) (string, error) {
	var hash string
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.TrimPrefix(fields[1], "*") != filename {
			continue
		}
		if hash != "" || len(fields) != 2 || len(fields[0]) != 128 || !checksum.MatchString(fields[0]) {
			return "", fmt.Errorf("ambiguous or invalid dated Debian candidate")
		}
		hash = fields[0]
	}
	if hash == "" {
		return "", fmt.Errorf("dated Debian manifest has no matching candidate")
	}
	return hash, nil
}

// ResolveDebianVM selects a dated image whose digest matches the publisher's
// latest genericcloud candidate and is independently listed in its dated manifest.
func ResolveDebianVM(ctx context.Context) (string, string, error) {
	latest, err := metadata(ctx, debianCloud+"latest/SHA512SUMS")
	if err != nil {
		return "", "", err
	}
	const alias = "debian-13-genericcloud-amd64.qcow2"
	var hash, build, name, digest string
	for _, line := range strings.Split(string(latest), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		filename := strings.TrimPrefix(fields[1], "*")
		id := strings.TrimSuffix(strings.TrimPrefix(filename, "debian-13-genericcloud-amd64-"), ".qcow2")
		if filename != alias && !vmImage.MatchString(debianCloud+id+"/"+filename) {
			continue
		}
		if len(fields) != 2 || len(fields[0]) != 128 || !checksum.MatchString(fields[0]) {
			return "", "", fmt.Errorf("invalid Debian candidate checksum")
		}
		if filename == alias {
			if hash != "" {
				return "", "", fmt.Errorf("ambiguous Debian latest alias")
			}
			hash = fields[0]
		} else {
			if name != "" {
				return "", "", fmt.Errorf("ambiguous dated Debian candidates")
			}
			build, name, digest = id, filename, fields[0]
		}
	}
	if name != "" {
		if hash != "" && hash != digest {
			return "", "", fmt.Errorf("Debian alias and dated checksums disagree")
		}
		dated, err := metadata(ctx, debianCloud+build+"/SHA512SUMS")
		if err != nil || manifestHash(dated, name) != digest {
			return "", "", fmt.Errorf("dated publisher manifest could not confirm the candidate")
		}
		return debianCloud + build + "/" + name, digest, nil
	}
	if hash == "" {
		return "", "", fmt.Errorf("Debian latest manifest has no unique genericcloud candidate")
	}
	index, err := metadata(ctx, debianCloud)
	if err != nil {
		return "", "", err
	}
	var builds []string
	for _, match := range debianBuild.FindAllSubmatch(index, -1) {
		builds = append(builds, string(match[1]))
	}
	slices.Sort(builds)
	builds = slices.Compact(builds)
	revisions := make(map[string]uint64, len(builds))
	for _, build := range builds {
		revision, err := strconv.ParseUint(build[9:], 10, 64)
		if err != nil {
			return "", "", fmt.Errorf("invalid Debian build revision")
		}
		revisions[build] = revision
	}
	slices.SortFunc(builds, func(a, b string) int {
		if a[:8] != b[:8] {
			return strings.Compare(b[:8], a[:8])
		}
		return cmp.Compare(revisions[b], revisions[a])
	})
	for i := 1; i < len(builds); i++ {
		if builds[i][:8] == builds[i-1][:8] && revisions[builds[i]] == revisions[builds[i-1]] {
			return "", "", fmt.Errorf("ambiguous Debian build revisions")
		}
	}
	for _, build := range builds[:min(len(builds), 10)] {
		name := "debian-13-genericcloud-amd64-" + build + ".qcow2"
		dated, err := metadata(ctx, debianCloud+build+"/SHA512SUMS")
		if err != nil {
			return "", "", fmt.Errorf("dated publisher manifest could not be read: %w", err)
		}
		candidate, err := fallbackManifestHash(dated, name)
		if err != nil {
			return "", "", err
		}
		if candidate == hash {
			return debianCloud + build + "/" + name, hash, nil
		}
	}
	return "", "", fmt.Errorf("could not resolve latest Debian bytes to a dated manifest")
}

func downloadReviewedVM(ctx context.Context, p WorkloadPlan, directory string) (*os.File, error) {
	manifest, err := metadata(ctx, strings.TrimSuffix(p.ImageURL, path.Base(p.ImageURL))+"SHA512SUMS")
	if err != nil || manifestHash(manifest, path.Base(p.ImageURL)) != p.ImageChecksum {
		return nil, fmt.Errorf("dated publisher manifest could not confirm the reviewed digest")
	}
	response, err := publisherGet(ctx, p.ImageURL, true)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	file, err := os.CreateTemp(directory, ".vm-image-")
	if err != nil {
		return nil, err
	}
	hasher := sha512.New()
	count, err := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(response.Body, MaxImageBytes+1))
	if err == nil && (count == 0 || count > MaxImageBytes || hex.EncodeToString(hasher.Sum(nil)) != p.ImageChecksum) {
		err = fmt.Errorf("downloaded VM image does not match the reviewed size or checksum")
	}
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}
	return file, nil
}

func (r *Reader) checkImportVolume(ctx context.Context, review WorkloadReview, uploaded bool) error {
	store := "/nodes/" + review.Plan.Node + "/storage/" + review.Plan.ImageStorage
	var volumes []struct{ Volid string }
	if err := r.get(ctx, store+"/content?content=import", &volumes); err != nil {
		return err
	}
	matches := 0
	for _, volume := range volumes {
		if volume.Volid == "" {
			return &StorageCheckError{Message: "Oikela couldn’t identify every setup file. Check the storage connection and try again."}
		}
		if volume.Volid == review.ImageVolume {
			matches++
		}
	}
	if !uploaded && matches > 0 {
		return &StorageCheckError{Message: "The setup file already exists. Check the previous installation before trying again. Oikela won’t replace it."}
	}
	if uploaded && matches != 1 {
		return &StorageCheckError{Message: "Oikela couldn’t confirm a single copy of the uploaded setup file. Check the previous upload before trying again."}
	}
	return nil
}

func (r *Reader) uploadVM(ctx context.Context, review WorkloadReview, image *os.File) (string, error) {
	p := review.Plan
	store := "/nodes/" + p.Node + "/storage/" + p.ImageStorage
	if err := r.checkImportVolume(ctx, review, false); err != nil {
		return "", err
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for _, item := range [][2]string{{"content", "import"}, {"checksum-algorithm", "sha512"}, {"checksum", p.ImageChecksum}} {
		if err := writer.WriteField(item[0], item[1]); err != nil {
			return "", err
		}
	}
	if _, err := writer.CreateFormFile("filename", path.Base(review.ImageVolume)); err != nil {
		return "", err
	}
	offset := form.Len()
	if err := writer.Close(); err != nil {
		return "", err
	}
	info, err := image.Stat()
	if err != nil {
		return "", err
	}
	body := io.MultiReader(bytes.NewReader(form.Bytes()[:offset]), image, bytes.NewReader(form.Bytes()[offset:]))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.origin+"/api2/json"+store+"/upload", body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(form.Len()) + info.Size()
	req.Header.Set("Content-Type", writer.FormDataContentType())
	r.authorize(req)
	client := *r.client
	client.Timeout = 15 * time.Minute
	response, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("staging upload response was not confirmed")
	}
	defer response.Body.Close()
	var result struct{ Data string }
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("staging upload returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&result); err != nil || result.Data == "" {
		return "", fmt.Errorf("staging upload returned no confirmed task ID")
	}
	return result.Data, nil
}

func (r *Reader) serialHostKey(ctx context.Context, p WorkloadPlan) (string, error) {
	return r.serialHostKeyWithProgress(ctx, p, func(string) {})
}

func (r *Reader) serialHostKeyWithProgress(ctx context.Context, p WorkloadPlan, report func(string)) (string, error) {
	target := "/nodes/" + p.Node + "/qemu/" + strconv.Itoa(p.VMID)
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		var state struct{ Status string }
		if err := r.get(wait, target+"/status/current", &state); err != nil {
			return "", err
		}
		if state.Status == "running" {
			break
		}
		select {
		case <-wait.Done():
			return "", fmt.Errorf("VM did not enter running state")
		case <-time.After(250 * time.Millisecond):
		}
	}
	report("Opening the authenticated Proxmox serial console.")
	// Proxmox may serialize the console port as either a number or digit string.
	var ticket struct {
		User, Ticket string
		Port         json.Number
	}
	if err := r.request(ctx, http.MethodPost, target+"/termproxy", url.Values{"serial": {"serial0"}}, &ticket); err != nil {
		return "", err
	}
	identity, _, _ := strings.Cut(r.token, "=")
	if r.ticket != "" {
		identity = r.username
	}
	port, err := ticket.Port.Int64()
	if err != nil || port < 5900 || port > 5999 {
		return "", fmt.Errorf("Proxmox console returned an invalid port")
	}
	if ticket.User != identity || ticket.Ticket == "" || strings.ContainsAny(ticket.User+ticket.Ticket, "\r\n") {
		return "", fmt.Errorf("unexpected scoped console response")
	}
	query := url.Values{"port": {strconv.FormatInt(port, 10)}, "vncticket": {ticket.Ticket}}
	dialer := websocket.Dialer{Subprotocols: []string{"binary"}, HandshakeTimeout: 10 * time.Second}
	if transport, ok := r.client.Transport.(*http.Transport); ok {
		dialer.TLSClientConfig = transport.TLSClientConfig
	}
	address := "wss://" + strings.TrimPrefix(r.origin, "https://") + "/api2/json" + target + "/vncwebsocket?" + query.Encode()
	headers := &http.Request{Method: http.MethodGet, Header: make(http.Header)}
	r.authorize(headers)
	socket, response, err := dialer.DialContext(ctx, address, headers.Header)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return "", fmt.Errorf("scoped serial WebSocket handshake failed")
	}
	defer socket.Close()
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	defer stop()
	socket.SetReadLimit(1 << 20)
	_ = socket.SetReadDeadline(time.Now().Add(4 * time.Minute))
	_ = socket.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := socket.WriteMessage(websocket.TextMessage, []byte(ticket.User+":"+ticket.Ticket+"\n")); err != nil {
		return "", fmt.Errorf("could not authenticate the serial console")
	}
	_, data, err := socket.ReadMessage()
	if err != nil || !bytes.HasPrefix(data, []byte("OK")) {
		return "", fmt.Errorf("serial console did not confirm authentication")
	}
	report("Console connected. Waiting up to four minutes for the guest to print its SSH host key.")
	stopMessages, messagesDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(messagesDone)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				report("Still waiting for the guest SSH host key. A running guest may only print it on first boot.")
			case <-stopMessages:
				return
			}
		}
	}()
	defer func() {
		close(stopMessages)
		<-messagesDone
	}()
	data = data[2:]
	const begin = "-----BEGIN SSH HOST KEY KEYS-----"
	const end = "-----END SSH HOST KEY KEYS-----"
	for len(data) <= 1<<20 {
		if _, body, ok := bytes.Cut(data, []byte(begin)); ok {
			if block, _, complete := bytes.Cut(body, []byte(end)); complete {
				scanner := bufio.NewScanner(bytes.NewReader(block))
				var key string
				for scanner.Scan() {
					fields := strings.Fields(scanner.Text())
					if len(fields) >= 2 && fields[0] == "ssh-ed25519" {
						candidate := strings.Join(fields[:2], " ")
						if key != "" || !validEd25519(candidate) {
							return "", fmt.Errorf("invalid Ed25519 host key block")
						}
						key = candidate
					}
				}
				if key != "" && scanner.Err() == nil {
					return key, nil
				}
				return "", fmt.Errorf("no Ed25519 host key in console block")
			}
		}
		_, chunk, err := socket.ReadMessage()
		if err != nil {
			return "", fmt.Errorf("serial console closed before a complete trusted host key")
		}
		data = append(data, chunk...)
	}
	return "", fmt.Errorf("serial output exceeded the host key capture limit")
}

// RecoverControllerHostKey verifies the recorded start and guest configuration
// before opening its console or accepting a public key obtained independently
// from a trusted administrator. It does not submit VM operations.
func (r *Reader) RecoverControllerHostKey(ctx context.Context, plan WorkloadPlan, approval, task, trustedKey string, report func(string)) (string, error) {
	review, err := plan.Review()
	if err != nil || review.Digest != approval || plan.Origin != r.origin ||
		plan.OperationID == "" || !plan.Controller || plan.Kind != "qemu" || !plan.Boot {
		return "", fmt.Errorf("controller console recovery approval mismatch")
	}
	parts := strings.Split(task, ":")
	if len(parts) != 9 || parts[5] != "qmstart" || parts[6] != strconv.Itoa(plan.VMID) {
		return "", fmt.Errorf("enrollment record does not identify the controller start task")
	}
	report("Checking the recorded Proxmox start task.")
	if err := r.waitWorkloadTask(ctx, plan.Node, task); err != nil {
		return "", err
	}
	report("Checking the running VM against the saved enrollment plan.")
	if err := r.VerifyRunningWorkload(ctx, plan, approval); err != nil {
		return "", err
	}
	if trustedKey != "" {
		fields := strings.Fields(trustedKey)
		if len(fields) < 2 || strings.ContainsAny(strings.TrimSpace(trustedKey), "\r\n") {
			return "", fmt.Errorf("provide a single trusted Ed25519 public host key")
		}
		key := strings.Join(fields[:2], " ")
		if !validEd25519(key) {
			return "", fmt.Errorf("invalid trusted Ed25519 public host key")
		}
		report("Using the supplied trusted public host key. SSH will verify it before guest access.")
		return key, nil
	}
	return r.serialHostKeyWithProgress(ctx, plan, report)
}

type VMProgress func(phase, task, hostKey string) error

// RunNativeVM provisions through the provider API only. Each mutating request
// is preceded by a durable checkpoint and ambiguous requests are never replayed.
func (r *Reader) RunNativeVM(ctx context.Context, p WorkloadPlan, approved, directory string, progress VMProgress) error {
	return r.runNativeVM(ctx, p, approved, directory, progress, downloadReviewedVM, r.serialHostKey)
}

func (r *Reader) runNativeVM(ctx context.Context, p WorkloadPlan, approved, directory string, progress VMProgress,
	download func(context.Context, WorkloadPlan, string) (*os.File, error), capture func(context.Context, WorkloadPlan) (string, error)) error {
	review, err := p.Review()
	if err != nil || review.Digest != approved || p.Origin != r.origin || p.OperationID == "" || p.Kind != "qemu" || !p.Boot {
		return fmt.Errorf("native VM approval mismatch")
	}
	if err := progress("verifying-image", "", ""); err != nil {
		return err
	}
	image, err := download(ctx, p, directory)
	if err != nil {
		return err
	}
	defer os.Remove(image.Name())
	defer image.Close()
	// Download and verification can outlast the original storage review.
	info, err := image.Stat()
	if err != nil {
		return err
	}
	stores, err := r.NodeStorage(ctx, p.Node)
	if err != nil {
		return err
	}
	before := stores
	choices := RecommendStorage(stores)
	if err := choices.CheckSetup(p.Storage, p.ImageStorage); err != nil {
		return err
	}
	for _, store := range choices.Images {
		if store.ID == p.ImageStorage && store.Available < info.Size() {
			return &StorageCheckError{Message: "There isn’t enough space for the verified setup files. Free space in the selected location or choose another computer."}
		}
	}
	if err := progress("uploading", "", ""); err != nil {
		return err
	}
	task, err := r.uploadVM(ctx, review, image)
	if err != nil {
		return err
	}
	if err := progress("waiting-upload", task, ""); err != nil {
		return err
	}
	if err := r.waitWorkloadTask(ctx, p.Node, task); err != nil {
		return err
	}
	// The creation callback can activate a reviewed network. Check the
	// completed upload before allowing that or a VM creation request.
	stores, err = r.NodeStorage(ctx, p.Node)
	if err != nil {
		return err
	}
	if err := StorageAfterUpload(stores).CheckSetup(p.Storage, p.ImageStorage); err != nil {
		return err
	}
	// Names can be reused for different backends. A matching type
	// still does not prove ownership or identify the physical pool.
	for _, old := range before {
		if old.ID != p.Storage && old.ID != p.ImageStorage {
			continue
		}
		for _, current := range stores {
			if current.ID == old.ID && current.Type != old.Type {
				return &StorageCheckError{Message: "The storage type changed during upload. Check the selected locations before trying again."}
			}
		}
	}
	if err := r.checkImportVolume(ctx, review, true); err != nil {
		return err
	}
	if err := progress("creating", "", ""); err != nil {
		return err
	}
	base := "/nodes/" + p.Node + "/qemu"
	target := base + "/" + strconv.Itoa(p.VMID)
	if err := r.request(ctx, http.MethodPost, base, review.Create, &task); err != nil {
		return err
	}
	if err := progress("waiting-create", task, ""); err != nil {
		return err
	}
	if err := r.waitWorkloadTask(ctx, p.Node, task); err != nil {
		return err
	}
	if err := r.verifyStoppedWorkload(ctx, p, target); err != nil {
		return err
	}
	if err := progress("starting", "", ""); err != nil {
		return err
	}
	if err := r.request(ctx, http.MethodPost, target+"/status/start", url.Values{}, &task); err != nil {
		return err
	}
	if err := progress("capturing-host-key", task, ""); err != nil {
		return err
	}
	key, err := capture(ctx, p)
	if err != nil {
		return err
	}
	if err := r.waitWorkloadTask(ctx, p.Node, task); err != nil {
		return err
	}
	if err := r.VerifyRunningWorkload(ctx, p, approved); err != nil {
		return err
	}
	return progress("verifying-guest", "", key)
}
