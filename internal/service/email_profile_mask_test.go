package service

import (
	"testing"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"
	"google.golang.org/protobuf/reflect/protoreflect"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	"github.com/webitel/webitel-emails/internal/model"
)

func basicProfile() *model.EmailProfile {
	return &model.EmailProfile{
		ID: 1, Name: "Support", Username: "old", AuthType: model.EmailAuthTypeBasic,
		IMAPHost: "imap.old", SMTPHost: "smtp.old",
	}
}

func allowSendProfile() *model.EmailProfile {
	p := basicProfile()
	p.AllowSend = true
	return p
}

func oauthProfile() *model.EmailProfile {
	p := basicProfile()
	p.AuthType, p.OAuthProvider, p.OAuthClientID = model.EmailAuthTypeOAuth2, model.EmailOAuthProviderGoogle, "client"
	return p
}

func TestApplyEmailProfileMask(t *testing.T) {
	oauthPatch := &model.EmailProfile{
		Username: "new", AuthType: model.EmailAuthTypeOAuth2,
		OAuthProvider: model.EmailOAuthProviderMicrosoft, OAuthClientID: "other", IMAPHost: "imap.new",
	}
	cases := map[string]struct {
		current, patch *model.EmailProfile
		paths          []string
		errID          string
		check          func(*model.EmailProfile, emailProfilePatch) bool
	}{
		"username only": {basicProfile(), &model.EmailProfile{Username: "new"}, []string{"auth.username"}, "",
			func(p *model.EmailProfile, s emailProfilePatch) bool {
				return p.Username == "new" && p.AuthType == model.EmailAuthTypeBasic && p.IMAPHost == "imap.old" && !s.password
			}},
		"basic with oauth2 leaf":          {basicProfile(), oauthPatch, []string{"auth.oauth2.client_id"}, "email.profile.auth_method_mismatch", nil},
		"switch to oauth2 without secret": {basicProfile(), oauthPatch, []string{"auth.oauth2"}, "email.profile.oauth_client_secret_required", nil},
		"switch to oauth2": {basicProfile(), oauthPatch, []string{"auth.oauth2", "auth.oauth2.client_secret"}, "",
			func(p *model.EmailProfile, s emailProfilePatch) bool {
				return p.AuthType == model.EmailAuthTypeOAuth2 && p.OAuthClientID == "other" && p.Username == "old" && s.clientSecret
			}},
		"switch by auth": {basicProfile(), oauthPatch, []string{"auth", "auth.oauth2.client_secret"}, "",
			func(p *model.EmailProfile, _ emailProfilePatch) bool {
				return p.AuthType == model.EmailAuthTypeOAuth2 && p.Username == "new"
			}},
		"oauth2 client id needs secret":  {oauthProfile(), oauthPatch, []string{"auth.oauth2.client_id"}, "email.profile.oauth_client_secret_required", nil},
		"oauth2 same client":             {oauthProfile(), &model.EmailProfile{OAuthClientID: "client"}, []string{"auth.oauth2.client_id"}, "", nil},
		"switch to basic needs password": {oauthProfile(), &model.EmailProfile{AuthType: model.EmailAuthTypeBasic}, []string{"auth.basic"}, "email.profile.password_required", nil},
		"switch to basic clears oauth": {oauthProfile(), &model.EmailProfile{AuthType: model.EmailAuthTypeBasic}, []string{"auth.basic", "auth.basic.password"}, "",
			func(p *model.EmailProfile, s emailProfilePatch) bool {
				return p.AuthType == model.EmailAuthTypeBasic && p.OAuthClientID == "" && s.password
			}},
		"star to basic needs password": {oauthProfile(), &model.EmailProfile{AuthType: model.EmailAuthTypeBasic}, []string{"*"}, "email.profile.password_required", nil},
		"star keeps secrets": {basicProfile(), &model.EmailProfile{Username: "new", AuthType: model.EmailAuthTypeBasic, IMAPHost: "imap.new"}, []string{"*"}, "",
			func(p *model.EmailProfile, s emailProfilePatch) bool {
				return p.IMAPHost == "imap.new" && p.Name == "" && !s.password && !s.clientSecret
			}},
		"star needs method": {basicProfile(), &model.EmailProfile{}, []string{"*"}, "email.profile.auth_method_required", nil},
		"parent imap": {basicProfile(), oauthPatch, []string{"imap"}, "",
			func(p *model.EmailProfile, _ emailProfilePatch) bool {
				return p.IMAPHost == "imap.new" && p.SMTPHost == "smtp.old"
			}},
		"password on oauth2": {oauthProfile(), &model.EmailProfile{}, []string{"auth.basic.password"}, "email.profile.auth_method_mismatch", nil},
		"output only ignored": {basicProfile(), &model.EmailProfile{}, []string{"connection.state", "auth.oauth2.connected"}, "",
			func(p *model.EmailProfile, s emailProfilePatch) bool { return p.Username == "old" && s.empty }},
		"lookup subfields ignored": {basicProfile(), &model.EmailProfile{}, []string{"created_by.id", "updated_by.name"}, "",
			func(_ *model.EmailProfile, s emailProfilePatch) bool { return s.empty }},
		"allow_send kept by other paths": {allowSendProfile(), &model.EmailProfile{Name: "New"}, []string{"name"}, "",
			func(p *model.EmailProfile, _ emailProfilePatch) bool { return p.AllowSend && p.Name == "New" }},
		"allow_send by its path": {allowSendProfile(), &model.EmailProfile{}, []string{"allow_send"}, "",
			func(p *model.EmailProfile, _ emailProfilePatch) bool { return !p.AllowSend }},
		"unknown": {basicProfile(), &model.EmailProfile{}, []string{"imap_host"}, "email.profile.update_mask_invalid", nil},
	}
	for name, c := range cases {
		merged, secrets, err := applyEmailProfileMask(c.current, c.patch, c.paths)
		if c.errID != "" {
			if kiterrors.ID(err) != c.errID {
				t.Errorf("%s: err = %v, want %s", name, err, c.errID)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if c.check != nil && !c.check(merged, secrets) {
			t.Errorf("%s: merged = %+v, secrets = %+v", name, merged, secrets)
		}
	}
}

// Every path of the API resource is either applied or ignored, never unknown.
func TestApplyEmailProfileMaskKnowsEveryPath(t *testing.T) {
	var paths []string
	var walk func(prefix string, fields protoreflect.FieldDescriptors)
	walk = func(prefix string, fields protoreflect.FieldDescriptors) {
		for i := range fields.Len() {
			field := fields.Get(i)
			path := prefix + string(field.Name())
			paths = append(paths, path)
			if field.Message() != nil {
				walk(path+".", field.Message().Fields())
			}
		}
	}
	walk("", (&emailpb.EmailProfile{}).ProtoReflect().Descriptor().Fields())

	for _, path := range paths {
		_, _, err := applyEmailProfileMask(basicProfile(), basicProfile(), []string{path, "auth.basic.password"})
		if kiterrors.ID(err) == "email.profile.update_mask_invalid" {
			t.Errorf("path %s is unknown to the mask", path)
		}
	}
}
