package check

import (
	"context"
	"errors"
	"net"
	"net/netip"
)

// DNSLookup finds the server's addresses from its name.
type DNSLookup struct{}

func (DNSLookup) Name() string { return "dns" }

// Needed is false for a target given as an IP address.
func (DNSLookup) Needed(attempt *Attempt) bool {
	_, err := netip.ParseAddr(attempt.Target.Hostname())
	return err != nil
}

func (DNSLookup) Run(ctx context.Context, attempt *Attempt) error {
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", attempt.Target.Hostname())
	if dnsError, found := errors.AsType[*net.DNSError](err); found {
		return errors.New(dnsError.Err) // "no such host"
	}
	if err != nil {
		return err
	}
	for index, address := range addresses {
		addresses[index] = address.Unmap() // an IPv4 address, not its IPv6 form "::ffff:a.b.c.d"
	}
	attempt.Addresses = addresses
	return nil
}
