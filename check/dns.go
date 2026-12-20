package check

import (
	"context"
	"net"
)

// DNSLookup finds the server's addresses from its name.
type DNSLookup struct{}

func (DNSLookup) Name() string { return "dns" }

// Needed is false for a target given as an IP address.
func (DNSLookup) Needed(attempt *Attempt) bool { return len(attempt.Addresses) == 0 }

func (DNSLookup) Run(ctx context.Context, attempt *Attempt) error {
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", attempt.Target.Hostname())
	if err != nil {
		return err
	}
	attempt.Addresses = addresses
	return nil
}
