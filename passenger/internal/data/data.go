package data

import (
	"passenger/internal/conf"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/wire"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(NewData, NewGreeterRepo, NewUserRepo, NewTencentRealNameVerifier, NewShuttleRepo, NewAmapRouteClient, NewAmapDrivingRouteClient, NewCarpoolRepo, NewPaymentSigner)

// Data .
type Data struct {
	realNameVerifier *conf.Data_RealNameVerifier
	amapRoute        *conf.Data_AmapRoute
	carpool          *conf.Data_Carpool
}

// NewData .
func NewData(c *conf.Data) (*Data, func(), error) {
	if c == nil {
		c = &conf.Data{}
	}
	cleanup := func() {
		log.Info("closing the data resources")
	}
	return &Data{
		realNameVerifier: c.RealNameVerifier,
		amapRoute:        c.AmapRoute,
		carpool:          c.Carpool,
	}, cleanup, nil
}
