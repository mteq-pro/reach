package check

import (
	"context"
	"net"
	"net/netip"
)

// TCPConnect opens a connection to the server, trying its addresses
// in turn until one accepts.
type TCPConnect struct{}

func (TCPConnect) Name() string { return "tcp" }

func (TCPConnect) Needed(*Attempt) bool { return true }

func (TCPConnect) Run(ctx context.Context, attempt *Attempt) error {
	addresses := attempt.Addresses
	if address, err := netip.ParseAddr(attempt.Target.Hostname()); err == nil {
		addresses = []netip.Addr{address} // a target given as an IP address needs no lookup
	}
	port := attempt.Target.Port()
	if port == "" {
		port = defaultPorts[attempt.Target.Scheme]
	}
	var dialer net.Dialer
	var err error
	for _, address := range addresses {
		attempt.Connection, err = dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.String(), port))
		if err == nil {
			return nil
		}
	}
	return err
}

// defaultPorts gives the port of a URL that names none.
var defaultPorts = map[string]string{"http": "80", "https": "443"}
