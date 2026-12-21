// Package managedhome contains a synthetic first-home rehearsal. This file is
// deliberately test-only: no Incus, OpenZFS, durable format, or trust grant is
// introduced by the exercise.
package managedhome

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type homeRequest struct {
	Operation string `json:"operation"`
	Home      string `json:"home"`
	Compute   string `json:"compute"`
	Storage   string `json:"storage"`
	CPU       int    `json:"cpu"`
	MemoryGB  int    `json:"memory_gb"`
	SpaceGB   int    `json:"space_gb"`
}

type homeResult struct {
	Status   string `json:"status"`
	Capacity string `json:"capacity"`
	Next     string `json:"next,omitempty"`
}

type observedResource struct {
	Home, Operation, Kind, Target string
	CPU, MemoryGB, SpaceGB        int
}

type fakePair struct {
	compute, storage string
	hostGrant        string
	storageOnline    bool
	cpuFree          int
	memoryFreeGB     int
	spaceFreeGB      int
	resources        map[string]observedResource
	created          map[string]int
	loseAllocation   bool
	wrongReadback    bool
}

func resourceKey(home, kind string) string { return home + "/" + kind }

func (f *fakePair) expected(req homeRequest, kind string) observedResource {
	target := req.Compute
	cpu, memory, space := 0, 0, 0
	if kind == "allocation" {
		target, space = req.Storage, req.SpaceGB
	} else if kind == "workload" {
		cpu, memory = req.CPU, req.MemoryGB
	}
	return observedResource{req.Home, req.Operation, kind, target, cpu, memory, space}
}

func (f *fakePair) observe(req homeRequest, kind string) (observedResource, bool, error) {
	if kind == "allocation" && !f.storageOnline {
		return observedResource{}, false, fmt.Errorf("storage readback unavailable")
	}
	got, ok := f.resources[resourceKey(req.Home, kind)]
	if ok && f.wrongReadback && kind == "workload" {
		got.Target = "different-compute"
	}
	return got, ok, nil
}

// ensure is a fake provider call. An observed resource is accepted only when
// its ownership and target match. A lost reply happens after the allocation
// exists; retry must read it back instead of creating another.
func (f *fakePair) ensure(req homeRequest, kind string) error {
	want := f.expected(req, kind)
	got, exists, err := f.observe(req, kind)
	if err != nil {
		return err
	}
	if exists {
		if got != want {
			return fmt.Errorf("resource ownership or target changed")
		}
		return nil
	}
	if kind == "allocation" {
		if !f.storageOnline || f.spaceFreeGB < req.SpaceGB {
			return fmt.Errorf("storage capacity unavailable")
		}
		f.spaceFreeGB -= req.SpaceGB
	} else if kind == "workload" {
		if f.cpuFree < req.CPU || f.memoryFreeGB < req.MemoryGB {
			return fmt.Errorf("compute capacity unavailable")
		}
		f.cpuFree -= req.CPU
		f.memoryFreeGB -= req.MemoryGB
	}
	key := resourceKey(req.Home, kind)
	f.resources[key] = want
	f.created[key]++
	if kind == "allocation" && f.loseAllocation {
		f.loseAllocation = false
		return fmt.Errorf("allocation reply lost")
	}
	return nil
}

type operation struct {
	Intent homeRequest
	Phase  string
}

type rehearsal struct {
	mu         sync.Mutex
	fabric     *fakePair
	operations map[string]*operation
}

// portable is explicitly a historical household-only projection. A saved
// record does not qualify the currently selected target. The real archive has
// a different contract, called out in the evidence note.
func (r *rehearsal) portable(id string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	op := r.operations[id]
	if op == nil || op.Phase != "ready" {
		return nil, fmt.Errorf("the household is not ready for portable export")
	}
	return json.Marshal(struct {
		Home           string `json:"home"`
		Operation      string `json:"operation"`
		HistoricalOnly bool   `json:"historical_only"`
	}{op.Intent.Home, op.Intent.Operation, true})
}

// currentStatus requires the reviewed selection and fresh provider readback;
// the old journal entry alone cannot make a newly selected host ready.
func (r *rehearsal) currentStatus(intent homeRequest) homeResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	op := r.operations[intent.Operation]
	if op == nil || op.Intent != intent || intent.Compute != r.fabric.compute || intent.Storage != r.fabric.storage {
		return homeResult{Status: "needs-review", Next: "Check the selected hosts and review this home again."}
	}
	if op.Phase != "ready" {
		return homeResult{Status: "needs-attention", Next: "Check the recorded operation before continuing."}
	}
	for _, kind := range []string{"controller", "network", "allocation", "workload"} {
		got, exists, err := r.fabric.observe(intent, kind)
		if err != nil || !exists || got != r.fabric.expected(intent, kind) {
			return homeResult{Status: "needs-attention", Next: "Check the selected host and resource ownership before continuing."}
		}
	}
	return homeResult{Status: "ready"}
}

func nextFor(kind string) string {
	if kind == "allocation" {
		return "Check the separate storage host and allocation ownership, then retry from any device."
	}
	return "Check the selected compute host and resource ownership, then retry from any device."
}

func (r *rehearsal) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost || req.URL.Path != "/homes" {
		http.Error(w, "unsupported request", http.StatusMethodNotAllowed)
		return
	}
	defer req.Body.Close()
	var intent homeRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&intent) != nil || intent.Operation == "" || intent.Home == "" ||
		intent.Compute == "" || intent.Storage == "" || intent.CPU < 1 || intent.MemoryGB < 1 || intent.SpaceGB < 1 {
		http.Error(w, "review the home and capacity request", http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	write := func(code int, result homeResult) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(result)
	}
	if intent.Compute != r.fabric.compute || intent.Storage != r.fabric.storage {
		write(http.StatusConflict, homeResult{Status: "needs-review", Next: "Choose the current compute and storage hosts, then check capacity again."})
		return
	}
	op := r.operations[intent.Operation]
	if op != nil && op.Intent != intent {
		write(http.StatusConflict, homeResult{Status: "needs-review", Next: "The selected target changed. Start a fresh review before creating this home."})
		return
	}
	if !r.fabric.storageOnline {
		write(http.StatusServiceUnavailable, homeResult{Status: "needs-attention", Next: "Check the separate storage host, then retry this home request."})
		return
	}
	if op == nil {
		if r.fabric.cpuFree < intent.CPU || r.fabric.memoryFreeGB < intent.MemoryGB {
			write(http.StatusUnprocessableEntity, homeResult{Status: "needs-review", Next: "Choose a smaller home or make more compute capacity available before continuing."})
			return
		}
		if r.fabric.spaceFreeGB < intent.SpaceGB {
			write(http.StatusUnprocessableEntity, homeResult{Status: "needs-review", Next: "Choose less space or make more separate storage available before continuing."})
			return
		}
		op = &operation{Intent: intent, Phase: "reviewed"}
		r.operations[intent.Operation] = op
	}
	for _, kind := range []string{"controller", "network", "allocation", "workload"} {
		op.Phase = kind
		if err := r.fabric.ensure(intent, kind); err != nil {
			write(http.StatusServiceUnavailable, homeResult{Status: "needs-attention", Capacity: fmt.Sprintf("%d GB requested on separate storage", intent.SpaceGB), Next: nextFor(kind)})
			return
		}
		observed, exists, err := r.fabric.observe(intent, kind)
		if err != nil || !exists || observed != r.fabric.expected(intent, kind) {
			write(http.StatusServiceUnavailable, homeResult{Status: "needs-attention", Next: nextFor(kind) + " The home is not ready yet."})
			return
		}
	}
	op.Phase = "ready"
	write(http.StatusOK, homeResult{Status: "ready", Capacity: fmt.Sprintf("%d CPUs and %d GB memory assigned on compute (%d CPUs and %d GB remain); %d GB assigned on separate storage (%d GB remain)", intent.CPU, intent.MemoryGB, r.fabric.cpuFree, r.fabric.memoryFreeGB, intent.SpaceGB, r.fabric.spaceFreeGB)})
}

func requestHome(t *testing.T, client *http.Client, url string, request homeRequest) (int, homeResult) {
	t.Helper()
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Post(url+"/homes", "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result homeResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, result
}

func TestCoreOnlyHomeCreationAndSecondClientRetry(t *testing.T) {
	fabric := &fakePair{compute: "prepared-compute", storage: "separate-storage", hostGrant: "fixture-host-grant", storageOnline: true,
		cpuFree: 8, memoryFreeGB: 16, spaceFreeGB: 1100, resources: map[string]observedResource{}, created: map[string]int{}, loseAllocation: true}
	other := observedResource{Home: "other-home", Operation: "other-operation", Kind: "workload", Target: fabric.compute}
	fabric.resources[resourceKey(other.Home, other.Kind)] = other
	coordinator := &rehearsal{fabric: fabric, operations: map[string]*operation{}}
	server := httptest.NewServer(coordinator)
	defer server.Close()
	intent := homeRequest{"create-home-1", "first-home", fabric.compute, fabric.storage, 2, 4, 500}
	code, first := requestHome(t, &http.Client{}, server.URL, intent)
	if code != http.StatusServiceUnavailable || first.Status != "needs-attention" || !strings.Contains(first.Next, "retry") {
		t.Fatalf("lost reply falsely completed or lacked a next step: %d %+v", code, first)
	}
	allocation := resourceKey(intent.Home, "allocation")
	if fabric.created[allocation] != 1 || fabric.resources[allocation] != fabric.expected(intent, "allocation") ||
		fabric.spaceFreeGB != 600 || fabric.created[resourceKey(intent.Home, "workload")] != 0 {
		t.Fatal("the interruption did not occur after one matching allocation and before workload creation")
	}
	secondClient := &http.Client{}
	fabric.storageOnline = false
	if code, halted := requestHome(t, secondClient, server.URL, intent); code != http.StatusServiceUnavailable || halted.Status == "ready" ||
		fabric.created[allocation] != 1 || fabric.resources[allocation] != fabric.expected(intent, "allocation") ||
		fabric.spaceFreeGB != 600 || fabric.created[resourceKey(intent.Home, "workload")] != 0 {
		t.Fatalf("unavailable storage let a partial home advance: %d %+v", code, halted)
	}
	fabric.storageOnline = true
	code, retry := requestHome(t, secondClient, server.URL, intent)
	if code != http.StatusOK || retry.Status != "ready" || retry.Capacity != "2 CPUs and 4 GB memory assigned on compute (6 CPUs and 12 GB remain); 500 GB assigned on separate storage (600 GB remain)" {
		t.Fatalf("second client did not confirm the core home: %d %+v", code, retry)
	}
	for _, kind := range []string{"controller", "network", "allocation", "workload"} {
		key := resourceKey(intent.Home, kind)
		if fabric.created[key] != 1 || fabric.resources[key] != fabric.expected(intent, kind) {
			t.Fatalf("resource %s was duplicated or not verified", kind)
		}
	}
	if fabric.resources[resourceKey(other.Home, other.Kind)] != other || fabric.spaceFreeGB != 600 || fabric.cpuFree != 6 || fabric.memoryFreeGB != 12 {
		t.Fatal("retry modified another home or consumed space twice")
	}
	portable, err := coordinator.portable(intent.Operation)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if json.Unmarshal(portable, &fields) != nil || len(fields) != 3 ||
		fields["home"] != intent.Home || fields["operation"] != intent.Operation || fields["historical_only"] != true ||
		strings.Contains(string(portable), fabric.hostGrant) || strings.Contains(string(portable), intent.Compute) {
		t.Fatal("synthetic portable projection contained host authority or placement")
	}
	if current := coordinator.currentStatus(intent); current.Status != "ready" {
		t.Fatal("current status did not confirm the unchanged, observed target", current)
	}
	t.Log("Synthetic trace: reviewed 2 CPUs, 4 GB memory and 500 GB separate storage; created controller, network and allocation; lost allocation reply; second client stopped while storage was offline, then read back one allocation and created one workload; confirmed 6 CPUs, 12 GB memory and 600 GB storage remain. No live provider was contacted.")
}

func TestCoreOnlyHomeStopsOnChangedTargetOrUnavailableStorage(t *testing.T) {
	fabric := &fakePair{compute: "prepared-compute", storage: "separate-storage", storageOnline: true,
		cpuFree: 8, memoryFreeGB: 16, spaceFreeGB: 900, resources: map[string]observedResource{}, created: map[string]int{}}
	coordinator := &rehearsal{fabric: fabric, operations: map[string]*operation{}}
	server := httptest.NewServer(coordinator)
	defer server.Close()
	intent := homeRequest{"create-home-2", "first-home", fabric.compute, fabric.storage, 2, 4, 250}
	if code, _ := requestHome(t, server.Client(), server.URL, intent); code != http.StatusOK {
		t.Fatal("first reviewed request failed")
	}
	before := map[string]int{}
	for key, count := range fabric.created {
		before[key] = count
	}
	tooLarge := homeRequest{"create-home-5", "larger-home", fabric.compute, fabric.storage, 100, 4, 250}
	if code, result := requestHome(t, &http.Client{}, server.URL, tooLarge); code != http.StatusUnprocessableEntity || !strings.Contains(result.Next, "compute capacity") {
		t.Fatalf("unavailable compute capacity was accepted: %d %+v", code, result)
	}
	tooMuchSpace := homeRequest{"create-home-6", "storage-heavy-home", fabric.compute, fabric.storage, 2, 4, 1000}
	if code, result := requestHome(t, &http.Client{}, server.URL, tooMuchSpace); code != http.StatusUnprocessableEntity || !strings.Contains(result.Next, "separate storage") {
		t.Fatalf("unavailable storage capacity was accepted: %d %+v", code, result)
	}
	changed := intent
	changed.Storage = "different-storage"
	fabric.storage = changed.Storage
	if code, result := requestHome(t, &http.Client{}, server.URL, changed); code != http.StatusConflict || !strings.Contains(result.Next, "fresh review") {
		t.Fatalf("changed target reused an old result: %d %+v", code, result)
	}
	if current := coordinator.currentStatus(changed); current.Status == "ready" {
		t.Fatal("historical completion qualified the newly selected target")
	}
	if current := coordinator.currentStatus(intent); current.Status == "ready" {
		t.Fatal("old target was presented as current after selection changed")
	}
	if historical, err := coordinator.portable(intent.Operation); err != nil || !strings.Contains(string(historical), `"historical_only":true`) {
		t.Fatal("prior operation history was lost during target correction", err)
	}
	fabric.storage = intent.Storage
	if current := coordinator.currentStatus(intent); current.Status != "ready" {
		t.Fatal("returning to the verified target lost its current readback", current)
	}
	fabric.storageOnline = false
	if code, result := requestHome(t, &http.Client{}, server.URL, intent); code != http.StatusServiceUnavailable || result.Status == "ready" || !strings.Contains(result.Next, "storage host") {
		t.Fatalf("unavailable store was reported ready: %d %+v", code, result)
	}
	fresh := homeRequest{"create-home-4", "new-home", fabric.compute, fabric.storage, 2, 4, 250}
	if code, result := requestHome(t, &http.Client{}, server.URL, fresh); code != http.StatusServiceUnavailable || result.Status == "ready" {
		t.Fatalf("unavailable store allowed a new home: %d %+v", code, result)
	}
	if !reflect.DeepEqual(fabric.created, before) {
		t.Fatal("failed checks changed provider resources")
	}
}

func TestCoreOnlyHomeRejectsIncorrectReadback(t *testing.T) {
	fabric := &fakePair{compute: "prepared-compute", storage: "separate-storage", storageOnline: true,
		cpuFree: 8, memoryFreeGB: 16, spaceFreeGB: 900, resources: map[string]observedResource{}, created: map[string]int{}, wrongReadback: true}
	server := httptest.NewServer(&rehearsal{fabric: fabric, operations: map[string]*operation{}})
	defer server.Close()
	intent := homeRequest{"create-home-3", "first-home", fabric.compute, fabric.storage, 2, 4, 250}
	code, result := requestHome(t, server.Client(), server.URL, intent)
	if code != http.StatusServiceUnavailable || result.Status == "ready" || !strings.Contains(result.Next, "compute host") {
		t.Fatalf("wrong provider readback was treated as success: %d %+v", code, result)
	}
	before := map[string]int{}
	for key, count := range fabric.created {
		before[key] = count
	}
	code, result = requestHome(t, &http.Client{}, server.URL, intent)
	if code != http.StatusServiceUnavailable || result.Status == "ready" || !strings.Contains(result.Next, "compute host") || !reflect.DeepEqual(fabric.created, before) {
		t.Fatalf("wrong compute readback produced false retry guidance or duplicate work: %d %+v", code, result)
	}
	if fabric.created[resourceKey(intent.Home, "workload")] != 1 {
		t.Fatal("the negative control did not create a workload to reject")
	}
}
