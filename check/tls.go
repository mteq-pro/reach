package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
)

// TLSHandshake agrees on encryption with the server and checks its
// certificate.
type TLSHandshake struct {
	TrustedCertificates *x509.CertPool // nil means the system's
}

func (TLSHandshake) Name() string { return "tls" }

// Needed is true for https only.
func (TLSHandshake) Needed(attempt *Attempt) bool { return attempt.Target.Scheme == "https" }

func (handshake TLSHandshake) Run(ctx context.Context, attempt *Attempt) error {
	encrypted := tls.Client(attempt.Connection, &tls.Config{
		ServerName: attempt.Target.Hostname(), // the name the certificate must carry
		RootCAs:    handshake.TrustedCertificates,
	})
	if err := encrypted.HandshakeContext(ctx); err != nil {
		return err
	}
	attempt.Connection = encrypted // still a net.Conn: the next step can't tell the difference
	return nil
}
