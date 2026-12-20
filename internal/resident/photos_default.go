//go:build !oikela_photos_demo

package resident

import "net/http"

const demoPhotos = false

func demoAvailable(*homePhotosOperation) bool { return false }
func newDemoAccess(*providerControl, *identityAccess, string, string) func(http.ResponseWriter, *http.Request) bool {
	return nil
}

func memberEvidence(string) (func([]byte) error, error) { return nil, nil }
