package grpc

import (
	"go.uber.org/fx"

	emailpb "github.com/webitel/webitel-emails/api/email/v1"
	grpcserver "github.com/webitel/webitel-emails/infra/server/grpc"
)

// Module provides and registers public gRPC handlers.
var Module = fx.Module(
	"grpc_handler",
	fx.Provide(
		NewEmailProfileServer,
		NewEmailThreadServer,
	),
	fx.Invoke(
		RegisterEmailProfileServer,
		RegisterEmailThreadServer,
	),
)

// RegisterEmailProfileServer registers the Email Profile API before the gRPC server starts.
func RegisterEmailProfileServer(server *grpcserver.Server, service *EmailProfileServer) {
	emailpb.RegisterEmailProfileServiceServer(server.Server, service)
}

// RegisterEmailThreadServer registers the Email Thread API before the gRPC server starts.
func RegisterEmailThreadServer(server *grpcserver.Server, service *EmailThreadServer) {
	emailpb.RegisterEmailThreadServiceServer(server.Server, service)
}
