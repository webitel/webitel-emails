package service

import (
	"strings"

	"github.com/webitel/webitel-emails/internal/model"
)

type emailProfileField func(dst, src *model.EmailProfile)

// emailProfileLeaves are the writable non-secret paths of the API resource.
var emailProfileLeaves = map[string]emailProfileField{
	"name":                    func(d, s *model.EmailProfile) { d.Name = s.Name },
	"description":             func(d, s *model.EmailProfile) { d.Description = s.Description },
	"enabled":                 func(d, s *model.EmailProfile) { d.Enabled = s.Enabled },
	"email_address":           func(d, s *model.EmailProfile) { d.EmailAddress = s.EmailAddress },
	"sender_name":             func(d, s *model.EmailProfile) { d.SenderName = s.SenderName },
	"reply_to":                func(d, s *model.EmailProfile) { d.ReplyTo = s.ReplyTo },
	"signature":               func(d, s *model.EmailProfile) { d.Signature = s.Signature },
	"allow_send":              func(d, s *model.EmailProfile) { d.AllowSend = s.AllowSend },
	"schema.id":               func(d, s *model.EmailProfile) { d.FlowID = s.FlowID },
	"imap.host":               func(d, s *model.EmailProfile) { d.IMAPHost = s.IMAPHost },
	"imap.port":               func(d, s *model.EmailProfile) { d.IMAPPort = s.IMAPPort },
	"imap.security":           func(d, s *model.EmailProfile) { d.IMAPSecurity = s.IMAPSecurity },
	"imap.mailbox":            func(d, s *model.EmailProfile) { d.Mailbox = s.Mailbox },
	"imap.fetch_interval_sec": func(d, s *model.EmailProfile) { d.FetchIntervalSeconds = s.FetchIntervalSeconds },
	"smtp.host":               func(d, s *model.EmailProfile) { d.SMTPHost = s.SMTPHost },
	"smtp.port":               func(d, s *model.EmailProfile) { d.SMTPPort = s.SMTPPort },
	"smtp.security":           func(d, s *model.EmailProfile) { d.SMTPSecurity = s.SMTPSecurity },
	"auth.username":           func(d, s *model.EmailProfile) { d.Username = s.Username },
	"auth.oauth2.provider":    func(d, s *model.EmailProfile) { d.OAuthProvider = s.OAuthProvider },
	"auth.oauth2.client_id":   func(d, s *model.EmailProfile) { d.OAuthClientID = s.OAuthClientID },
}

// emailProfileOutputOnly are ignored in update_mask.
var emailProfileOutputOnly = map[string]bool{
	"id": true, "domain_id": true, "created_at": true, "created_by": true, "updated_at": true, "updated_by": true,
	"created_by.id": true, "created_by.name": true, "updated_by.id": true, "updated_by.name": true,
	"schema.name": true, "connection": true, "connection.state": true, "connection.last_succeeded_at": true,
	"connection.error": true, "auth.basic.password_set": true, "auth.oauth2.client_secret_set": true,
	"auth.oauth2.connected": true,
}

const (
	emailProfilePasswordPath     = "auth.basic.password"
	emailProfileClientSecretPath = "auth.oauth2.client_secret"
)

// emailProfilePatch says which secrets update_mask lists by their own paths and
// whether it lists nothing writable.
type emailProfilePatch struct {
	password     bool
	clientSecret bool
	empty        bool
}

// applyEmailProfileMask returns current with the fields of patch listed in paths.
// Parent paths and `*` never touch secrets; the method changes only through
// `*`, `auth`, `auth.basic` or `auth.oauth2`.
func applyEmailProfileMask(current, patch *model.EmailProfile, paths []string) (*model.EmailProfile, emailProfilePatch, error) {
	merged := *current
	var (
		result    emailProfilePatch
		setMethod bool
		leaves    = map[string]bool{}
	)

	for _, path := range paths {
		switch {
		case path == "*":
			for leaf := range emailProfileLeaves {
				leaves[leaf] = true
			}
			setMethod = true
		case path == "schema":
			leaves["schema.id"] = true
		case path == "imap" || path == "smtp":
			addLeaves(leaves, path+".")
		case path == "auth":
			leaves["auth.username"] = true
			setMethod = true
		case path == "auth.basic":
			if patch.AuthType != model.EmailAuthTypeBasic {
				return nil, result, authMethodMismatch()
			}
			setMethod = true
		case path == "auth.oauth2":
			if patch.AuthType != model.EmailAuthTypeOAuth2 {
				return nil, result, authMethodMismatch()
			}
			setMethod = true
		case path == emailProfilePasswordPath:
			result.password = true
		case path == emailProfileClientSecretPath:
			result.clientSecret = true
		case emailProfileLeaves[path] != nil:
			leaves[path] = true
		case emailProfileOutputOnly[path]:
		default:
			return nil, result, invalidEmailProfile("update_mask_invalid", "unknown update_mask path "+path)
		}
	}

	if len(leaves) == 0 && !setMethod && !result.password && !result.clientSecret {
		result.empty = true

		return &merged, result, nil
	}

	if setMethod {
		if patch.AuthType == "" {
			return nil, result, invalidEmailProfile("auth_method_required", "authentication method is required")
		}
		merged.AuthType = patch.AuthType
		if patch.AuthType == model.EmailAuthTypeOAuth2 {
			leaves["auth.oauth2.provider"], leaves["auth.oauth2.client_id"] = true, true
		}
	}
	if merged.AuthType == model.EmailAuthTypeBasic {
		delete(leaves, "auth.oauth2.provider")
		delete(leaves, "auth.oauth2.client_id")
		merged.OAuthProvider, merged.OAuthClientID = "", ""
	}
	for leaf := range leaves {
		emailProfileLeaves[leaf](&merged, patch)
	}

	if (result.password || listsUnder(paths, "auth.basic.")) && merged.AuthType != model.EmailAuthTypeBasic {
		return nil, result, authMethodMismatch()
	}
	if (result.clientSecret || listsUnder(paths, "auth.oauth2.")) && merged.AuthType != model.EmailAuthTypeOAuth2 {
		return nil, result, authMethodMismatch()
	}
	if merged.OAuthClientChangedFrom(current) && !result.clientSecret {
		return nil, result, invalidEmailProfile("oauth_client_secret_required", "OAuth client secret is required")
	}
	// The previous method leaves no password to keep.
	if merged.AuthType == model.EmailAuthTypeBasic && current.AuthType != model.EmailAuthTypeBasic && !result.password {
		return nil, result, invalidEmailProfile("password_required", "password is required")
	}

	return &merged, result, nil
}

func addLeaves(leaves map[string]bool, prefix string) {
	for leaf := range emailProfileLeaves {
		if strings.HasPrefix(leaf, prefix) {
			leaves[leaf] = true
		}
	}
}

// listsUnder reports a writable path under prefix; output-only paths do not count.
func listsUnder(paths []string, prefix string) bool {
	for _, path := range paths {
		if strings.HasPrefix(path, prefix) && !emailProfileOutputOnly[path] {
			return true
		}
	}

	return false
}

func authMethodMismatch() error {
	return invalidEmailProfile("auth_method_mismatch", "update_mask does not match the authentication method")
}
