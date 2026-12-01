package mail

import "errors"

// Markers that let callers classify IMAP and SMTP failures without parsing messages.
var (
	ErrAuthFailed = errors.New("mail: authentication failed")
	ErrTLSFailed  = errors.New("mail: TLS failed")
)
