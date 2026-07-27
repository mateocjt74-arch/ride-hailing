package handler

import (
	"context"

	pb "passenger/api/user/v1"
	"passenger/internal/service"
)

// UserHandler forwards transport requests to the user service.
type UserHandler struct {
	pb.UnimplementedUserServer

	userService *service.UserService
}

// NewUserHandler creates a user transport handler.
func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func (h *UserHandler) GetRealNameStatus(ctx context.Context, req *pb.GetRealNameStatusRequest) (*pb.GetRealNameStatusReply, error) {
	return h.userService.GetRealNameStatus(ctx, req)
}

func (h *UserHandler) SubmitRealName(ctx context.Context, req *pb.SubmitRealNameRequest) (*pb.SubmitRealNameReply, error) {
	return h.userService.SubmitRealName(ctx, req)
}
