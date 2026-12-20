//go:build !linux

package backup

import (
	"fmt"
	"os"
)

func DiscoverMountedDestinations() ([]MountedDestination, error) {
	return nil, fmt.Errorf("mounted backup destinations require Linux")
}
func openMountRepository(Binding, bool) (*os.File, error) {
	return nil, fmt.Errorf("mounted backup destinations require Linux")
}

func CheckMountedSpace(MountedDestination) error {
	return fmt.Errorf("mounted backup destinations require Linux")
}

func checkCaptureSpace(*os.File) error {
	return fmt.Errorf("mounted backup destinations require Linux")
}
