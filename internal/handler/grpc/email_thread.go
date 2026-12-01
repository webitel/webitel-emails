package grpc

import (
	"context"

	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	"github.com/webitel/webitel-emails/internal/auth"
	"github.com/webitel/webitel-emails/internal/service"
)

// EmailThreadServer exposes Email Threads: reading them and the manual contact
// decisions of their agent.
type EmailThreadServer struct {
	emailpb.UnimplementedEmailThreadServiceServer

	service *service.EmailThreadService
	reads   *service.EmailThreadReadService
}

var _ emailpb.EmailThreadServiceServer = (*EmailThreadServer)(nil)

// NewEmailThreadServer creates the Email Thread gRPC handler.
func NewEmailThreadServer(
	threadService *service.EmailThreadService,
	readService *service.EmailThreadReadService,
) *EmailThreadServer {
	return &EmailThreadServer{service: threadService, reads: readService}
}

// ListEmailThreads returns one page of the caller's Threads.
func (s *EmailThreadServer) ListEmailThreads(
	ctx context.Context,
	req *emailpb.ListEmailThreadsRequest,
) (*emailpb.ListEmailThreadsResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}
	listRequest, err := threadListRequestFromProto(req)
	if err != nil {
		return nil, err
	}

	views, next, err := s.reads.ListThreads(ctx, session.DomainID, session.UserID, listRequest)
	if err != nil {
		return nil, err
	}

	items := make([]*emailpb.EmailThread, 0, len(views))
	for _, view := range views {
		items = append(items, emailThreadToProto(view))
	}

	return &emailpb.ListEmailThreadsResponse{Items: items, Next: next}, nil
}

// GetEmailThread returns one Thread the caller may see.
func (s *EmailThreadServer) GetEmailThread(
	ctx context.Context,
	req *emailpb.GetEmailThreadRequest,
) (*emailpb.GetEmailThreadResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	view, err := s.reads.LocateThread(ctx, session.DomainID, session.UserID, req.GetThreadId())
	if err != nil {
		return nil, err
	}

	return &emailpb.GetEmailThreadResponse{EmailThread: emailThreadToProto(view)}, nil
}

// ListEmailThreadMessages returns one page of the emails of a Thread the caller
// may see.
func (s *EmailThreadServer) ListEmailThreadMessages(
	ctx context.Context,
	req *emailpb.ListEmailThreadMessagesRequest,
) (*emailpb.ListEmailThreadMessagesResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}
	desc, err := messageOrderFromProto(req.GetOrder())
	if err != nil {
		return nil, err
	}

	messages, nextCursor, err := s.reads.ListMessages(ctx, session.DomainID, session.UserID, service.EmailMessageListRequest{
		ThreadID: req.GetThreadId(),
		Size:     req.GetSize(),
		Cursor:   req.GetCursor(),
		Desc:     desc,
	})
	if err != nil {
		return nil, err
	}

	items := make([]*emailpb.EmailMessage, 0, len(messages))
	for _, message := range messages {
		items = append(items, emailMessageToProto(message))
	}

	return &emailpb.ListEmailThreadMessagesResponse{Items: items, Next: nextCursor != "", NextCursor: nextCursor}, nil
}

// GetEmailAttachmentLink returns a short-lived download link to a stored
// attachment of an email the caller may see. The link is never logged.
func (s *EmailThreadServer) GetEmailAttachmentLink(
	ctx context.Context,
	req *emailpb.GetEmailAttachmentLinkRequest,
) (*emailpb.GetEmailAttachmentLinkResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	link, expiresAt, err := s.reads.AttachmentLink(
		ctx, session.DomainID, session.UserID, req.GetThreadId(), req.GetMessageId(), req.GetAttachmentId(),
	)
	if err != nil {
		return nil, err
	}

	return &emailpb.GetEmailAttachmentLinkResponse{Url: link, ExpiresAt: unixMilli(expiresAt)}, nil
}

// ListEmailThreadActions returns one page of the recorded transitions of a Thread
// the caller may see.
func (s *EmailThreadServer) ListEmailThreadActions(
	ctx context.Context,
	req *emailpb.ListEmailThreadActionsRequest,
) (*emailpb.ListEmailThreadActionsResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	actions, nextCursor, err := s.reads.ListActions(ctx, session.DomainID, session.UserID, service.EmailThreadActionListRequest{
		ThreadID: req.GetThreadId(),
		Size:     req.GetSize(),
		Cursor:   req.GetCursor(),
	})
	if err != nil {
		return nil, err
	}

	items := make([]*emailpb.EmailThreadAction, 0, len(actions))
	for _, action := range actions {
		items = append(items, emailThreadActionToProto(action))
	}

	return &emailpb.ListEmailThreadActionsResponse{Items: items, Next: nextCursor != "", NextCursor: nextCursor}, nil
}

// GetEmailThreadMessage returns one email of a Thread the caller may see.
func (s *EmailThreadServer) GetEmailThreadMessage(
	ctx context.Context,
	req *emailpb.GetEmailThreadMessageRequest,
) (*emailpb.GetEmailThreadMessageResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	message, err := s.reads.LocateMessage(ctx, session.DomainID, session.UserID, req.GetThreadId(), req.GetMessageId())
	if err != nil {
		return nil, err
	}

	return &emailpb.GetEmailThreadMessageResponse{EmailMessage: emailMessageToProto(message)}, nil
}

// BindEmailThreadContact links a Thread to an existing Contact of the caller's domain.
func (s *EmailThreadServer) BindEmailThreadContact(
	ctx context.Context,
	req *emailpb.BindEmailThreadContactRequest,
) (*emailpb.BindEmailThreadContactResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	if err := s.service.BindContact(
		ctx,
		session.DomainID,
		session.UserID,
		req.GetThreadId(),
		req.GetContactId(),
	); err != nil {
		return nil, err
	}

	return &emailpb.BindEmailThreadContactResponse{}, nil
}

// UnbindEmailThreadContact removes the Contact selected for a Thread.
func (s *EmailThreadServer) UnbindEmailThreadContact(
	ctx context.Context,
	req *emailpb.UnbindEmailThreadContactRequest,
) (*emailpb.UnbindEmailThreadContactResponse, error) {
	session, err := emailThreadSession(ctx)
	if err != nil {
		return nil, err
	}

	if err := s.service.UnbindContact(ctx, session.DomainID, session.UserID, req.GetThreadId()); err != nil {
		return nil, err
	}

	return &emailpb.UnbindEmailThreadContactResponse{}, nil
}

func emailThreadSession(ctx context.Context) (*auth.Session, error) {
	session, ok := auth.FromContext(ctx)
	if !ok {
		return nil, kiterrors.Unauthenticated(
			"unauthorized",
			kiterrors.WithID("email.thread.auth.session_missing"),
		)
	}

	return session, nil
}
