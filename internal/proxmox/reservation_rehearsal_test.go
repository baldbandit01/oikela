package proxmox

import (
	"errors"
	"maps"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// Synthetic only. No production adapter, persistence format or router access.
// The authority offers a finite list of addresses for this particular network.
// Offline devices and stale leases stay occupied until explicitly cleared.
type allocationRequest struct {
	network, operation string
}

type allocationSnapshot struct {
	network, subnet, gateway, excluded string
	revision                           uint64
	freshUntil                         time.Time
	complete                           bool
	offers                             []string
	occupied                           map[netip.Addr]bool // Includes configured guests and leases, even if silent.
	holds                              map[allocationRequest]string
}

type rehearsalAuthority interface {
	read() (allocationSnapshot, error)
	// Atomically compare the revision and claim one address per request.
	claim(allocationRequest, uint64, string) error
}

var errUnconfirmed = errors.New("reservation not confirmed")

func (s allocationSnapshot) candidate(req allocationRequest, now time.Time) (string, error) {
	if req.network == "" || req.operation == "" || s.network != req.network ||
		!s.complete || s.revision == 0 || !now.Before(s.freshUntil) || s.occupied == nil || s.holds == nil {
		return "", errUnconfirmed
	}
	held, retry := s.holds[req]
	used := maps.Clone(s.occupied)
	for owner, address := range s.holds {
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is4() {
			return "", errUnconfirmed
		}
		if owner != req {
			used[ip] = true
		}
	}
	for _, offer := range s.offers {
		// An empty request would let SelectStaticIPv4 search the whole subnet.
		if offer == "" || (retry && offer != held) {
			continue
		}
		if _, err := SelectStaticIPv4(s.subnet, s.gateway, offer, s.excluded, used); err == nil {
			return offer, nil
		}
	}
	return "", errUnconfirmed
}

func confirmReservation(a rehearsalAuthority, req allocationRequest, address string, now func() time.Time) error {
	s, err := a.read()
	if err != nil || address == "" || s.holds[req] != address {
		return errUnconfirmed
	}
	if candidate, err := s.candidate(req, now()); err != nil || candidate != address {
		return errUnconfirmed
	}
	return nil
}

func rehearseReservation(a rehearsalAuthority, req allocationRequest, now func() time.Time) (string, error) {
	if a == nil {
		return "", errUnconfirmed
	}
	s, err := a.read()
	if err != nil {
		return "", errUnconfirmed
	}
	address, err := s.candidate(req, now())
	if err != nil {
		return "", err
	}
	if _, held := s.holds[req]; !held {
		// Even a successful response requires fresh proof of ownership. After
		// an ambiguous response do the same read, never a second write.
		_ = a.claim(req, s.revision, address)
	}
	if err := confirmReservation(a, req, address, now); err != nil {
		return "", err
	}
	return address, nil
}

type simulatedManager struct {
	now                                         func() time.Time
	mu                                          sync.Mutex
	state                                       allocationSnapshot
	writes, commits                             int
	loseReply, unavailableAfterWrite, dropWrite bool
	beforeClaim                                 func()
}

func (m *simulatedManager) read() (allocationSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unavailableAfterWrite && m.writes > 0 {
		return allocationSnapshot{}, errors.New("offline")
	}
	s := m.state
	s.holds = maps.Clone(s.holds)
	s.occupied = maps.Clone(s.occupied)
	return s, nil
}

func (m *simulatedManager) claim(req allocationRequest, revision uint64, address string) error {
	if m.beforeClaim != nil {
		m.beforeClaim()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	if m.dropWrite || revision != m.state.revision || !m.now().Before(m.state.freshUntil) {
		return errUnconfirmed
	}
	if _, exists := m.state.holds[req]; exists {
		return errUnconfirmed
	}
	for _, held := range m.state.holds {
		if held == address {
			return errUnconfirmed
		}
	}
	m.state.holds[req] = address
	m.state.revision++
	m.commits++
	if m.loseReply {
		return errors.New("reply lost")
	}
	return nil
}

func TestReservationRehearsal(t *testing.T) {
	start := time.Unix(1000, 0)
	now := func() time.Time { return start }
	req := allocationRequest{"home", "install-1"}
	const first = "192.0.2.8"
	fixture := func() *simulatedManager {
		return &simulatedManager{now: now, state: allocationSnapshot{
			network: "home", subnet: "192.0.2.0/28", gateway: "192.0.2.1",
			excluded: "192.0.2.2-192.0.2.4 192.0.2.5", revision: 1, complete: true,
			freshUntil: start.Add(time.Minute),
			offers:     []string{"", "192.0.2.1", "192.0.2.3", "192.0.2.5", "192.0.2.6", "192.0.2.7", first, "192.0.2.9"},
			occupied: map[netip.Addr]bool{
				netip.MustParseAddr("192.0.2.6"): true, // offline guest
				netip.MustParseAddr("192.0.2.7"): true, // stale lease, no release
			},
			holds: make(map[allocationRequest]string),
		}}
	}
	t.Run("only explicitly offered and unassigned addresses", func(t *testing.T) {
		m := fixture()
		got, err := rehearseReservation(m, req, now)
		if err != nil || got != first || m.commits != 1 {
			t.Fatal(got, err)
		}
	})
	for name, change := range map[string]func(*allocationSnapshot){
		"missing coverage":   func(s *allocationSnapshot) { s.complete = false },
		"wrong network":      func(s *allocationSnapshot) { s.network = "other" },
		"expired records":    func(s *allocationSnapshot) { s.freshUntil = start },
		"missing inventory":  func(s *allocationSnapshot) { s.occupied = nil },
		"no offers":          func(s *allocationSnapshot) { s.offers = []string{""} },
		"no eligible offers": func(s *allocationSnapshot) { s.offers = s.offers[:6] },
		"unknown pool":       func(s *allocationSnapshot) { s.excluded = "unknown" },
	} {
		t.Run(name, func(t *testing.T) {
			m := fixture()
			change(&m.state)
			if got, err := rehearseReservation(m, req, now); got != "" || err == nil || m.writes != 0 {
				t.Fatal("unsafe write or offer")
			}
		})
	}
	t.Run("no authority", func(t *testing.T) {
		if got, err := rehearseReservation(nil, req, now); got != "" || err == nil {
			t.Fatal("offered unconfirmed address")
		}
	})
	t.Run("expired during claim", func(t *testing.T) {
		m := fixture()
		m.beforeClaim = func() { m.now = func() time.Time { return m.state.freshUntil } }
		if got, err := rehearseReservation(m, req, now); got != "" || err == nil || m.writes != 1 || m.commits != 0 {
			t.Fatal("expired offer committed")
		}
	})
	t.Run("simultaneous requests", func(t *testing.T) {
		m := fixture()
		arrived := make(chan struct{}, 2)
		proceed := make(chan struct{})
		m.beforeClaim = func() { arrived <- struct{}{}; <-proceed }
		other := allocationRequest{"home", "install-2"}
		results := make(chan string, 2)
		for _, r := range []allocationRequest{req, other} {
			go func() { got, _ := rehearseReservation(m, r, now); results <- got }()
		}
		for range 2 {
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				close(proceed)
				t.Fatal("both requests must reach the write with the same revision")
			}
		}
		close(proceed)
		a, b := <-results, <-results
		if a+b != first || m.commits != 1 || m.writes != 2 {
			t.Fatal("expected one confirmed owner")
		}
		m.beforeClaim = nil
		a, errA := rehearseReservation(m, req, now)
		b, errB := rehearseReservation(m, other, now)
		if errA != nil || errB != nil || a == b || m.commits != 2 || m.writes != 3 {
			t.Fatal("retry did not preserve exclusive ownership")
		}
	})
	t.Run("lost reply and interrupted read", func(t *testing.T) {
		m := fixture()
		m.loseReply = true
		m.unavailableAfterWrite = true
		if got, err := rehearseReservation(m, req, now); got != "" || err == nil || m.commits != 1 {
			t.Fatal("accepted an ambiguous write")
		}
		m.unavailableAfterWrite = false
		if got, err := rehearseReservation(m, req, now); got != first || err != nil || m.writes != 1 {
			t.Fatal("retry failed to recover existing reservation")
		}
	})
	t.Run("lost reply with immediate readback", func(t *testing.T) {
		m := fixture()
		m.loseReply = true
		if got, err := rehearseReservation(m, req, now); got != first || err != nil || m.writes != 1 {
			t.Fatal("authoritative readback failed")
		}
	})
	t.Run("write never arrived", func(t *testing.T) {
		m := fixture()
		m.dropWrite = true
		if got, err := rehearseReservation(m, req, now); got != "" || err == nil || m.writes != 1 || m.commits != 0 {
			t.Fatal("retried or accepted missing write")
		}
	})
	t.Run("recheck before use", func(t *testing.T) {
		m := fixture()
		got, err := rehearseReservation(m, req, now)
		if err != nil {
			t.Fatal(err)
		}
		if confirmReservation(m, req, got, func() time.Time { return m.state.freshUntil }) == nil {
			t.Fatal("stale inventory accepted")
		}
		m.state.occupied[netip.MustParseAddr(got)] = true
		if confirmReservation(m, req, got, now) == nil {
			t.Fatal("new collision accepted")
		}
		if next, err := rehearseReservation(m, req, now); next != "" || err == nil || m.writes != 1 {
			t.Fatal("silently reassigned conflicted reservation")
		}
		delete(m.state.occupied, netip.MustParseAddr(got))
		delete(m.state.holds, req)
		if confirmReservation(m, req, got, now) == nil {
			t.Fatal("lost ownership accepted")
		}
	})
}
