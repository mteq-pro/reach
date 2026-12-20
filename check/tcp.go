package check

import (
	"context"
	"net"
)

// TCPConnect opens a connection to the server, trying its addresses
// in turn until one accepts.
type TCPConnect struct{}

func (TCPConnect) Name() string { return "tcp" }

func (TCPConnect) Needed(*Attempt) bool { return true }

func (TCPConnect) Run(ctx context.Context, attempt *Attempt) error {
	port := attempt.Target.Port()
	if port == "" {
		port = defaultPorts[attempt.Target.Scheme]
	}
	var dialer net.Dialer
	var err error
	for _, address := range attempt.Addresses {
		attempt.Connection, err = dialer.DialContext(ctx, "tcp", net.JoinHostPort(address.Unmap().String(), port))
		if err == nil {
			return nil
		}
	}
	return err
}

// defaultPorts gives the port of a URL that names none.
var defaultPorts = map[string]string{"http": "80", "https": "443"}
