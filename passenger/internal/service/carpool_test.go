package service

import (
	"context"
	"io"
	"testing"
	"time"

	v1 "passenger/api/carpool/v1"
	"passenger/internal/conf"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeDrivingRouteClient struct {
	route *data.DrivingRoute
}

func (c fakeDrivingRouteClient) BuildDrivingRoute(ctx context.Context, start data.Location, end data.Location) (*data.DrivingRoute, error) {
	if c.route != nil {
		return c.route, nil
	}
	return &data.DrivingRoute{
		DistanceMeters:  10000,
		DurationSeconds: 1200,
		Polyline:        "116.481028,39.989643;116.457580,39.908498",
	}, nil
}

func newTestCarpoolService(t *testing.T, realNameRequired bool) (*CarpoolService, data.UserRepo) {
	t.Helper()
	logger := log.NewStdLogger(io.Discard)
	dataConf := &conf.Data{
		Carpool: &conf.Data_Carpool{
			PassengerRealNameRequired:  realNameRequired,
			PayTimeoutMinutes:          15,
			BasePrice:                  5,
			PricePerKm:                 1.5,
			DiscountPassengerThreshold: 4,
			DiscountRate:               0.9,
			RuleVersion:                "test-v1",
			InsuranceNotice:            "insurance notice",
			ShareBaseUrl:               "https://share.example.com/carpool",
		},
		RealNameVerifier: &conf.Data_RealNameVerifier{EncryptionKey: "test-carpool-user-key"},
	}
	dataIns, cleanup, err := data.NewData(dataConf)
	if err != nil {
		t.Fatalf("NewData() error = %v", err)
	}
	t.Cleanup(cleanup)
	userRepo := data.NewUserRepo(dataIns, logger)
	service := NewCarpoolService(
		data.NewCarpoolRepo(dataIns, logger),
		userRepo,
		fakeDrivingRouteClient{},
		data.NewPaymentSigner(dataIns, logger),
		dataConf,
		logger,
	)
	return service, userRepo
}

func verifiedPassenger(t *testing.T, repo data.UserRepo, passengerID string) {
	t.Helper()
	now := time.Now()
	if _, err := repo.SaveRealName(context.Background(), &data.PassengerRealName{
		PassengerID: passengerID,
		RealName:    "张三",
		IDCardNo:    "110101199003071234",
		Status:      data.RealNameStatusVerified,
		VerifiedAt:  &now,
	}); err != nil {
		t.Fatalf("SaveRealName() error = %v", err)
	}
}

func validConfirmRequest(passengerID string) *v1.ConfirmOrderRequest {
	return &v1.ConfirmOrderRequest{
		PassengerId:         passengerID,
		Start:               &v1.Location{Address: "软件园", City: "北京", Longitude: 116.481028, Latitude: 39.989643},
		End:                 &v1.Location{Address: "国贸", City: "北京", Longitude: 116.45758, Latitude: 39.908498},
		DepartureMode:       v1.DepartureMode_DEPARTURE_MODE_IMMEDIATE,
		SpecialRequirements: []string{"baby_seat", "pet"},
		PassengerCount:      4,
	}
}

func validCreateRequest(passengerID string) *v1.CreateOrderRequest {
	req := validConfirmRequest(passengerID)
	return &v1.CreateOrderRequest{
		PassengerId:         req.GetPassengerId(),
		Start:               req.GetStart(),
		End:                 req.GetEnd(),
		DepartureMode:       req.GetDepartureMode(),
		DepartureTime:       req.GetDepartureTime(),
		SpecialRequirements: req.GetSpecialRequirements(),
		PassengerCount:      req.GetPassengerCount(),
		InsuranceConfirmed:  true,
	}
}

func TestCreateOrderRequiresRealName(t *testing.T) {
	service, _ := newTestCarpoolService(t, true)

	_, err := service.CreateOrder(context.Background(), validCreateRequest("passenger-real-name-required"))
	if err == nil {
		t.Fatalf("CreateOrder() expected real-name error")
	}
}

func TestCreateOrderRejectsPastReservation(t *testing.T) {
	service, repo := newTestCarpoolService(t, true)
	verifiedPassenger(t, repo, "passenger-1")
	req := validCreateRequest("passenger-1")
	req.DepartureMode = v1.DepartureMode_DEPARTURE_MODE_RESERVATION
	req.DepartureTime = timestamppb.New(time.Now().Add(-time.Hour))

	_, err := service.CreateOrder(context.Background(), req)
	if err == nil {
		t.Fatalf("CreateOrder() expected past reservation error")
	}
}

func TestCreateOrderSavesRequirementsAndPriceSnapshot(t *testing.T) {
	service, repo := newTestCarpoolService(t, true)
	verifiedPassenger(t, repo, "passenger-2")

	reply, err := service.CreateOrder(context.Background(), validCreateRequest("passenger-2"))
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	order := reply.GetOrder()
	if len(order.GetSpecialRequirements()) != 2 {
		t.Fatalf("special requirements = %v, want 2", order.GetSpecialRequirements())
	}
	if order.GetPrice().GetOriginalAmount() != 20 {
		t.Fatalf("original amount = %.2f, want 20", order.GetPrice().GetOriginalAmount())
	}
	if order.GetPrice().GetPayableAmount() != 18 {
		t.Fatalf("payable amount = %.2f, want 18 after full-passenger discount", order.GetPrice().GetPayableAmount())
	}
}

func TestPayOrderClosesExpiredOrder(t *testing.T) {
	service, repo := newTestCarpoolService(t, true)
	verifiedPassenger(t, repo, "passenger-3")
	create, err := service.CreateOrder(context.Background(), validCreateRequest("passenger-3"))
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	order, err := service.repo.GetOrder(context.Background(), create.GetOrder().GetOrderId())
	if err != nil {
		t.Fatalf("GetOrder() error = %v", err)
	}
	order.PayDeadline = time.Now().Add(-time.Minute)
	if _, err := service.repo.UpdateOrder(context.Background(), order); err != nil {
		t.Fatalf("UpdateOrder() error = %v", err)
	}

	_, err = service.PayOrder(context.Background(), &v1.PayOrderRequest{OrderId: order.OrderID, PassengerId: order.PassengerID})
	if err == nil {
		t.Fatalf("PayOrder() expected expired payment error")
	}
	closed, _ := service.repo.GetOrder(context.Background(), order.OrderID)
	if closed.Status != data.CarpoolOrderStatusClosed {
		t.Fatalf("status = %v, want closed", closed.Status)
	}
}

func TestPaidOrderIsNotClosedBySecondPay(t *testing.T) {
	service, repo := newTestCarpoolService(t, true)
	verifiedPassenger(t, repo, "passenger-4")
	create, err := service.CreateOrder(context.Background(), validCreateRequest("passenger-4"))
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	if _, err := service.PayOrder(context.Background(), &v1.PayOrderRequest{OrderId: create.GetOrder().GetOrderId(), PassengerId: "passenger-4"}); err != nil {
		t.Fatalf("PayOrder() error = %v", err)
	}
	_, err = service.PayOrder(context.Background(), &v1.PayOrderRequest{OrderId: create.GetOrder().GetOrderId(), PassengerId: "passenger-4"})
	if err == nil {
		t.Fatalf("second PayOrder() expected status error")
	}
	order, _ := service.repo.GetOrder(context.Background(), create.GetOrder().GetOrderId())
	if order.Status != data.CarpoolOrderStatusWaitingDriver {
		t.Fatalf("status = %v, want waiting driver", order.Status)
	}
}

func TestShareSOSCompleteAndReview(t *testing.T) {
	service, repo := newTestCarpoolService(t, true)
	verifiedPassenger(t, repo, "passenger-5")
	create, err := service.CreateOrder(context.Background(), validCreateRequest("passenger-5"))
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	orderID := create.GetOrder().GetOrderId()
	if _, err := service.PayOrder(context.Background(), &v1.PayOrderRequest{OrderId: orderID, PassengerId: "passenger-5"}); err != nil {
		t.Fatalf("PayOrder() error = %v", err)
	}
	share, err := service.ShareOrder(context.Background(), &v1.ShareOrderRequest{OrderId: orderID, PassengerId: "passenger-5"})
	if err != nil {
		t.Fatalf("ShareOrder() error = %v", err)
	}
	if share.GetShareToken() == "" || share.GetShareUrl() == "" {
		t.Fatalf("share data is empty")
	}
	if _, err := service.SOSOrder(context.Background(), &v1.SOSOrderRequest{
		OrderId:         orderID,
		PassengerId:     "passenger-5",
		CurrentLocation: &v1.Location{Address: "途中", City: "北京", Longitude: 116.48, Latitude: 39.98},
		Message:         "help",
	}); err != nil {
		t.Fatalf("SOSOrder() error = %v", err)
	}
	if _, err := service.CompleteOrder(context.Background(), &v1.CompleteOrderRequest{
		OrderId:           orderID,
		PassengerId:       "passenger-5",
		CompletedLocation: &v1.Location{Address: "国贸", City: "北京", Longitude: 116.45758, Latitude: 39.908498},
	}); err != nil {
		t.Fatalf("CompleteOrder() error = %v", err)
	}
	review, err := service.ReviewOrder(context.Background(), &v1.ReviewOrderRequest{OrderId: orderID, PassengerId: "passenger-5", Rating: 5, Content: "服务很好"})
	if err != nil {
		t.Fatalf("ReviewOrder() error = %v", err)
	}
	if review.GetReviewId() == "" {
		t.Fatalf("review id is empty")
	}
	_, err = service.ReviewOrder(context.Background(), &v1.ReviewOrderRequest{OrderId: orderID, PassengerId: "passenger-5", Rating: 5})
	if err == nil {
		t.Fatalf("second ReviewOrder() expected duplicated error")
	}
}
