package grpc_test

import (
	"context"
	"testing"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	"github.com/webitel/webitel-emails/internal/auth"
	handler "github.com/webitel/webitel-emails/internal/handler/grpc"
	"github.com/webitel/webitel-emails/internal/service"
)

// The service refuses a missing profile before it touches any dependency.
func TestUpdateEmailProfileWithoutInput(t *testing.T) {
	server := handler.NewEmailProfileServer(&service.EmailProfileService{})
	ctx := auth.WithSession(context.Background(), &auth.Session{UserID: 70, DomainID: 1})

	_, err := server.UpdateEmailProfile(ctx, &emailpb.UpdateEmailProfileRequest{
		Id:         5,
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	})
	if kiterrors.Code(err) != codes.InvalidArgument || kiterrors.ID(err) != "email.profile.input_required" {
		t.Fatalf("err = %v (id %q)", err, kiterrors.ID(err))
	}
}
