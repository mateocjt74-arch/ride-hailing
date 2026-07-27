package handler

import (
	"context"

	pb "passenger/api/shuttle/v1"
	"passenger/internal/service"
)

// ShuttleHandler forwards shuttle transport requests to the service layer.
type ShuttleHandler struct {
	pb.UnimplementedShuttleServer

	shuttleService *service.ShuttleService
}

// NewShuttleHandler creates a shuttle transport handler.
func NewShuttleHandler(shuttleService *service.ShuttleService) *ShuttleHandler {
	return &ShuttleHandler{shuttleService: shuttleService}
}

func (h *ShuttleHandler) ListRoutes(ctx context.Context, req *pb.ListRoutesRequest) (*pb.ListRoutesReply, error) {
	return h.shuttleService.ListRoutes(ctx, req)
}

func (h *ShuttleHandler) GetRoute(ctx context.Context, req *pb.GetRouteRequest) (*pb.GetRouteReply, error) {
	return h.shuttleService.GetRoute(ctx, req)
}

func (h *ShuttleHandler) ListRouteTrips(ctx context.Context, req *pb.ListRouteTripsRequest) (*pb.ListRouteTripsReply, error) {
	return h.shuttleService.ListRouteTrips(ctx, req)
}

func (h *ShuttleHandler) GetTrip(ctx context.Context, req *pb.GetTripRequest) (*pb.GetTripReply, error) {
	return h.shuttleService.GetTrip(ctx, req)
}
