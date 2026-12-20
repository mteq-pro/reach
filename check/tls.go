package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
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
	if attempt.Connection == nil {
		return errNoConnection
	}
	encrypted := tls.Client(attempt.Connection, &tls.Config{
		ServerName: attempt.Target.Hostname(), // the name the certificate must carry
		RootCAs:    handshake.TrustedCertificates,
	})
	err := encrypted.HandshakeContext(ctx)
	if certificateError, found := errors.AsType[*tls.CertificateVerificationError](err); found {
		return certificateError.Err // "x509: certificate has expired..."
	}
	if err != nil {
		return err
	}
	attempt.Connection = encrypted // still a net.Conn: the next step can't tell the difference
	return nil
}
