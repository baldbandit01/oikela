package proxmox

import (
	"fmt"
	"slices"
	"strings"
)

// StorageChoices lists eligible stores in recommendation order. ISO is an
// optional preference and does not confer provider permissions.
type StorageChoices struct {
	Disks, Images, ISOs []NodeStorage
}

// StorageCheckError contains only Oikela-authored household guidance. The
// controller may retain it across a read-only reconciliation of a stopped job.
type StorageCheckError struct{ Message string }

func (e *StorageCheckError) Error() string { return e.Message }

func RecommendStorage(stores []NodeStorage) StorageChoices {
	return storageChoices(stores, 1<<30)
}

// StorageAfterUpload checks a location already holding the reviewed file.
// Do not demand space to upload that same file a second time.
func StorageAfterUpload(stores []NodeStorage) StorageChoices {
	return storageChoices(stores, 0)
}

func storageChoices(stores []NodeStorage, imageBytes int64) StorageChoices {
	var choices StorageChoices
	counts := make(map[string]int)
	for _, store := range stores {
		counts[store.ID]++
	}
	for _, store := range stores {
		if counts[store.ID] != 1 || !label.MatchString(store.ID) {
			continue
		}
		if store.Eligible("images", 4<<30) {
			choices.Disks = append(choices.Disks, store)
		}
		if store.ImageStaging(imageBytes) {
			choices.Images = append(choices.Images, store)
		}
		if store.Eligible("iso", 1) {
			choices.ISOs = append(choices.ISOs, store)
		}
	}
	for _, options := range [][]NodeStorage{choices.Disks, choices.Images, choices.ISOs} {
		slices.SortFunc(options, func(a, b NodeStorage) int {
			if a.Available > b.Available {
				return -1
			}
			if a.Available < b.Available {
				return 1
			}
			return strings.Compare(a.ID, b.ID)
		})
	}
	return choices
}

func (s NodeStorage) FreeSpace() string {
	return fmt.Sprintf("%.1f GiB free", float64(s.Available)/(1<<30))
}

func HasStorage(options []NodeStorage, id string) bool {
	return slices.ContainsFunc(options, func(store NodeStorage) bool { return store.ID == id })
}

// CheckSetup validates the selected purposes. Empty IDs ask whether a
// choice is possible during discovery. No alternate store is selected.
func (c StorageChoices) CheckSetup(disk, image string) error {
	if len(c.Disks) == 0 || disk != "" && !HasStorage(c.Disks, disk) {
		return &StorageCheckError{Message: "Oikela couldn’t confirm system storage. Choose an online location for virtual disks with at least 4 GiB free, or check your hardware connection and try again."}
	}
	if len(c.Images) == 0 || image != "" && !HasStorage(c.Images, image) {
		return &StorageCheckError{Message: "Oikela couldn’t confirm a separate location for setup files. Choose another computer or check that the selected one has an online location reserved for imports. Before upload, it needs at least 1 GiB free."}
	}
	return nil
}
