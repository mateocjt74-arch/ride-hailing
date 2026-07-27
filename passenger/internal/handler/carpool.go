package handler

import (
	"context"

	pb "passenger/api/carpool/v1"
	"passenger/internal/service"
)

// CarpoolHandler forwards carpool transport requests to the service layer.
type CarpoolHandler struct {
	pb.UnimplementedCarpoolServer

	carpoolService *service.CarpoolService
}

// NewCarpoolHandler creates a carpool transport handler.
func NewCarpoolHandler(carpoolService *service.CarpoolService) *CarpoolHandler {
	return &CarpoolHandler{carpoolService: carpoolService}
}

func (h *CarpoolHandler) ConfirmOrder(ctx context.Context, req *pb.ConfirmOrderRequest) (*pb.ConfirmOrderReply, error) {
	return h.carpoolService.ConfirmOrder(ctx, req)
}

func (h *CarpoolHandler) CreateOrder(ctx context.Context, req *pb.CreateOrderRequest) (*pb.CreateOrderReply, error) {
	return h.carpoolService.CreateOrder(ctx, req)
}

func (h *CarpoolHandler) GetOrder(ctx context.Context, req *pb.GetOrderRequest) (*pb.GetOrderReply, error) {
	return h.carpoolService.GetOrder(ctx, req)
}

func (h *CarpoolHandler) PayOrder(ctx context.Context, req *pb.PayOrderRequest) (*pb.PayOrderReply, error) {
	return h.carpoolService.PayOrder(ctx, req)
}

func (h *CarpoolHandler) CompleteOrder(ctx context.Context, req *pb.CompleteOrderRequest) (*pb.CompleteOrderReply, error) {
	return h.carpoolService.CompleteOrder(ctx, req)
}

func (h *CarpoolHandler) ShareOrder(ctx context.Context, req *pb.ShareOrderRequest) (*pb.ShareOrderReply, error) {
	return h.carpoolService.ShareOrder(ctx, req)
}

func (h *CarpoolHandler) SOSOrder(ctx context.Context, req *pb.SOSOrderRequest) (*pb.SOSOrderReply, error) {
	return h.carpoolService.SOSOrder(ctx, req)
}

func (h *CarpoolHandler) ReviewOrder(ctx context.Context, req *pb.ReviewOrderRequest) (*pb.ReviewOrderReply, error) {
	return h.carpoolService.ReviewOrder(ctx, req)
}
