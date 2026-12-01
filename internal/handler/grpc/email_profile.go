package grpc

import (
	"context"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"
	"google.golang.org/protobuf/reflect/protoreflect"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	"github.com/webitel/webitel-emails/internal/auth"
	"github.com/webitel/webitel-emails/internal/model"
	"github.com/webitel/webitel-emails/internal/service"
)

// EmailProfileServer exposes Email Profile use cases over gRPC.
type EmailProfileServer struct {
	emailpb.UnimplementedEmailProfileServiceServer

	service *service.EmailProfileService
}

var _ emailpb.EmailProfileServiceServer = (*EmailProfileServer)(nil)

// NewEmailProfileServer creates an Email Profile gRPC handler.
func NewEmailProfileServer(profileService *service.EmailProfileService) *EmailProfileServer {
	return &EmailProfileServer{service: profileService}
}

// ListEmailProfiles returns one page of profiles from the caller's domain.
func (s *EmailProfileServer) ListEmailProfiles(
	ctx context.Context,
	req *emailpb.ListEmailProfilesRequest,
) (*emailpb.ListEmailProfilesResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileFields(req.GetFields()); err != nil {
		return nil, err
	}

	profiles, next, err := s.service.List(ctx, session.DomainID, model.EmailProfileFilter{
		Page:   req.GetPage(),
		Size:   req.GetSize(),
		Query:  req.GetQ(),
		Sort:   req.GetSort(),
		Fields: req.GetFields(),
	})
	if err != nil {
		return nil, err
	}

	items := make([]*emailpb.EmailProfile, 0, len(profiles))
	for _, profile := range profiles {
		items = append(items, emailProfileToProto(profile, req.GetFields()))
	}

	return &emailpb.ListEmailProfilesResponse{Items: items, Next: next}, nil
}

// GetEmailProfile returns a profile from the caller's domain.
func (s *EmailProfileServer) GetEmailProfile(
	ctx context.Context,
	req *emailpb.GetEmailProfileRequest,
) (*emailpb.GetEmailProfileResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}
	if err := validateEmailProfileFields(req.GetFields()); err != nil {
		return nil, err
	}

	profile, err := s.service.Get(ctx, session.DomainID, req.GetId(), req.GetFields())
	if err != nil {
		return nil, err
	}

	return &emailpb.GetEmailProfileResponse{EmailProfile: emailProfileToProto(profile, req.GetFields())}, nil
}

// CreateEmailProfile creates a profile in the caller's domain.
func (s *EmailProfileServer) CreateEmailProfile(
	ctx context.Context,
	req *emailpb.CreateEmailProfileRequest,
) (*emailpb.CreateEmailProfileResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileGroups(req.GetEmailProfile()); err != nil {
		return nil, err
	}

	profile, secrets := emailProfileFromProto(req.GetEmailProfile())
	created, err := s.service.Create(ctx, service.CreateEmailProfileInput{
		DomainID:          session.DomainID,
		UserID:            session.UserID,
		Profile:           profile,
		Password:          secrets.password,
		OAuthClientSecret: secrets.clientSecret,
	})
	if err != nil {
		return nil, err
	}

	return &emailpb.CreateEmailProfileResponse{EmailProfile: emailProfileToProto(created, nil)}, nil
}

// UpdateEmailProfile changes the profile fields listed in update_mask.
func (s *EmailProfileServer) UpdateEmailProfile(
	ctx context.Context,
	req *emailpb.UpdateEmailProfileRequest,
) (*emailpb.UpdateEmailProfileResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}
	if req.GetUpdateMask() == nil {
		return nil, invalidEmailProfileRequest("update_mask_required", "update_mask is required")
	}

	profile, secrets := emailProfileFromProto(req.GetEmailProfile())
	updated, err := s.service.Update(ctx, service.UpdateEmailProfileInput{
		DomainID:          session.DomainID,
		UserID:            session.UserID,
		ID:                req.GetId(),
		Profile:           profile,
		Paths:             req.GetUpdateMask().GetPaths(),
		Password:          secrets.password,
		OAuthClientSecret: secrets.clientSecret,
	})
	if err != nil {
		return nil, err
	}

	return &emailpb.UpdateEmailProfileResponse{EmailProfile: emailProfileToProto(updated, nil)}, nil
}

// DeleteEmailProfile removes a profile from the caller's domain.
func (s *EmailProfileServer) DeleteEmailProfile(
	ctx context.Context,
	req *emailpb.DeleteEmailProfileRequest,
) (*emailpb.DeleteEmailProfileResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}

	if _, err := s.service.Delete(ctx, session.DomainID, req.GetId()); err != nil {
		return nil, err
	}

	return &emailpb.DeleteEmailProfileResponse{}, nil
}

// TestEmailProfile validates the saved IMAP and SMTP connection settings.
func (s *EmailProfileServer) TestEmailProfile(
	ctx context.Context,
	req *emailpb.TestEmailProfileRequest,
) (*emailpb.TestEmailProfileResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}

	result, err := s.service.Test(ctx, session.DomainID, req.GetId())
	if err != nil {
		return nil, err
	}

	return &emailpb.TestEmailProfileResponse{
		Imap: connectionTestResultToProto(result.IMAP),
		Smtp: connectionTestResultToProto(result.SMTP),
	}, nil
}

// StartEmailProfileOAuth returns the provider authorization URL for a profile.
func (s *EmailProfileServer) StartEmailProfileOAuth(
	ctx context.Context,
	req *emailpb.StartEmailProfileOAuthRequest,
) (*emailpb.StartEmailProfileOAuthResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}

	result, err := s.service.BeginOAuth(ctx, session.DomainID, session.UserID, req.GetId())
	if err != nil {
		return nil, err
	}

	return &emailpb.StartEmailProfileOAuthResponse{
		AuthUrl: result.AuthURL,
		State:   result.State,
	}, nil
}

// CompleteEmailProfileOAuth stores the authorization result for a profile.
func (s *EmailProfileServer) CompleteEmailProfileOAuth(
	ctx context.Context,
	req *emailpb.CompleteEmailProfileOAuthRequest,
) (*emailpb.CompleteEmailProfileOAuthResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}

	profile, err := s.service.CompleteOAuth(
		ctx,
		session.DomainID,
		session.UserID,
		req.GetId(),
		req.GetCode(),
		req.GetState(),
	)
	if err != nil {
		return nil, err
	}

	return &emailpb.CompleteEmailProfileOAuthResponse{EmailProfile: emailProfileToProto(profile, nil)}, nil
}

// DisconnectEmailProfileOAuth clears a profile's stored OAuth authorization.
func (s *EmailProfileServer) DisconnectEmailProfileOAuth(
	ctx context.Context,
	req *emailpb.DisconnectEmailProfileOAuthRequest,
) (*emailpb.DisconnectEmailProfileOAuthResponse, error) {
	session, err := emailProfileSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateEmailProfileID(req.GetId()); err != nil {
		return nil, err
	}

	profile, err := s.service.DisconnectOAuth(ctx, session.DomainID, req.GetId())
	if err != nil {
		return nil, err
	}

	return &emailpb.DisconnectEmailProfileOAuthResponse{EmailProfile: emailProfileToProto(profile, nil)}, nil
}

// validateEmailProfileGroups requires the servers and an authentication method on create.
func validateEmailProfileGroups(profile *emailpb.EmailProfile) error {
	switch {
	case profile.GetImap() == nil:
		return invalidEmailProfileRequest("imap_required", "imap is required")
	case profile.GetSmtp() == nil:
		return invalidEmailProfileRequest("smtp_required", "smtp is required")
	case profile.GetAuth().GetMethod() == nil:
		return invalidEmailProfileRequest("auth_method_required", "authentication method is required")
	default:
		return nil
	}
}

// validateEmailProfileFields accepts only top-level field names of EmailProfile.
func validateEmailProfileFields(fields []string) error {
	known := (&emailpb.EmailProfile{}).ProtoReflect().Descriptor().Fields()
	for _, name := range fields {
		if known.ByName(protoreflect.Name(name)) == nil {
			return invalidEmailProfileRequest("fields_invalid", "unknown field "+name)
		}
	}

	return nil
}

func invalidEmailProfileRequest(id, message string) error {
	return kiterrors.InvalidArgument(message, kiterrors.WithID("email.profile."+id))
}

func emailProfileSession(ctx context.Context) (*auth.Session, error) {
	session, ok := auth.FromContext(ctx)
	if !ok {
		return nil, kiterrors.Unauthenticated(
			"unauthorized",
			kiterrors.WithID("email.profile.auth.session_missing"),
		)
	}

	return session, nil
}

func validateEmailProfileID(id int64) error {
	if id <= 0 {
		return kiterrors.InvalidArgument(
			"email profile id is required",
			kiterrors.WithID("email.profile.id_required"),
		)
	}

	return nil
}
