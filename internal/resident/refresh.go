package resident

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// CheckRefreshIdle reads state without opening the controller or changing its
// interrupted-operation records.
func CheckRefreshIdle(dir string) error {
	var state providerState
	if err := readPrivateJSON(dir, providerStateFile, &state); err != nil {
		return err
	}
	if (state.Job != nil && state.Job.Status == "running") ||
		(state.HomePreparation != nil && state.HomePreparation.Status == "running") ||
		(state.HomePhotos != nil && state.HomePhotos.Status == "running") ||
		(state.HomeProtection != nil && state.HomeProtection.Status == "running") {
		return fmt.Errorf("wait for the active household operation before refreshing the controller")
	}
	return nil
}

func CheckRefreshHTTP(ctx context.Context, port, expected int) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(port))+"/claim", nil)
		if err != nil {
			return err
		}
		res, err := client.Do(req)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == expected && res.Header.Get("X-Oikela-Controller") == "resident" {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("updated controller did not respond as expected on its local claim URL: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
