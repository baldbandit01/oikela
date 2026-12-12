package resident

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/dnsprovider"
)

const pendingACMEChallengeFile = "acme-dns-pending.json"

type acmeChallengeRecord struct {
	Host, Value, Server, Zone, KeyName string
}

// acmeDNSPublisher is used by a single serialized certificate operation.
// Public validation DNS has its own scoped binding, independent of the
// household resolver. No service addresses are published by this adapter.
type acmeDNSPublisher struct {
	dir      string
	binding  dnsprovider.Binding
	resolver *net.Resolver
}

func (d acmeDNSPublisher) record(host, value string) acmeChallengeRecord {
	return acmeChallengeRecord{host, value, d.binding.Server, d.binding.Zone, d.binding.KeyName}
}

func (d acmeDNSPublisher) Publish(ctx context.Context, host, value string) error {
	var pending acmeChallengeRecord
	if err := readPrivateJSON(d.dir, pendingACMEChallengeFile, &pending); err != nil {
		return err
	}
	record := d.record(host, value)
	if pending.Host != "" && pending != record {
		return fmt.Errorf("finish removing the previous certificate validation record before starting another")
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(d.dir, pendingACMEChallengeFile), data); err != nil {
		return err
	}
	if err := d.binding.CreateACMEChallenge(ctx, host, value); err != nil {
		return err
	}
	resolver := d.resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	name := "_acme-challenge." + strings.TrimSuffix(host, ".") + "."
	for {
		values, err := resolver.LookupTXT(ctx, name)
		if err == nil && len(values) == 1 && values[0] == value {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the certificate validation record did not reach the configured recursive resolver: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func (d acmeDNSPublisher) Remove(ctx context.Context, host, value string) error {
	var pending acmeChallengeRecord
	if err := readPrivateJSON(d.dir, pendingACMEChallengeFile, &pending); err != nil {
		return err
	}
	if pending != d.record(host, value) {
		return nil
	}
	if err := d.binding.RemoveACMEChallenge(ctx, host, value); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(d.dir, pendingACMEChallengeFile), []byte("{}"))
}

func (d acmeDNSPublisher) reconcile(ctx context.Context) error {
	var pending acmeChallengeRecord
	if err := readPrivateJSON(d.dir, pendingACMEChallengeFile, &pending); err != nil {
		return err
	}
	if pending.Host == "" {
		return nil
	}
	if pending != d.record(pending.Host, pending.Value) {
		return fmt.Errorf("the previous validation record belongs to a different DNS connection")
	}
	return d.Remove(ctx, pending.Host, pending.Value)
}
