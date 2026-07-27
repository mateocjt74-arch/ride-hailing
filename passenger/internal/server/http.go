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
	"github.com/go-kratos/kratos/v2/transport/http"
)

// NewHTTPServer new an HTTP server.
func NewHTTPServer(c *conf.Server, greeter *service.GreeterService, userHandler *handler.UserHandler, shuttleHandler *handler.ShuttleHandler, carpoolHandler *handler.CarpoolHandler, logger log.Logger) *http.Server {
	var opts = []http.ServerOption{
		http.Middleware(
			recovery.Recovery(),
		),
	}
	if c.Http.Network != "" {
		opts = append(opts, http.Network(c.Http.Network))
	}
	if c.Http.Addr != "" {
		opts = append(opts, http.Address(c.Http.Addr))
	}
	if c.Http.Timeout != nil {
		opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
	}
	srv := http.NewServer(opts...)
	v1.RegisterGreeterHTTPServer(srv, greeter)
	userv1.RegisterUserHTTPServer(srv, userHandler)
	shuttlev1.RegisterShuttleHTTPServer(srv, shuttleHandler)
	carpoolv1.RegisterCarpoolHTTPServer(srv, carpoolHandler)
	return srv
}
