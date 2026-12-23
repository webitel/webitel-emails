package model

import "strings"

// Stable reasons of a failed mailbox connection, shared with the API.
const (
	EmailConnectionErrorConnectionFailed        = "email.profile.connection_failed"
	EmailConnectionErrorTLSFailed               = "email.profile.tls_failed"
	EmailConnectionErrorAuthFailed              = "email.profile.auth_failed"
	EmailConnectionErrorTimeout                 = "email.profile.timeout"
	EmailConnectionErrorReauthorizationRequired = "email.profile.reauthorization_required"
)

var emailConnectionErrorDescriptions = map[string]string{
	EmailConnectionErrorConnectionFailed:        "Could not connect to the mail server.",
	EmailConnectionErrorTLSFailed:               "Secure connection to the mail server failed.",
	EmailConnectionErrorAuthFailed:              "The mail server rejected the credentials.",
	EmailConnectionErrorTimeout:                 "The mail server did not respond in time.",
	EmailConnectionErrorReauthorizationRequired: "OAuth authorization must be repeated.",
}

// EmailConnectionErrorDescription returns the safe description of an error id.
func EmailConnectionErrorDescription(id string) string {
	if description, ok := emailConnectionErrorDescriptions[id]; ok {
		return description
	}

	return emailConnectionErrorDescriptions[EmailConnectionErrorConnectionFailed]
}

// SafeConnectionError keeps a stored connection error only if it is made of safe
// descriptions, optionally prefixed with "IMAP: " or "SMTP: " and joined by "; ".
// Anything else, such as raw text stored by older versions, becomes a generic description.
func SafeConnectionError(stored string) string {
	if stored == "" {
		return ""
	}
	for _, part := range strings.Split(stored, "; ") {
		part = strings.TrimPrefix(strings.TrimPrefix(part, "IMAP: "), "SMTP: ")
		if !isEmailConnectionErrorDescription(part) {
			return EmailConnectionErrorDescription(EmailConnectionErrorConnectionFailed)
		}
	}

	return stored
}

func isEmailConnectionErrorDescription(value string) bool {
	for _, description := range emailConnectionErrorDescriptions {
		if value == description {
			return true
		}
	}

	return false
}
