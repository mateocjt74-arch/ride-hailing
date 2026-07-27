package server

import (
	carpoolv1 "passenger/api/carpool/v1"
	v1 "passenger/api/helloworld/v1"
	shuttlev1 "passenger/api/shuttle/v1"
	userv1 "passenger/api/user/v1"
	"passenger/internal/conf"
	"passenger/internal/handler"
	"passenger/internal/service"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	"github.com/go-kratos/kratos/v2/transport/grpc"
)

// NewGRPCServer new a gRPC server.
func NewGRPCServer(c *conf.Server, greeter *service.GreeterService, userHandler *handler.UserHandler, shuttleHandler *handler.ShuttleHandler, carpoolHandler *handler.CarpoolHandler, logger log.Logger) *grpc.Server {
	var opts = []grpc.ServerOption{
		grpc.Middleware(
			recovery.Recovery(),
		),
	}
	if c.Grpc.Network != "" {
		opts = append(opts, grpc.Network(c.Grpc.Network))
	}
	if c.Grpc.Addr != "" {
		opts = append(opts, grpc.Address(c.Grpc.Addr))
	}
	if c.Grpc.Timeout != nil {
		opts = append(opts, grpc.Timeout(c.Grpc.Timeout.AsDuration()))
	}
	srv := grpc.NewServer(opts...)
	v1.RegisterGreeterServer(srv, greeter)
	userv1.RegisterUserServer(srv, userHandler)
	shuttlev1.RegisterShuttleServer(srv, shuttleHandler)
	carpoolv1.RegisterCarpoolServer(srv, carpoolHandler)
	return srv
}
