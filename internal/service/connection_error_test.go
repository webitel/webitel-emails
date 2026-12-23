package service

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"testing"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"

	mailinfra "github.com/webitel/webitel-emails/infra/mail"
	"github.com/webitel/webitel-emails/internal/model"
)

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestConnectionErrorID(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"deadline":    {fmt.Errorf("imap: connect: %w", context.DeadlineExceeded), model.EmailConnectionErrorTimeout},
		"net timeout": {fmt.Errorf("smtp: connect: %w", timeoutError{}), model.EmailConnectionErrorTimeout},
		"reauthorize": {kiterrors.Unauthenticated("x", kiterrors.WithID("email.profile.oauth_not_connected")), model.EmailConnectionErrorReauthorizationRequired},
		"auth":        {fmt.Errorf("imap: authenticate: %w: %w", mailinfra.ErrAuthFailed, errors.New("NO")), model.EmailConnectionErrorAuthFailed},
		"xoauth2":     {mailinfra.ErrSMTPXOAUTH2NotSupported, model.EmailConnectionErrorAuthFailed},
		"starttls":    {fmt.Errorf("smtp: start TLS: %w: %w", mailinfra.ErrTLSFailed, errors.New("x")), model.EmailConnectionErrorTLSFailed},
		"no starttls": {mailinfra.ErrStartTLSNotSupported, model.EmailConnectionErrorTLSFailed},
		"certificate": {fmt.Errorf("imap: connect: %w", x509.UnknownAuthorityError{}), model.EmailConnectionErrorTLSFailed},
		"refused":     {errors.New("dial tcp: connection refused"), model.EmailConnectionErrorConnectionFailed},
	}
	for name, c := range cases {
		if got := ConnectionErrorID(c.err); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestConnectionStateUsesSafeDescriptions(t *testing.T) {
	_, connectionError, ok := connectionState(&model.EmailProfileTestResult{
		IMAP: model.EmailConnectionTestResult{ErrorID: model.EmailConnectionErrorAuthFailed},
		SMTP: model.EmailConnectionTestResult{Success: true},
	})
	if ok || connectionError != "IMAP: The mail server rejected the credentials." {
		t.Fatalf("connection error = %q", connectionError)
	}
	if model.SafeConnectionError(connectionError) != connectionError {
		t.Fatal("safe description was replaced")
	}
	if got := model.SafeConnectionError("IMAP: dial tcp 10.0.0.1:993: refused"); got != "Could not connect to the mail server." {
		t.Fatalf("raw error = %q", got)
	}
}
