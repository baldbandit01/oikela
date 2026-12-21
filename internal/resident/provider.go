package resident

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"oikela/internal/household"
	"oikela/internal/proxmox"
)

const providerStateFile = "proxmox.json"
const providerSecretsFile = "proxmox-credentials.json"

type providerCredentials struct {
	Target               proxmox.EnrollmentTarget
	Network              proxmox.NetworkDetails
	Audit, Workload      string
	GuestKey             []byte
	ProviderCA           []byte `json:",omitempty"`
	GuestPublicKey       string
	RequireSiteReadiness bool `json:",omitempty"`
}

type providerJob struct {
	Review                               proxmox.WorkloadReview
	Status, Phase, Task, HostKey, Detail string
	StorageAttention                     string `json:",omitempty"`
	Updated                              time.Time
	SiteCheck                            *siteReadiness `json:",omitempty"`
	EnvironmentVerification              bool           `json:",omitempty"`
	ManagedTrial                         bool           `json:",omitempty"`
}

func (job *providerJob) interrupt(err error) {
	job.Status, job.Detail, job.StorageAttention = "interrupted", err.Error(), ""
	var storage *proxmox.StorageCheckError
	if errors.As(err, &storage) {
		job.StorageAttention = storage.Error()
	}
}

func (job providerJob) RetryBeforeSubmission() bool {
	return job.Status == "interrupted" && (job.Phase == "checking-provider" || job.Phase == "verifying-image")
}

func (job providerJob) HostFingerprint() string {
	encoded, _ := strings.CutPrefix(job.HostKey, "ssh-ed25519 ")
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 51 {
		return ""
	}
	digest := sha256.Sum256(key)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(digest[:])
}

type providerState struct {
	Enrollment           []string
	EnrollmentPending    bool
	PendingSite          *proxmox.EnrollmentPreferences `json:",omitempty"`
	EnrollmentError      string
	Job                  *providerJob
	SiteReadiness        *siteReadiness       `json:",omitempty"`
	HomeBackup           *homeBackupOperation `json:",omitempty"`
	HomeDNS              *homeDNSOperation    `json:",omitempty"`
	HomePreparation      *homePreparation     `json:",omitempty"`
	HomeProtection       *householdProtection `json:",omitempty"`
	HomePhotos           *homePhotosOperation `json:",omitempty"`
	HomeRemote           *homeRemoteOperation `json:",omitempty"`
	HomeCertificateIssue string               `json:",omitempty"`
	Home                 *homeIntent          `json:",omitempty"`
}

type providerDraft struct {
	expires             time.Time
	ID                  string
	Target              proxmox.EnrollmentTarget
	Stores, Disks, ISOs []proxmox.NodeStorage
	Nodes               []string
	Networks            []proxmox.GuestNetwork
	ObservedNetwork     proxmox.NetworkDetails
	ManagedPreview      *proxmox.ManagedSegment
	ManagedHostPhase    string
	ManagedOperation    string
	SuggestedID         int
	Create              bool
	Preferences         proxmox.EnrollmentTarget
	providerCA          []byte
	admin               *proxmox.Reader
	audit, workload     string
}

// ReviewScope binds permission approval to the selected network, storage
// and workload, even when several tabs share the same discovery draft.
func (d providerDraft) ReviewScope() string {
	data, _ := json.Marshal(d.Target)
	digest := sha256.Sum256(data)
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

const setupChoicesFile = "setup-connection-choices.json"
const managedHostConnectionFile = "managed-host-connection.json"

// The persisted review is a preference, never an authorization or proof of
// readiness. A new administrator session discovers current inventory again.
type setupConnectionChoices struct {
	Target proxmox.EnrollmentTarget
	Method string
}

func (p *providerControl) saveConnectionChoices(draft *providerDraft) error {
	method := "existing"
	if draft.Create {
		method = "create"
	}
	choices := setupConnectionChoices{Target: draft.Target, Method: method}
	data, err := json.Marshal(choices)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(p.dir, setupChoicesFile), data)
}

type providerView struct {
	SaveFailed        bool
	Network           proxmox.NetworkDetails
	WorkloadName      string
	Recovery          *enrollmentRecovery
	Target            *proxmox.EnrollmentTarget
	Draft             *providerDraft
	State             providerState
	Error             string
	RequiresReadiness bool
	CanCheckSite      bool
	ManagedPlacement  bool
	Defaults          url.Values
}

func (v providerView) SetupPath() string {
	switch {
	case v.Target != nil:
		return "/proxmox"
	case v.State.EnrollmentPending:
		return "/proxmox/setup/interrupted"
	case v.Draft == nil:
		return "/proxmox/setup/connect"
	case v.Draft.Target.Node == "":
		return "/proxmox/setup/host"
	case v.Draft.Target.DiskStorage == "":
		return "/proxmox/setup/placement"
	case v.Draft.Target.ImageStorage == "":
		return "/proxmox/setup/storage"
	default:
		return "/proxmox/setup/review"
	}
}

func (v providerView) SetupLabel() string {
	switch v.SetupPath() {
	case "/proxmox/setup/connect":
		return "Step 1 of 4 · Connect site"
	case "/proxmox/setup/host", "/proxmox/setup/placement":
		return "Step 2 of 4 · Plan the first workload"
	case "/proxmox/setup/storage":
		return "Step 3 of 4 · Choose storage"
	case "/proxmox/setup/review":
		return "Step 4 of 4 · Review permissions"
	default:
		return ""
	}
}

type providerControl struct {
	version      string
	listenerHost string
	mu           sync.Mutex
	dir          string
	state        providerState
	credentials  *providerCredentials
	draft        *providerDraft
	expired      *expiredConnection
	running      bool
	attempt      *backupAttempt
	fatal        error
	ctx          context.Context
	cancel       context.CancelFunc
	jobs         sync.WaitGroup
	// Same-package tests replace external services while the normal provider
	// orchestration and production guest calls remain on the exercised path.
	syntheticHomeRun struct {
		resources      func(context.Context) error
		identity       func(context.Context) error
		registerPhotos func(context.Context, household.Clients) (household.Clients, error)
		pinPhotos      func(context.Context) error
		afterAccess    func(context.Context) error
		afterPhotos    func(context.Context) error
	}
	// Synthetic tests replace only the external HTTPS readiness probe after
	// the production guest connection has run.
	syntheticPhotosTLS func(context.Context) error
}

func readPrivateJSON(dir, filename string, dst any) error {
	path := filepath.Join(dir, filename)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 1<<20 {
		return fmt.Errorf("unexpected mode or size of %s", filename)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func openProvider(dir string) (*providerControl, error) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &providerControl{dir: dir, ctx: ctx, cancel: cancel}
	if err := readPrivateJSON(dir, providerStateFile, &p.state); err != nil {
		cancel()
		return nil, err
	}
	if err := readPrivateJSON(dir, providerSecretsFile, &p.credentials); err != nil {
		cancel()
		return nil, err
	}
	if p.credentials != nil && p.state.EnrollmentPending {
		p.state.EnrollmentPending = false
		p.state.PendingSite = nil
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	if p.state.HomePreparation != nil && p.state.HomePreparation.Status == "running" {
		p.state.HomePreparation.Status = "interrupted"
		p.state.HomePreparation.Detail = "Oikela restarted during preparation. Resume the reviewed operation."
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	if p.state.HomeProtection != nil && p.state.HomeProtection.Status == "running" {
		p.state.HomeProtection.Status = "interrupted"
		p.state.HomeProtection.Detail = "Oikela restarted during the backup. It will check the recorded operation before retrying."
		p.state.HomeProtection.NextAt = time.Now().UTC()
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	if p.state.HomePhotos != nil && p.state.HomePhotos.Status == "running" {
		p.state.HomePhotos.Status = "interrupted"
		p.state.HomePhotos.Detail = "Oikela restarted during Photos setup. Resume the saved stage."
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	if p.state.HomeRemote != nil && p.state.HomeRemote.Status == "running" {
		p.state.HomeRemote.Status = "interrupted"
		p.state.HomeRemote.Detail = "Oikela restarted while changing private access. Resume the recorded connection."
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	if p.state.Job != nil && p.state.Job.Status == "running" {
		p.state.Job.Status = "interrupted"
		p.state.Job.Detail = "Controller restarted. Reconcile the last provider task before any new request."
		if err := p.save(); err != nil {
			cancel()
			return nil, err
		}
	}
	return p, nil
}

func (p *providerControl) save() error {
	b, err := json.Marshal(p.state)
	if err == nil {
		err = atomicWrite(filepath.Join(p.dir, providerStateFile), b)
	}
	if err != nil {
		p.fatal = fmt.Errorf("provider operation state could not be saved; reopen the controller and reconcile")
		return p.fatal
	}
	return nil
}

func (p *providerControl) view(message string, form url.Values) providerView {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.expireConnection(time.Now())
	if message == "" && p.state.EnrollmentPending {
		message = p.state.EnrollmentError
	}
	view := providerView{SaveFailed: p.fatal != nil, Error: message, State: p.state, Defaults: form, CanCheckSite: p.canCheckSite()}
	if p.state.EnrollmentPending {
		view.Recovery, _ = p.recoveryPlan()
	}
	view.State.Enrollment = append([]string(nil), p.state.Enrollment...)
	if p.state.Job != nil {
		job := *p.state.Job
		view.State.Job = &job
	}
	if p.state.HomeDNS != nil {
		operation := *p.state.HomeDNS
		view.State.HomeDNS = &operation
	}
	if p.state.HomePreparation != nil {
		operation := *p.state.HomePreparation
		view.State.HomePreparation = &operation
	}
	if p.state.HomeProtection != nil {
		protection := *p.state.HomeProtection
		view.State.HomeProtection = &protection
	}
	if p.state.HomePhotos != nil {
		operation := *p.state.HomePhotos
		view.State.HomePhotos = &operation
	}
	if p.state.HomeRemote != nil {
		operation := *p.state.HomeRemote
		view.State.HomeRemote = &operation
	}
	if p.state.HomeBackup != nil {
		operation := *p.state.HomeBackup
		view.State.HomeBackup = &operation
	}
	if len(form) == 0 || (p.draft == nil && p.credentials == nil && form.Get("draft") != "") {
		view.Defaults = nil
		var previous proxmox.EnrollmentPreferences
		if err := readPrivateJSON(p.dir, "storage-preferences.json", &previous); err == nil && previous.Origin != "" {
			view.Defaults = url.Values{"origin": {previous.Origin}}
		}
		var saved setupConnectionChoices
		if p.credentials == nil && readPrivateJSON(p.dir, setupChoicesFile, &saved) == nil && saved.Target.Origin != "" {
			view.Defaults = url.Values{"origin": {saved.Target.Origin}, "method": {saved.Method},
				"node": {saved.Target.Node},
				"zone": {saved.Target.Zone}, "bridge": {saved.Target.Bridge}, "disk_storage": {saved.Target.DiskStorage}}
			// Even the collapsed existing-credential fields participate in HTML form validation.
			if saved.Target.VMID >= 100 && saved.Target.VMID <= 999999999 {
				view.Defaults.Set("vmid", strconv.Itoa(saved.Target.VMID))
			}
		}
	}
	if p.credentials != nil {
		target := p.credentials.Target
		view.Target = &target
		_, segment, err := p.managedPlacement(target)
		view.ManagedPlacement = err == nil && segment.Zone == target.Zone && segment.VNet == target.Bridge
		view.Network = workloadNetworkHints(p.dir, target, p.credentials.Network)
		view.WorkloadName = "oikela-validation-" + strconv.Itoa(target.VMID)
		view.RequiresReadiness = p.credentials.RequireSiteReadiness || view.State.SiteReadiness.matches(target)
		if len(form) == 0 && p.state.Job == nil {
			var defaults operatorDefaults
			if err := readPrivateJSON(p.dir, operatorDefaultsFile, &defaults); err == nil && defaults.Username != "" {
				if view.Defaults == nil {
					view.Defaults = url.Values{}
				}
				view.Defaults.Set("operator", defaults.Username)
				view.Defaults.Set("public_key", defaults.PublicKey)
			}
		}
	}
	if p.draft != nil {
		view.Draft = &providerDraft{ID: p.draft.ID, Target: p.draft.Target, Stores: p.draft.Stores, ISOs: p.draft.ISOs, Create: p.draft.Create, Nodes: p.draft.Nodes, Disks: p.draft.Disks, Networks: p.draft.Networks, SuggestedID: p.draft.SuggestedID, ObservedNetwork: p.draft.ObservedNetwork, Preferences: p.draft.Preferences, ManagedPreview: p.draft.ManagedPreview, ManagedHostPhase: p.draft.ManagedHostPhase, ManagedOperation: p.draft.ManagedOperation}
	}
	return view
}

func providerTokenID(token string) (string, string) {
	id, _, _ := strings.Cut(token, "=")
	user, _, _ := strings.Cut(id, "!")
	return id, user
}

func (d *providerDraft) CanChangeServer() bool {
	return d != nil && d.ID != "" && !d.UnsettledManagedTrial()
}

func (d *providerDraft) UnsettledManagedTrial() bool {
	return d != nil && d.ManagedHostPhase != "" && d.ManagedHostPhase != "not-started" && d.ManagedHostPhase != "rolled-back"
}

func (p *providerControl) discover(ctx context.Context, form url.Values) error {
	if p.credentials != nil || p.state.EnrollmentPending {
		return fmt.Errorf("an enrollment is already recorded; reconcile it before creating identities")
	}
	if p.draft != nil {
		return fmt.Errorf("A server is already connected. Review it before choosing another server.")
	}
	p.expired = nil
	origin, err := proxmox.EnrollmentOrigin(form.Get("origin"))
	if err != nil {
		return err
	}
	vmid, _ := strconv.Atoi(form.Get("vmid"))
	target := proxmox.EnrollmentTarget{
		Origin: origin,
		Node:   strings.TrimSpace(form.Get("node")), VMID: vmid,
		Zone: strings.TrimSpace(form.Get("zone")), Bridge: strings.TrimSpace(form.Get("bridge")),
		DiskStorage: strings.TrimSpace(form.Get("disk_storage")),
	}
	draft := &providerDraft{Target: target}
	var previous proxmox.EnrollmentPreferences
	if err := readPrivateJSON(p.dir, "storage-preferences.json", &previous); err == nil && previous.Origin == origin {
		draft.Preferences = previous.EnrollmentTarget
		draft.providerCA, err = proxmox.PublicProviderCA(previous.ProviderCA)
		if err != nil {
			return err
		}
	}
	var saved setupConnectionChoices
	if readPrivateJSON(p.dir, setupChoicesFile, &saved) == nil && saved.Target.Origin == origin {
		draft.Preferences = saved.Target
	}
	switch form.Get("method") {
	case "create":
		draft.Create = true
		if token := strings.TrimSpace(form.Get("bootstrap_token")); token != "" {
			draft.admin, err = proxmox.NewReader(target.Origin, token, draft.providerCA)
		} else {
			draft.admin, err = proxmox.OpenEnrollmentSessionWithCA(ctx, target.Origin, form.Get("bootstrap_user"), form.Get("bootstrap_password"), draft.providerCA)
		}
	case "existing":
		draft.audit, draft.workload = strings.TrimSpace(form.Get("audit")), strings.TrimSpace(form.Get("workload"))
		_, auditUser := providerTokenID(draft.audit)
		_, workloadUser := providerTokenID(draft.workload)
		if auditUser == workloadUser {
			return fmt.Errorf("provide tokens for two distinct Proxmox users")
		}
		draft.admin, err = proxmox.NewReader(target.Origin, draft.audit, draft.providerCA)
	default:
		return fmt.Errorf("select an enrollment method")
	}
	if err != nil {
		return err
	}
	if target.Node != "" && !draft.Create {
		if err := target.Validate(); err != nil {
			return err
		}
		stores, err := draft.admin.NodeStorage(ctx, target.Node)
		if err != nil {
			return err
		}
		choices := proxmox.RecommendStorage(stores)
		if err := choices.CheckSetup(target.DiskStorage, ""); err != nil {
			return err
		}
		draft.Stores, draft.ISOs = choices.Images, choices.ISOs
		draft.ObservedNetwork = readWorkloadNetwork(ctx, draft.admin, target)
	} else {
		draft.Target.Node = ""
		draft.Nodes, err = draft.admin.OnlineNodes(ctx)
		if err != nil {
			return err
		}
		if len(draft.Nodes) == 0 {
			return fmt.Errorf("Proxmox has no online hosts visible to this credential")
		}
		if len(draft.Nodes) == 1 {
			if err := loadProviderNode(ctx, draft, draft.Nodes[0]); err != nil {
				return err
			}
		}
	}
	draft.ID, err = secret()
	if err != nil {
		return err
	}
	if err := p.saveDiscoveredChoices(draft); err != nil {
		return err
	}
	draft.expires = time.Now().Add(hardwareAuthorizationLifetime)
	p.draft = draft
	time.AfterFunc(hardwareAuthorizationLifetime, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.expireConnection(time.Now())
	})
	return nil
}

func loadProviderNode(ctx context.Context, draft *providerDraft, node string) error {
	if draft.UnsettledManagedTrial() {
		return fmt.Errorf("remove the unsettled managed network trial before choosing another computer")
	}
	found := false
	for _, allowed := range draft.Nodes {
		found = found || allowed == node
	}
	if !found {
		return fmt.Errorf("choose one of the available Proxmox hosts")
	}
	stores, err := draft.admin.NodeStorage(ctx, node)
	if err != nil {
		return err
	}
	choices := proxmox.RecommendStorage(stores)
	if err := choices.CheckSetup("", ""); err != nil {
		return err
	}
	disks := choices.Disks
	networks, err := draft.admin.GuestNetworks(ctx, node)
	if err != nil {
		return err
	}
	if len(networks) == 0 {
		return fmt.Errorf("this host has no eligible guest networks")
	}
	id, err := draft.admin.NextVMID(ctx)
	if err != nil {
		return err
	}
	draft.Target.Node = node
	draft.Target.DiskStorage, draft.Target.ImageStorage, draft.Target.Bridge, draft.Target.Zone = "", "", "", ""
	draft.Disks, draft.Networks, draft.SuggestedID = disks, networks, id
	draft.Stores, draft.ISOs = nil, nil
	draft.ObservedNetwork = proxmox.NetworkDetails{}
	draft.ManagedPreview = nil
	draft.ManagedHostPhase, draft.ManagedOperation = "", ""
	return nil
}

func (p *providerControl) previewManagedNetwork(ctx context.Context, form url.Values) error {
	draft := p.draft
	if draft == nil || !equal(draft.ID, form.Get("draft")) || draft.Target.Node == "" || draft.Target.DiskStorage != "" {
		return fmt.Errorf("reconnect to your hardware and choose a computer before reviewing a managed network")
	}
	if draft.UnsettledManagedTrial() {
		return fmt.Errorf("remove the unsettled managed network trial before previewing another range")
	}
	prefix, err := netip.ParsePrefix(strings.TrimSpace(form.Get("delegated_network")))
	if err != nil {
		return fmt.Errorf("enter the reserved private IPv4 network in CIDR notation")
	}
	id := sha256.Sum256([]byte(draft.ID))
	operation := fmt.Sprintf("%x", id[:12])
	phase := ""
	var connection proxmox.ManagedHostConnection
	if err := readPrivateJSON(p.dir, managedHostConnectionFile, &connection); err != nil {
		return fmt.Errorf("the enrolled managed network connection requires recovery")
	}
	if connection.Origin != "" && connection.Intent.Node == draft.Target.Node && connection.Intent.Allocation == prefix {
		probe, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		result, err := connection.Request(probe, "status")
		if err != nil {
			return err
		}
		phase = result.Phase
		operation = connection.Intent.Operation
		if result.Plan != (proxmox.ManagedSegment{}) {
			draft.ManagedHostPhase, draft.ManagedOperation = phase, operation
			draft.ManagedPreview = &result.Plan
			return nil
		}
	}
	preview, err := draft.admin.ReviewManagedSegment(ctx, draft.Target.Node, operation, prefix)
	if err != nil {
		return err
	}
	draft.ManagedPreview = &preview
	draft.ManagedHostPhase = phase
	if phase == "" {
		draft.ManagedOperation = ""
	} else {
		draft.ManagedOperation = operation
	}
	return nil
}

func (p *providerControl) cancelManagedNetwork(ctx context.Context, form url.Values) error {
	draft := p.draft
	if p.running || p.state.Job != nil || draft == nil || !equal(draft.ID, form.Get("draft")) ||
		draft.Target.DiskStorage != "" || draft.ManagedPreview == nil {
		return fmt.Errorf("review the current dedicated network before removing it")
	}
	var connection proxmox.ManagedHostConnection
	if err := readPrivateJSON(p.dir, managedHostConnectionFile, &connection); err != nil {
		return fmt.Errorf("the enrolled managed network connection requires recovery")
	}
	intent := connection.Intent
	expected, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	if connection.Origin == "" || intent.Node != draft.Target.Node || err != nil ||
		expected != *draft.ManagedPreview || !equal(intent.Operation, draft.ManagedOperation) ||
		!equal(intent.Operation, form.Get("operation")) {
		return fmt.Errorf("the enrolled host operation differs from the reviewed network")
	}
	result, err := connection.Request(ctx, "cancel")
	if err != nil {
		return err
	}
	draft.ManagedHostPhase = result.Phase
	return nil
}

func (p *providerControl) selectProviderSite(ctx context.Context, form url.Values) error {
	draft := p.draft
	if draft == nil || !equal(draft.ID, form.Get("draft")) {
		return fmt.Errorf("Your temporary hardware authorization expired. Reconnect to review your saved choices against the current hardware.")
	}
	if draft.UnsettledManagedTrial() {
		return fmt.Errorf("remove the unsettled managed network trial before choosing an ordinary network")
	}
	target := draft.Target
	target.DiskStorage = form.Get("disk_storage")
	target.ImageStorage, target.ISOStorage = "", ""
	target.VMID, _ = strconv.Atoi(form.Get("vmid"))
	diskOK := proxmox.HasStorage(draft.Disks, target.DiskStorage)
	networkOK := false
	if form.Get("network_choice") == "managed" {
		connection, segment, err := p.managedPlacement(target)
		if err != nil || draft.ManagedPreview == nil || *draft.ManagedPreview != segment ||
			draft.ManagedHostPhase != "not-started" || draft.ManagedOperation != connection.Intent.Operation ||
			form.Get("reservation_reviewed") != "yes" {
			return fmt.Errorf("review the enrolled dedicated network and confirm its reservation")
		}
		target.Zone, target.Bridge, networkOK = segment.Zone, segment.VNet, true
	}
	for _, network := range draft.Networks {
		if network.Zone+"/"+network.Bridge == form.Get("network_choice") {
			target.Zone, target.Bridge = network.Zone, network.Bridge
			networkOK = true
		}
	}
	if !diskOK || !networkOK {
		return fmt.Errorf("choose an available VM disk location and network")
	}
	if err := target.Validate(); err != nil {
		return err
	}
	if err := draft.admin.CheckVacantVM(ctx, target.VMID); err != nil {
		return err
	}
	stores, err := draft.admin.NodeStorage(ctx, target.Node)
	if err != nil {
		return err
	}
	choices := proxmox.RecommendStorage(stores)
	if err := choices.CheckSetup(target.DiskStorage, ""); err != nil {
		return err
	}
	draft.Stores, draft.ISOs = choices.Images, choices.ISOs
	draft.ObservedNetwork = readWorkloadNetwork(ctx, draft.admin, target)
	if err := p.saveConnectionChoices(&providerDraft{Target: target, Create: draft.Create}); err != nil {
		return err
	}
	draft.Target = target
	return nil
}

func (p *providerControl) selectStaging(form url.Values) error {
	draft := p.draft
	if draft == nil || !equal(draft.ID, form.Get("draft")) {
		return fmt.Errorf("Your temporary hardware authorization expired. Reconnect to review your saved choices.")
	}
	image, iso := form.Get("image_storage"), form.Get("iso_storage")
	if !proxmox.HasStorage(draft.Stores, image) {
		return fmt.Errorf("select an eligible location for installer images")
	}
	if iso != "" && !proxmox.HasStorage(draft.ISOs, iso) {
		return fmt.Errorf("select an eligible ISO location or choose later")
	}
	target := draft.Target
	target.ImageStorage, target.ISOStorage = image, iso
	if err := p.saveConnectionChoices(&providerDraft{Target: target, Create: draft.Create}); err != nil {
		return err
	}
	draft.Target = target
	return nil
}

func (p *providerControl) enroll(ctx context.Context, form url.Values) error {
	draft := p.draft
	if draft == nil || !equal(draft.ID, form.Get("draft")) || draft.Target.ImageStorage == "" || draft.Target.ImageStorage != form.Get("image_storage") || draft.Target.ISOStorage != form.Get("iso_storage") {
		return fmt.Errorf("review a staging datastore before enrolling")
	}
	if !equal(draft.ReviewScope(), form.Get("reviewed_scope")) {
		return fmt.Errorf("the connection plan changed. Review the current permissions before approving")
	}
	target := draft.Target
	if err := draft.admin.CheckVacantVM(ctx, target.VMID); err != nil {
		return fmt.Errorf("cannot confirm the VM ID is free before enrollment: %w", err)
	}
	stores, err := draft.admin.NodeStorage(ctx, target.Node)
	if err != nil {
		return err
	}
	choices := proxmox.RecommendStorage(stores)
	if err := choices.CheckSetup(target.DiskStorage, target.ImageStorage); err != nil {
		return err
	}
	if target.ISOStorage != "" && !proxmox.HasStorage(choices.ISOs, target.ISOStorage) {
		return fmt.Errorf("the ISO location is no longer available. Choose another location or choose later")
	}
	network := workloadNetworkHints(p.dir, target, readWorkloadNetwork(ctx, draft.admin, target))
	credentials := &providerCredentials{Target: target, Network: network, Audit: draft.audit, Workload: draft.workload, ProviderCA: draft.providerCA}
	if err := credentials.generateGuestKey(ctx, p.dir); err != nil {
		return err
	}
	if draft.Create {
		if err := draft.admin.VerifyEnrollmentAuthority(ctx, target); err != nil {
			return err
		}
		p.draft = nil
		p.state.EnrollmentPending = true
		p.state.PendingSite = &proxmox.EnrollmentPreferences{EnrollmentTarget: target, ProviderCA: draft.providerCA}
		p.state.Enrollment = []string{"Approved Proxmox identity enrollment for " + target.Node,
			"Planned users oikela-audit-" + draft.ID[:12] + "@pve and oikela-work-" + draft.ID[:12] + "@pve"}

		if err := p.save(); err != nil {
			return err
		}
		journal := func(detail string) error {
			p.state.Enrollment = append(p.state.Enrollment, detail)
			return p.save()
		}
		credentials.Audit, err = draft.admin.CreateIdentity(ctx, "audit-"+draft.ID[:12], target.AuditGrants(), journal)
		if err == nil {
			credentials.Workload, err = draft.admin.CreateIdentity(ctx, "work-"+draft.ID[:12], target.ManagementGrants(), journal)
		}
		if err != nil {
			return fmt.Errorf("enrollment interrupted; check the recorded identities and grants: %w", err)
		}
	}
	return p.completeEnrollment(ctx, credentials)
}

func (p *providerControl) completeEnrollment(ctx context.Context, credentials *providerCredentials) error {
	target := credentials.Target
	credentials.RequireSiteReadiness = true
	_, workload, err := credentials.clients(ctx)
	if err != nil {
		return err
	}
	visible, err := workload.NodeStorage(ctx, target.Node)
	if err != nil {
		return err
	}
	if err := proxmox.RecommendStorage(visible).CheckSetup(target.DiskStorage, target.ImageStorage); err != nil {
		return err
	}
	data, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(p.dir, providerSecretsFile), data); err != nil {
		return err
	}
	p.draft = nil
	p.credentials = credentials
	p.state.EnrollmentPending = false
	p.state.PendingSite = nil
	p.state.EnrollmentError = ""
	p.state.Enrollment = append(p.state.Enrollment, "Verified both identities and selected "+target.ImageStorage)
	return p.save()
}

func (c *providerCredentials) clients(ctx context.Context) (audit, workload *proxmox.Reader, err error) {
	audit, err = proxmox.NewReader(c.Target.Origin, c.Audit, c.ProviderCA)
	if err != nil {
		return
	}
	workload, err = proxmox.NewReader(c.Target.Origin, c.Workload, c.ProviderCA)
	if err != nil {
		return
	}
	if err = audit.VerifyGrants(ctx, c.Target.AuditGrants()); err != nil {
		return nil, nil, fmt.Errorf("read-only identity: %w", err)
	}
	if err = workload.VerifyGrants(ctx, c.Target.ManagementGrants()); err != nil {
		return nil, nil, fmt.Errorf("workload identity: %w", err)
	}
	return
}

func (c *providerCredentials) generateGuestKey(ctx context.Context, directory string) error {
	temporary, err := os.MkdirTemp(directory, ".guest-key-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	key := filepath.Join(temporary, "id")
	create := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "oikela-controller", "-f", key)
	if err := create.Run(); err != nil {
		return fmt.Errorf("could not generate the controller guest key; install OpenSSH client tools on the controller")
	}
	c.GuestKey, err = os.ReadFile(key)
	if err != nil {
		return err
	}
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		return err
	}
	fields := strings.Fields(string(public))
	if len(fields) < 2 || fields[0] != "ssh-ed25519" {
		return fmt.Errorf("unexpected controller public key format")
	}
	c.GuestPublicKey = strings.Join(fields[:2], " ")
	return nil
}

func (p *providerControl) reviewVM(ctx context.Context, form url.Values, environmentVerification bool) error {
	return p.reviewVMMode(ctx, form, environmentVerification, false)
}

func (p *providerControl) reviewVMMode(ctx context.Context, form url.Values, environmentVerification, managed bool) error {
	if p.credentials == nil || p.state.Job != nil {
		return fmt.Errorf("onboard a provider and reconcile any previous job before reviewing a VM")
	}
	target := p.credentials.Target
	network := workloadNetworkHints(p.dir, target, p.credentials.Network)
	site := p.state.SiteReadiness
	if environmentVerification {
		// The household authorizes the operation, while the controller's existing
		// dedicated guest identity authenticates the verification environment.
		// This path accepts no owner-supplied SSH credentials or workload overrides.
		form = url.Values{"operator": {"oikela"}, "public_key": {p.credentials.GuestPublicKey}}
	}
	var operation string
	if managed {
		connection, segment, err := p.managedPlacement(target)
		if err != nil || segment.Zone != target.Zone || segment.VNet != target.Bridge {
			return fmt.Errorf("connect hardware using the reviewed dedicated network before preparing its trial")
		}
		result, err := connection.Request(ctx, "status")
		if err != nil || result.Phase != "not-started" {
			return fmt.Errorf("the managed host could not confirm a fresh trial enrollment")
		}
		operation, site = connection.Intent.Operation, nil
		form.Set("network", segment.Subnet.String())
		form.Set("gateway", segment.Gateway.String())
		form.Set("address", segment.Household.String())
		form.Set("allocation_confirmed", "yes")
		network = proxmox.NetworkDetails{}
	} else if environmentVerification || p.credentials.RequireSiteReadiness || site != nil {
		if !site.matches(target) || !site.Ready {
			return fmt.Errorf("complete the guided network check before reviewing a test workload")
		}
		// Use the exact assignment from Connect. The advanced workload form
		// cannot replace a reservation confirmed through guided setup.
		form = url.Values{"name": {form.Get("name")}, "network": {site.Input.Subnet}, "gateway": {site.Input.Gateway},
			"address": {site.reservation()}, "allocation_confirmed": {"yes"}, "operator": {form.Get("operator")},
			"public_key": {form.Get("public_key")}}
	}
	inputs, err := workloadAddressInputs(target, network, form)
	if err != nil {
		return err
	}
	operator := strings.TrimSpace(form.Get("operator"))
	if !proxmox.NonRootOperator(operator) {
		return fmt.Errorf("enter a non-root operator username")
	}
	key, err := proxmox.OperatorPublicKey(form.Get("public_key"))
	if err != nil {
		return err
	}
	audit, _, err := p.credentials.clients(ctx)
	if err != nil {
		return err
	}
	id, err := secret()
	if err != nil {
		return err
	}
	if operation == "" {
		operation = id[:24]
	}
	image, digest, err := proxmox.ResolveDebianVM(ctx)
	if err != nil {
		return err
	}
	used, err := audit.VMAllocations(ctx, target.VMID)
	if err != nil {
		return err
	}
	address, err := proxmox.SelectStaticIPv4(inputs.Network, inputs.Gateway, inputs.Requested, inputs.Reservations, used)
	if err != nil {
		return err
	}
	request := proxmox.WorkloadPlan{
		Origin: target.Origin, Node: target.Node, Kind: "qemu", ImageURL: image, ImageChecksum: digest,
		ImageStorage: target.ImageStorage, VMID: target.VMID, Name: inputs.Name,
		Storage: target.DiskStorage, Zone: target.Zone, Bridge: target.Bridge,
		Address: address, Gateway: inputs.Gateway,
		Operator: operator, PublicKey: key,
		ManagementKey: p.credentials.GuestPublicKey,
		OperationID:   operation, Boot: true,
	}
	if environmentVerification {
		// The primary key already identifies the controller on this resource.
		request.ManagementKey = ""
	}
	review, err := request.Review()
	if err != nil {
		return err
	}
	p.state.Job = &providerJob{Review: review, Status: "review", Updated: time.Now().UTC(),
		SiteCheck: site, EnvironmentVerification: environmentVerification, ManagedTrial: managed}
	return p.save()
}

var errGuestSelectionChanged = errors.New("The computer or connection no longer matches this review. No new change was started. Check the selected computer and review the details again.")

// Check the saved operation against the current enrollment under the
// controller lock. The provider still needs live scope and vacancy checks.
func (p *providerControl) reviewedGuest(form url.Values) bool {
	job, c := p.state.Job, p.credentials
	if job == nil || c == nil || len(form["digest"]) != 1 || !equal(job.Review.Digest, form.Get("digest")) {
		return false
	}
	plan, target := job.Review.Plan, c.Target
	review, err := plan.Review()
	if err != nil || review.Digest != job.Review.Digest || review.ImageVolume != job.Review.ImageVolume ||
		plan.Origin != target.Origin || plan.Node != target.Node || plan.VMID != target.VMID ||
		plan.Storage != target.DiskStorage || plan.ImageStorage != target.ImageStorage ||
		plan.Zone != target.Zone || plan.Bridge != target.Bridge || c.GuestPublicKey == "" {
		return false
	}
	if job.EnvironmentVerification {
		return plan.PublicKey == c.GuestPublicKey && plan.ManagementKey == ""
	}
	return plan.ManagementKey == c.GuestPublicKey
}

func (p *providerControl) runVM(form url.Values) error {
	job := p.state.Job
	if job == nil || job.Status != "review" || p.running || !p.reviewedGuest(form) {
		return errGuestSelectionChanged
	}
	site, current := job.SiteCheck, p.state.SiteReadiness
	if site != nil {
		if job.ManagedTrial || !site.matches(p.credentials.Target) || !site.confirmsJob(job.Review.Plan) ||
			!current.matches(p.credentials.Target) || !current.confirmsJob(job.Review.Plan) ||
			site.Checked != current.Checked || site.Firewall != current.Firewall || site.Input != current.Input {
			return errGuestSelectionChanged
		}
	} else if !job.ManagedTrial && (job.EnvironmentVerification || p.credentials.RequireSiteReadiness || current != nil) {
		return errGuestSelectionChanged
	}
	job.Status = "running"
	job.Phase = "checking-provider"
	job.StorageAttention = ""
	job.Updated = time.Now().UTC()
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	review := job.Review
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Minute)
		defer cancel()
		err := p.executeVMMode(ctx, review, site, job.ManagedTrial)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		job.Status = "ready"
		job.Detail = "Trusted guest identity, Cloud-Init, static network and controller SSH verified."
		if job.ManagedTrial {
			job.Status, job.Detail = "awaiting-household", "Controller access passed. The host will remove the trial unless access from a household device is verified."
		}
		if err != nil {
			job.interrupt(err)
		}
		job.Updated = time.Now().UTC()
		_ = p.save()
	}()
	return nil
}

func (p *providerControl) executeVMMode(ctx context.Context, review proxmox.WorkloadReview, site *siteReadiness, managed bool) error {
	if err := p.credentials.recheckSite(ctx, site, false); err != nil {
		return err
	}
	var connection proxmox.ManagedHostConnection
	var activation proxmox.ManagedHostResult
	if managed {
		var err error
		connection, err = p.managedJobConnection(review.Plan)
		if err != nil {
			return err
		}
	}
	audit, workload, err := p.credentials.clients(ctx)
	if err != nil {
		return err
	}
	if err := audit.CheckVMAllocation(ctx, review.Plan); err != nil {
		return err
	}
	if err := workload.RunNativeVM(ctx, review.Plan, review.Digest, p.dir, func(phase, task, key string) error {
		if phase == "creating" {
			if err := p.credentials.recheckSite(ctx, site, true); err != nil {
				return err
			}
			if err := workload.CheckVacantVM(ctx, review.Plan.VMID); err != nil {
				return err
			}
			if err := audit.CheckVMAllocation(ctx, review.Plan); err != nil {
				return err
			}
			if managed {
				if err := p.progress("activating-managed-network", "", ""); err != nil {
					return err
				}
				var err error
				activation, err = connection.Request(ctx, "apply")
				if err != nil || activation.Phase != "awaiting-access" {
					return fmt.Errorf("the host did not confirm a managed trial network: %v", err)
				}
			}
		}
		return p.progress(phase, task, key)
	}); err != nil {
		return err
	}
	p.mu.Lock()
	hostKey := p.state.Job.HostKey
	p.mu.Unlock()
	if err := p.verifyGuest(ctx, review.Plan, hostKey); err != nil {
		return err
	}
	if managed {
		return p.startManagedAccess(ctx, review.Plan, hostKey, activation)
	}
	return nil
}

func (p *providerControl) progress(phase, task, key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	job := p.state.Job
	job.Phase = phase
	if task != "" {
		job.Task = task
	}
	if key != "" {
		job.HostKey = key
	}
	job.Updated = time.Now().UTC()
	return p.save()
}

func (p *providerControl) guestSSH(plan proxmox.WorkloadPlan, publicKey string) ([]string, func(), error) {
	ip, err := netip.ParsePrefix(plan.Address)
	if err != nil || publicKey == "" || strings.ContainsAny(publicKey, "\r\n") {
		return nil, nil, fmt.Errorf("no trusted guest address or SSH host key")
	}
	var connection proxmox.ManagedHostConnection
	if err := readPrivateJSON(p.dir, managedHostConnectionFile, &connection); err != nil {
		return nil, nil, fmt.Errorf("the managed host connection requires recovery")
	}
	var proxy []string
	if connection.Origin != "" && connection.Intent.Operation == plan.OperationID {
		intent := connection.Intent
		segment, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
		if err != nil || intent.Node != plan.Node || intent.VMID != plan.VMID || segment.VNet != plan.Bridge || segment.Zone != plan.Zone ||
			ip != netip.PrefixFrom(segment.Household, segment.Subnet.Bits()) || plan.Gateway != segment.Gateway.String() {
			return nil, nil, fmt.Errorf("the workload does not match its enrolled managed network")
		}
		executable, err := os.Executable()
		if err != nil {
			return nil, nil, err
		}
		quote := func(value string) string {
			value = strings.ReplaceAll(value, "%", "%%")
			return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
		}
		proxy = []string{"-o", "ProxyCommand=" + quote(executable) + " resident --state " + quote(p.dir) + " managed-workload-ssh"}
	}
	dir, err := os.MkdirTemp(p.dir, ".verify-guest-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	knownHosts := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(knownHosts, []byte(ip.Addr().String()+" "+publicKey+"\n"), 0600); err != nil {
		cleanup()
		return nil, nil, err
	}
	identity := filepath.Join(dir, "id")
	if err := os.WriteFile(identity, p.credentials.GuestKey, 0600); err != nil {
		cleanup()
		return nil, nil, err
	}
	args := []string{"-F", "/dev/null", "-T", "-i", identity,
		"-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none", "-o", "BatchMode=yes",
		"-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "ConnectTimeout=5",
		"-o", "StrictHostKeyChecking=yes", "-o", "HostKeyAlgorithms=ssh-ed25519",
		"-o", "GlobalKnownHostsFile=/dev/null", "-o", "UserKnownHostsFile=" + knownHosts}
	args = append(args, proxy...)
	return append(args, "--", plan.Operator+"@"+ip.Addr().String()), cleanup, nil
}

func (p *providerControl) verifyGuest(ctx context.Context, plan proxmox.WorkloadPlan, publicKey string) error {
	args, cleanup, err := p.guestSSH(plan, publicKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := "set -eu; " + proxmox.CloudInitStatus + "; " + ". /etc/os-release; test \"$ID:$VERSION_ID\" = debian:13; " +
		"test \"$(hostname)\" = '" + plan.Name + "'; test \"$(id -un)\" = '" + plan.Operator + "'; " +
		"ip -4 -o addr show scope global | awk '{print $4}' | grep -Fxq '" + plan.Address + "'; " +
		"ip -4 route show default | awk '{print $3}' | grep -Fxq '" + plan.Gateway + "'; " +
		"if ip -4 -o addr show scope global | grep -qw dynamic; then exit 1; fi; sudo -n true"
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for {
		verify := exec.CommandContext(ctx, "ssh", append(args, command)...)
		verify.Env = append(os.Environ(), "LC_ALL=C")
		out, err := verify.Output()
		if err == nil {
			return proxmox.VerifyCloudInit(out)
		}
		diagnostic := ""
		if failure, ok := err.(*exec.ExitError); ok {
			diagnostic = string(failure.Stderr)
		}
		if !strings.Contains(diagnostic, "Connection refused") && !strings.Contains(diagnostic, "Connection timed out") &&
			!strings.Contains(diagnostic, "No route to host") && !strings.Contains(diagnostic, "Connection reset") &&
			!strings.Contains(diagnostic, "Workload SSH connection unavailable") {
			return fmt.Errorf("guest SSH or readiness failed; check the pinned host key, controller key, Cloud-Init and networking")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("guest SSH did not become reachable from the controller")
		case <-time.After(time.Second):
		}
	}
}

func (p *providerControl) reconcileVM(ctx context.Context) error {
	job := p.state.Job
	if p.credentials == nil || job == nil || job.Status != "interrupted" || p.running {
		return fmt.Errorf("no interrupted provider job to inspect")
	}
	_, workload, err := p.credentials.clients(ctx)
	if err != nil {
		return err
	}
	switch {
	case workload.VerifyRunningWorkload(ctx, job.Review.Plan, job.Review.Digest) == nil:
		job.Detail = "The reviewed VM is running. The last recorded phase and task are preserved."
	case workload.VerifyStoppedWorkload(ctx, job.Review.Plan, job.Review.Digest) == nil:
		job.Detail = "The reviewed VM is stopped. Check the provider task before any restart."
	default:
		job.Detail = "The reviewed VM state could not be confirmed. Check the recorded staging volume and provider task."
	}
	return p.save()
}

func (p *providerControl) action(ctx context.Context, form url.Values) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fatal != nil {
		return p.fatal
	}
	if p.ctx.Err() != nil {
		return fmt.Errorf("controller is shutting down")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before changing Proxmox")
	}
	p.expireConnection(time.Now())
	if p.draft == nil && p.credentials == nil && !p.state.EnrollmentPending && form.Get("draft") != "" {
		switch form.Get("action") {
		case "select-node", "select-site", "select-staging", "preview-managed-network", "cancel-managed-network", "edit-storage", "enroll":
			return p.reconnect(form)
		}
	}
	switch form.Get("action") {
	case "check-site":
		return p.checkSite(ctx, form)
	case "change-server":
		if p.running || p.credentials != nil || p.state.EnrollmentPending || !p.draft.CanChangeServer() || !equal(p.draft.ID, form.Get("draft")) {
			return fmt.Errorf("The connection changed or needs attention. Review the current setup before switching servers.")
		}
		p.draft, p.expired = nil, nil
		return nil
	case "discover":
		return p.discover(ctx, form)
	case "select-node":
		if p.draft == nil || !equal(p.draft.ID, form.Get("draft")) {
			return fmt.Errorf("Your temporary hardware authorization expired. Reconnect to review your saved choices against the current hardware.")
		}
		if err := loadProviderNode(ctx, p.draft, form.Get("node")); err != nil {
			return err
		}
		return p.saveDiscoveredChoices(p.draft)
	case "select-site":
		return p.selectProviderSite(ctx, form)
	case "preview-managed-network":
		return p.previewManagedNetwork(ctx, form)
	case "cancel-managed-network":
		return p.cancelManagedNetwork(ctx, form)
	case "select-staging":
		return p.selectStaging(form)
	case "recover-enrollment":
		return p.recoverEnrollment(ctx, form)
	case "edit-storage":
		if p.draft == nil || p.state.EnrollmentPending || !equal(p.draft.ID, form.Get("draft")) {
			return fmt.Errorf("Your temporary hardware authorization expired. Reconnect to review your saved choices against the current hardware.")
		}
		p.draft.Preferences = p.draft.Target
		p.draft.Target.ImageStorage = ""
		return nil
	case "enroll":
		err := p.enroll(ctx, form)
		if err != nil && p.state.EnrollmentPending && p.state.EnrollmentError == "" {
			p.state.EnrollmentError = err.Error()
			if saveErr := p.save(); saveErr != nil {
				return errors.Join(err, saveErr)
			}
		}
		return err
	case "review":
		return p.reviewVM(ctx, form, false)
	case "review-managed-environment":
		return p.reviewVMMode(ctx, nil, true, true)
	case "keep-managed-trial", "check-managed-trial", "remove-managed-trial":
		if !p.reviewedGuest(form) || !p.state.Job.ManagedTrial {
			return errGuestSelectionChanged
		}
		if form.Get("action") == "keep-managed-trial" {
			return p.keepManagedTrial(ctx, form.Get("device_code"))
		}
		return p.reconcileManagedTrial(ctx, form.Get("action") == "remove-managed-trial")
	case "review-environment":
		return p.reviewVM(ctx, nil, true)
	case "apply-environment":
		if p.state.Job == nil || !p.state.Job.EnvironmentVerification {
			return fmt.Errorf("no matching environment preparation plan")
		}
		return p.runVM(form)
	case "apply":
		return p.runVM(form)
	case "retry-before-submission":
		if p.state.Job == nil || !p.state.Job.RetryBeforeSubmission() || !equal(form.Get("digest"), p.state.Job.Review.Digest) {
			return fmt.Errorf("a provider write might have been submitted; reconcile before retrying")
		}
		p.state.Job.Status = "review"
		p.state.Job.Detail = "The previous attempt ended before any provider write. Review the same plan before trying again."
		return p.save()
	case "discard-review":
		if p.state.Job == nil || p.state.Job.Status != "review" || !equal(form.Get("digest"), p.state.Job.Review.Digest) {
			return fmt.Errorf("there is no matching unsubmitted review")
		}
		p.state.Job = nil
		return p.save()
	case "reconcile":
		return p.reconcileVM(ctx)
	default:
		return fmt.Errorf("unknown Proxmox action")
	}
}
