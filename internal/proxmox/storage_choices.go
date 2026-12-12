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

func RecommendStorage(stores []NodeStorage) StorageChoices {
	var choices StorageChoices
	for _, store := range stores {
		if !label.MatchString(store.ID) {
			continue
		}
		if store.Eligible("images", 4<<30) {
			choices.Disks = append(choices.Disks, store)
		}
		if store.ImageStaging(1 << 30) {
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
