package service

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"

	mailinfra "github.com/webitel/webitel-emails/infra/mail"
	"github.com/webitel/webitel-emails/internal/model"
)

// ConnectionErrorID maps an IMAP, SMTP or OAuth failure to a stable error id.
func ConnectionErrorID(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return model.EmailConnectionErrorTimeout
	case RequiresReauthorization(err):
		return model.EmailConnectionErrorReauthorizationRequired
	case errors.Is(err, mailinfra.ErrAuthFailed),
		errors.Is(err, mailinfra.ErrXOAUTH2NotSupported),
		errors.Is(err, mailinfra.ErrSMTPAuthNotSupported),
		errors.Is(err, mailinfra.ErrSMTPXOAUTH2NotSupported):
		return model.EmailConnectionErrorAuthFailed
	case isTLSError(err):
		return model.EmailConnectionErrorTLSFailed
	default:
		return model.EmailConnectionErrorConnectionFailed
	}
}

func isTLSError(err error) bool {
	var (
		recordErr    tls.RecordHeaderError
		alertErr     tls.AlertError
		verifyErr    *tls.CertificateVerificationError
		authorityErr x509.UnknownAuthorityError
		hostnameErr  x509.HostnameError
		invalidErr   x509.CertificateInvalidError
	)

	return errors.Is(err, mailinfra.ErrTLSFailed) ||
		errors.Is(err, mailinfra.ErrStartTLSNotSupported) ||
		errors.Is(err, mailinfra.ErrSMTPStartTLSNotSupported) ||
		errors.As(err, &recordErr) || errors.As(err, &alertErr) || errors.As(err, &verifyErr) ||
		errors.As(err, &authorityErr) || errors.As(err, &hostnameErr) || errors.As(err, &invalidErr)
}
