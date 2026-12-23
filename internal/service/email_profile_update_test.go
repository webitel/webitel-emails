package service

import (
	"context"
	"testing"
	"time"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/webitel-emails/internal/model"
	"github.com/webitel/webitel-emails/internal/store"
)

// versionedProfileStore fails the first stale updates as the store does when
// another instance wrote the profile after it was read.
type versionedProfileStore struct {
	store.EmailProfileStore
	stale, locates, updates int
}

func (s *versionedProfileStore) Locate(context.Context, int64, int64) (*model.EmailProfile, error) {
	s.locates++
	p := basicProfile()
	p.EmailAddress, p.IMAPPort, p.SMTPPort = "support@example.com", 993, 465
	p.IMAPSecurity, p.SMTPSecurity = model.EmailConnectionSecurityTLS, model.EmailConnectionSecurityTLS
	p.UpdatedAt = time.Unix(int64(s.locates), 0)

	return p, nil
}

func (s *versionedProfileStore) Update(_ context.Context, params store.UpdateEmailProfileParams) (*model.EmailProfile, error) {
	s.updates++
	if s.updates <= s.stale {
		return nil, kiterrors.NotFound("stale", kiterrors.WithID("store.email_profile.not_found"))
	}
	if !params.Version.Equal(time.Unix(int64(s.locates), 0)) {
		return nil, kiterrors.Internal("version is not the last read")
	}

	return params.Profile, nil
}

func TestEmailProfileUpdateRereadsStaleVersion(t *testing.T) {
	input := UpdateEmailProfileInput{DomainID: 1, ID: 1, Profile: &model.EmailProfile{Name: "New"}, Paths: []string{"name"}}

	fake := &versionedProfileStore{stale: 1}
	updated, err := (&EmailProfileService{store: fake}).Update(context.Background(), input)
	if err != nil || updated.Name != "New" || fake.locates != 2 {
		t.Fatalf("retry: profile = %+v, err = %v, locates = %d", updated, err, fake.locates)
	}

	fake = &versionedProfileStore{stale: emailProfileUpdateAttempts}
	if _, err := (&EmailProfileService{store: fake}).Update(context.Background(), input); kiterrors.ID(err) != "email.profile.update_conflict" {
		t.Fatalf("conflict: err = %v", err)
	}

	fake = &versionedProfileStore{}
	input.Paths = []string{"connection.state"}
	if _, err := (&EmailProfileService{store: fake}).Update(context.Background(), input); err != nil || fake.updates != 0 {
		t.Fatalf("output only: err = %v, updates = %d", err, fake.updates)
	}
}
