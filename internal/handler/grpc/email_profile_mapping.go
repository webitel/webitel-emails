// Package grpc implements the Email Profile gRPC transport layer.
package grpc

import (
	"slices"
	"time"

	general "github.com/webitel/webitel-emails/api/email"
	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	"github.com/webitel/webitel-emails/internal/model"
)

// emailProfileSecrets are the write-only values of a request profile.
type emailProfileSecrets struct {
	password     string
	clientSecret string
}

func emailProfileFromProto(input *emailpb.EmailProfile) (*model.EmailProfile, emailProfileSecrets) {
	if input == nil {
		return nil, emailProfileSecrets{}
	}

	imap, smtp, auth := input.GetImap(), input.GetSmtp(), input.GetAuth()
	profile := &model.EmailProfile{
		Name:                 input.GetName(),
		Description:          input.GetDescription(),
		Enabled:              input.GetEnabled(),
		EmailAddress:         input.GetEmailAddress(),
		SenderName:           input.GetSenderName(),
		ReplyTo:              input.GetReplyTo(),
		Signature:            input.GetSignature(),
		AllowSend:            input.GetAllowSend(),
		IMAPHost:             imap.GetHost(),
		IMAPPort:             imap.GetPort(),
		IMAPSecurity:         securityFromProto(imap.GetSecurity()),
		Mailbox:              imap.GetMailbox(),
		FetchIntervalSeconds: imap.GetFetchIntervalSec(),
		SMTPHost:             smtp.GetHost(),
		SMTPPort:             smtp.GetPort(),
		SMTPSecurity:         securityFromProto(smtp.GetSecurity()),
		Username:             auth.GetUsername(),
	}
	if flowID := input.GetSchema().GetId(); flowID != 0 {
		profile.FlowID = &flowID
	}

	var secrets emailProfileSecrets
	switch method := auth.GetMethod().(type) {
	case *emailpb.EmailProfile_Auth_Basic_:
		profile.AuthType = model.EmailAuthTypeBasic
		secrets.password = method.Basic.GetPassword()
	case *emailpb.EmailProfile_Auth_Oauth2:
		profile.AuthType = model.EmailAuthTypeOAuth2
		profile.OAuthProvider = providerFromProto(method.Oauth2.GetProvider())
		profile.OAuthClientID = method.Oauth2.GetClientId()
		secrets.clientSecret = method.Oauth2.GetClientSecret()
	}

	return profile, secrets
}

// emailProfileToProto keeps nested groups out of the response unless fields is
// empty or names them, as the store reads only the named columns.
func emailProfileToProto(profile *model.EmailProfile, fields []string) *emailpb.EmailProfile {
	wants := func(name string) bool { return len(fields) == 0 || slices.Contains(fields, name) }

	result := &emailpb.EmailProfile{
		Id:           profile.ID,
		DomainId:     profile.DomainID,
		Name:         profile.Name,
		Description:  profile.Description,
		Enabled:      profile.Enabled,
		EmailAddress: profile.EmailAddress,
		SenderName:   profile.SenderName,
		ReplyTo:      profile.ReplyTo,
		Signature:    profile.Signature,
		AllowSend:    profile.AllowSend,
		CreatedAt:    unixMilli(profile.CreatedAt),
		CreatedBy:    lookupToProto(profile.CreatedBy),
		UpdatedAt:    unixMilli(profile.UpdatedAt),
		UpdatedBy:    lookupToProto(profile.UpdatedBy),
	}
	if profile.FlowID != nil {
		result.Schema = &general.Lookup{Id: *profile.FlowID, Name: profile.FlowName}
	}
	if wants("imap") {
		result.Imap = &emailpb.EmailProfile_ImapServer{
			Host:             profile.IMAPHost,
			Port:             profile.IMAPPort,
			Security:         securityToProto(profile.IMAPSecurity),
			Mailbox:          profile.Mailbox,
			FetchIntervalSec: profile.FetchIntervalSeconds,
		}
	}
	if wants("smtp") {
		result.Smtp = &emailpb.EmailProfile_SmtpServer{
			Host:     profile.SMTPHost,
			Port:     profile.SMTPPort,
			Security: securityToProto(profile.SMTPSecurity),
		}
	}
	if wants("auth") {
		result.Auth = authToProto(profile)
	}
	if wants("connection") {
		result.Connection = &emailpb.EmailProfile_Connection{
			State:           connectionStateToProto(profile.ConnectionState),
			LastSucceededAt: unixMilliValue(profile.LastSuccessfulConnectionAt),
			Error:           model.SafeConnectionError(profile.ConnectionError),
		}
	}

	return result
}

func authToProto(profile *model.EmailProfile) *emailpb.EmailProfile_Auth {
	auth := &emailpb.EmailProfile_Auth{Username: profile.Username}
	switch profile.AuthType {
	case model.EmailAuthTypeBasic:
		auth.Method = &emailpb.EmailProfile_Auth_Basic_{Basic: &emailpb.EmailProfile_Auth_Basic{
			PasswordSet: profile.PasswordSet,
		}}
	case model.EmailAuthTypeOAuth2:
		auth.Method = &emailpb.EmailProfile_Auth_Oauth2{Oauth2: &emailpb.EmailProfile_Auth_OAuth2{
			Provider:        providerToProto(profile.OAuthProvider),
			ClientId:        profile.OAuthClientID,
			ClientSecretSet: profile.OAuthClientSecretSet,
			Connected:       profile.OAuthConnected,
		}}
	}

	return auth
}

func connectionTestResultToProto(result model.EmailConnectionTestResult) *emailpb.EmailConnectionTestResult {
	return &emailpb.EmailConnectionTestResult{
		Success: result.Success,
		ErrorId: result.ErrorID,
	}
}

func providerToProto(value model.EmailOAuthProvider) emailpb.EmailProfile_Auth_OAuth2_Provider {
	switch value {
	case model.EmailOAuthProviderGoogle:
		return emailpb.EmailProfile_Auth_OAuth2_PROVIDER_GOOGLE
	case model.EmailOAuthProviderMicrosoft:
		return emailpb.EmailProfile_Auth_OAuth2_PROVIDER_MICROSOFT
	default:
		return emailpb.EmailProfile_Auth_OAuth2_PROVIDER_UNSPECIFIED
	}
}

func providerFromProto(value emailpb.EmailProfile_Auth_OAuth2_Provider) model.EmailOAuthProvider {
	switch value {
	case emailpb.EmailProfile_Auth_OAuth2_PROVIDER_GOOGLE:
		return model.EmailOAuthProviderGoogle
	case emailpb.EmailProfile_Auth_OAuth2_PROVIDER_MICROSOFT:
		return model.EmailOAuthProviderMicrosoft
	default:
		return ""
	}
}

func securityToProto(value model.EmailConnectionSecurity) emailpb.EmailProfile_Security {
	switch value {
	case model.EmailConnectionSecurityTLS:
		return emailpb.EmailProfile_SECURITY_TLS
	case model.EmailConnectionSecurityStartTLS:
		return emailpb.EmailProfile_SECURITY_STARTTLS
	default:
		return emailpb.EmailProfile_SECURITY_UNSPECIFIED
	}
}

func securityFromProto(value emailpb.EmailProfile_Security) model.EmailConnectionSecurity {
	switch value {
	case emailpb.EmailProfile_SECURITY_TLS:
		return model.EmailConnectionSecurityTLS
	case emailpb.EmailProfile_SECURITY_STARTTLS:
		return model.EmailConnectionSecurityStartTLS
	default:
		return ""
	}
}

func connectionStateToProto(value model.EmailConnectionState) emailpb.EmailProfile_Connection_State {
	switch value {
	case model.EmailConnectionStateIdle:
		return emailpb.EmailProfile_Connection_STATE_IDLE
	case model.EmailConnectionStateReady:
		return emailpb.EmailProfile_Connection_STATE_READY
	case model.EmailConnectionStateError:
		return emailpb.EmailProfile_Connection_STATE_ERROR
	case model.EmailConnectionStateReauthorizationRequired:
		return emailpb.EmailProfile_Connection_STATE_REAUTHORIZATION_REQUIRED
	default:
		return emailpb.EmailProfile_Connection_STATE_UNSPECIFIED
	}
}

func lookupToProto(value *model.Lookup) *general.Lookup {
	if value == nil {
		return nil
	}

	return &general.Lookup{Id: value.ID, Name: value.Name}
}

func unixMilli(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}

	return value.UnixMilli()
}

func unixMilliValue(value *time.Time) int64 {
	if value == nil {
		return 0
	}

	return unixMilli(*value)
}
