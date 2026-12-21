package managedhome

import (
	"strings"
	"testing"
)

const ownedInstance = `{"project":"oikela","name":"home-a","location":"compute-one","type":"container","expanded_config":{"limits.cpu":"2","limits.memory":"4GiB"}}`
const otherInstance = `{"project":"default","name":"mail","location":"compute-one","type":"virtual-machine","status":"Stopped","expanded_config":{"limits.cpu":"3","limits.memory":"2048MiB"},"description":"unrelated service"}`
const remoteInstance = `{"project":"default","name":"elsewhere","location":"compute-two","type":"container","expanded_config":{}}`
const instanceInventory = `{"type":"sync","status_code":200,"metadata":[` + ownedInstance + `,` + otherInstance + `,` + remoteInstance + `]}`

func TestParseIncusAllocations(t *testing.T) {
	roster := []IncusInstanceID{{"oikela", "home-a"}}
	got, err := ParseIncusAllocations([]byte(instanceInventory), "compute-one", roster)
	if err != nil {
		t.Fatal(err)
	}
	if got.ServerName != "compute-one" || got.DeclaredCPU != 5 || got.DeclaredMemory != 6<<30 ||
		got.RosterCPU != 2 || got.RosterMemory != 4<<30 || len(got.Instances) != 2 ||
		got.Instances[0].ID != (IncusInstanceID{"default", "mail"}) || got.Instances[0].RosterMatch ||
		got.Instances[1].ID != roster[0] || !got.Instances[1].RosterMatch {
		t.Fatalf("unexpected declared allocations: %#v", got)
	}
	empty, err := ParseIncusAllocations([]byte(`{"type":"sync","status_code":200,"metadata":[]}`), "compute-one", nil)
	if err != nil || empty.DeclaredCPU != 0 || len(empty.Instances) != 0 {
		t.Fatalf("empty host inventory rejected: %#v, %v", empty, err)
	}
	for _, tc := range []struct {
		name, response, server string
		roster                 []IncusInstanceID
	}{
		{"missing roster entry", instanceInventory, "compute-one", []IncusInstanceID{{"oikela", "missing"}}},
		{"owned instance moved", strings.Replace(instanceInventory, `"name":"home-a","location":"compute-one"`, `"name":"home-a","location":"compute-two"`, 1), "compute-one", roster},
		{"stopped unrelated instance padded location", strings.Replace(instanceInventory, `"name":"mail","location":"compute-one"`, `"name":"mail","location":"compute-one "`, 1), "compute-one", roster},
		{"stopped unrelated instance blank location", strings.Replace(instanceInventory, `"name":"mail","location":"compute-one"`, `"name":"mail","location":" "`, 1), "compute-one", roster},
		{"stopped unrelated instance control location", strings.Replace(instanceInventory, `"name":"mail","location":"compute-one"`, `"name":"mail","location":"compute-one\u0000"`, 1), "compute-one", roster},
		{"duplicate instance identity", strings.Replace(instanceInventory, `]}`, `,`+ownedInstance+`]}`, 1), "compute-one", roster},
		{"missing CPU limit", strings.Replace(instanceInventory, `"limits.cpu":"2",`, ``, 1), "compute-one", roster},
		{"unbounded unrelated instance", strings.Replace(instanceInventory, `"limits.cpu":"3",`, ``, 1), "compute-one", roster},
		{"CPU pin set", strings.Replace(instanceInventory, `"limits.cpu":"2"`, `"limits.cpu":"0-3"`, 1), "compute-one", roster},
		{"unbounded memory", strings.Replace(instanceInventory, `"limits.memory":"4GiB"`, `"limits.memory":"none"`, 1), "compute-one", roster},
		{"unsupported memory fraction", strings.Replace(instanceInventory, `"limits.memory":"4GiB"`, `"limits.memory":"4.5GiB"`, 1), "compute-one", roster},
		{"memory overflow", strings.Replace(instanceInventory, `"limits.memory":"4GiB"`, `"limits.memory":"18446744073709551615GiB"`, 1), "compute-one", roster},
		{"aggregate CPU overflow", strings.Replace(instanceInventory, `"limits.cpu":"2"`, `"limits.cpu":"18446744073709551615"`, 1), "compute-one", roster},
		{"aggregate memory overflow", strings.Replace(instanceInventory, `"limits.memory":"4GiB"`, `"limits.memory":"18446744073709551615B"`, 1), "compute-one", roster},
		{"unknown instance type", strings.Replace(instanceInventory, `"type":"container"`, `"type":"unknown"`, 1), "compute-one", roster},
		{"missing project", strings.Replace(instanceInventory, `"project":"oikela"`, `"project":""`, 1), "compute-one", roster},
		{"padded observed project", strings.Replace(instanceInventory, `"project":"oikela"`, `"project":"oikela "`, 1), "compute-one", roster},
		{"padded observed name", strings.Replace(instanceInventory, `"name":"home-a"`, `"name":" home-a"`, 1), "compute-one", roster},
		{"missing location", strings.Replace(instanceInventory, `"location":"compute-one"`, `"location":""`, 1), "compute-one", roster},
		{"conflicting expanded limit", strings.Replace(instanceInventory, `"limits.cpu":"2"`, `"limits.cpu":"0","limits.cpu":"2"`, 1), "compute-one", roster},
		{"failed API response", strings.Replace(instanceInventory, `"metadata":`, `"error_code":500,"metadata":`, 1), "compute-one", roster},
		{"no selected server", instanceInventory, "", roster},
		{"padded selected server", instanceInventory, "compute-one ", roster},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseIncusAllocations([]byte(tc.response), tc.server, tc.roster); err == nil {
				t.Fatal("uncertain allocation inventory was accepted")
			}
		})
	}
	if _, err := ParseIncusAllocations([]byte(instanceInventory), "compute-one", []IncusInstanceID{roster[0], roster[0]}); err == nil {
		t.Fatal("duplicate caller roster was accepted")
	}
	if _, err := ParseIncusAllocations([]byte(instanceInventory), "compute-one", []IncusInstanceID{{"oikela ", "home-a"}}); err == nil {
		t.Fatal("padded caller roster was accepted")
	}
}

func TestIncusAllocationKeysAreCanonical(t *testing.T) {
	for _, modified := range []string{
		strings.Replace(instanceInventory, `"expanded_config":`, `"Expanded_Config":`, 1),
		strings.Replace(instanceInventory, `"limits.cpu":`, `"Limits.cpu":`, 1),
		strings.Replace(instanceInventory, `"name":`, `"Name":`, 1),
	} {
		if err := incusUniqueKeys([]byte(modified)); err == nil {
			t.Fatal("noncanonical instance field escaped validation")
		}
	}
}
