package service

import (
	"context"
	"math"
	"strings"
	"time"

	v1 "passenger/api/carpool/v1"
	"passenger/internal/conf"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	reasonCarpoolInvalidArgument   = "CARPOOL_INVALID_ARGUMENT"
	reasonPassengerRealNameNeeded  = "PASSENGER_REAL_NAME_REQUIRED"
	reasonCarpoolOrderNotFound     = "CARPOOL_ORDER_NOT_FOUND"
	reasonCarpoolOrderStatus       = "CARPOOL_ORDER_STATUS_INVALID"
	reasonCarpoolPaymentExpired    = "CARPOOL_PAYMENT_EXPIRED"
	reasonCarpoolReviewDuplicated  = "CARPOOL_REVIEW_DUPLICATED"
	reasonCarpoolInsuranceRequired = "CARPOOL_INSURANCE_REQUIRED"
)

// CarpoolService handles passenger carpool business logic.
type CarpoolService struct {
	repo        data.CarpoolRepo
	userRepo    data.UserRepo
	routeClient data.DrivingRouteClient
	payment     data.PaymentSigner
	config      *conf.Data_Carpool
	log         *log.Helper
}

// NewCarpoolService creates a carpool passenger service.
func NewCarpoolService(repo data.CarpoolRepo, userRepo data.UserRepo, routeClient data.DrivingRouteClient, payment data.PaymentSigner, dataConf *conf.Data, logger log.Logger) *CarpoolService {
	return &CarpoolService{
		repo:        repo,
		userRepo:    userRepo,
		routeClient: routeClient,
		payment:     payment,
		config:      dataConf.GetCarpool(),
		log:         log.NewHelper(logger),
	}
}

func (s *CarpoolService) ConfirmOrder(ctx context.Context, req *v1.ConfirmOrderRequest) (*v1.ConfirmOrderReply, error) {
	normalized, err := s.normalizeTripRequest(req.GetPassengerId(), req.GetStart(), req.GetEnd(), req.GetDepartureMode(), req.GetDepartureTime(), req.GetSpecialRequirements(), req.GetPassengerCount())
	if err != nil {
		return nil, err
	}
	route, price, err := s.calculateOrderPrice(ctx, normalized.start, normalized.end, normalized.passengerCount)
	if err != nil {
		return nil, err
	}
	return &v1.ConfirmOrderReply{
		Price:             buildPBPrice(price),
		InsuranceNotice:   s.insuranceNotice(),
		PayTimeoutMinutes: s.payTimeoutMinutes(),
		DistanceMeters:    route.DistanceMeters,
		DurationSeconds:   route.DurationSeconds,
		RoutePolyline:     route.Polyline,
	}, nil
}

func (s *CarpoolService) CreateOrder(ctx context.Context, req *v1.CreateOrderRequest) (*v1.CreateOrderReply, error) {
	if !req.GetInsuranceConfirmed() {
		return nil, errors.BadRequest(reasonCarpoolInsuranceRequired, "insurance notice must be confirmed")
	}
	if err := s.checkPassengerRealName(ctx, req.GetPassengerId()); err != nil {
		return nil, err
	}
	normalized, err := s.normalizeTripRequest(req.GetPassengerId(), req.GetStart(), req.GetEnd(), req.GetDepartureMode(), req.GetDepartureTime(), req.GetSpecialRequirements(), req.GetPassengerCount())
	if err != nil {
		return nil, err
	}
	route, price, err := s.calculateOrderPrice(ctx, normalized.start, normalized.end, normalized.passengerCount)
	if err != nil {
		return nil, err
	}
	order := &data.CarpoolOrder{
		PassengerID:         normalized.passengerID,
		Start:               normalized.start,
		End:                 normalized.end,
		DepartureMode:       normalized.departureMode,
		DepartureTime:       normalized.departureTime,
		SpecialRequirements: normalized.specialRequirements,
		Status:              data.CarpoolOrderStatusPendingPayment,
		Price:               *price,
		PayDeadline:         time.Now().Add(time.Duration(s.payTimeoutMinutes()) * time.Minute),
		PassengerCount:      normalized.passengerCount,
		RoutePolyline:       route.Polyline,
		DistanceMeters:      route.DistanceMeters,
		DurationSeconds:     route.DurationSeconds,
		InsuranceConfirmed:  true,
	}
	saved, err := s.repo.SaveOrder(ctx, order)
	if err != nil {
		return nil, err
	}
	return &v1.CreateOrderReply{Order: buildPBOrder(saved)}, nil
}

func (s *CarpoolService) GetOrder(ctx context.Context, req *v1.GetOrderRequest) (*v1.GetOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	return &v1.GetOrderReply{Order: buildPBOrder(order)}, nil
}

func (s *CarpoolService) PayOrder(ctx context.Context, req *v1.PayOrderRequest) (*v1.PayOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	if order.Status != data.CarpoolOrderStatusPendingPayment {
		return nil, errors.BadRequest(reasonCarpoolOrderStatus, "order is not pending payment")
	}
	if time.Now().After(order.PayDeadline) {
		order.Status = data.CarpoolOrderStatusClosed
		if _, updateErr := s.repo.UpdateOrder(ctx, order); updateErr != nil {
			return nil, updateErr
		}
		return nil, errors.BadRequest(reasonCarpoolPaymentExpired, "payment deadline exceeded")
	}
	channel := firstNonEmpty(req.GetPayChannel(), "rsa")
	credential, err := s.payment.SignPayment(data.PaymentRequest{
		OrderID:   order.OrderID,
		Amount:    order.Price.PayableAmount,
		Channel:   channel,
		ExpiredAt: order.PayDeadline,
	})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	order.Status = data.CarpoolOrderStatusWaitingDriver
	order.PaidAt = &now
	updated, err := s.repo.UpdateOrder(ctx, order)
	if err != nil {
		return nil, err
	}
	return &v1.PayOrderReply{
		Order:            buildPBOrder(updated),
		PaymentToken:     credential.Token,
		PaymentSignature: credential.Signature,
	}, nil
}

func (s *CarpoolService) CompleteOrder(ctx context.Context, req *v1.CompleteOrderRequest) (*v1.CompleteOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	if !isCompletableStatus(order.Status) {
		return nil, errors.BadRequest(reasonCarpoolOrderStatus, "order cannot be completed")
	}
	now := time.Now()
	order.Status = data.CarpoolOrderStatusCompleted
	order.CompletedAt = &now
	updated, err := s.repo.UpdateOrder(ctx, order)
	if err != nil {
		return nil, err
	}
	return &v1.CompleteOrderReply{Order: buildPBOrder(updated)}, nil
}

func (s *CarpoolService) ShareOrder(ctx context.Context, req *v1.ShareOrderRequest) (*v1.ShareOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	if !isShareableStatus(order.Status) {
		return nil, errors.BadRequest(reasonCarpoolOrderStatus, "order cannot be shared")
	}
	expiredAt := time.Now().Add(2 * time.Hour)
	share, err := s.repo.SaveShare(ctx, &data.CarpoolShare{OrderID: order.OrderID, ExpiredAt: expiredAt})
	if err != nil {
		return nil, err
	}
	return &v1.ShareOrderReply{
		ShareToken: share.ShareToken,
		ShareUrl:   strings.TrimRight(s.shareBaseURL(), "/") + "/" + share.ShareToken,
		ExpiredAt:  timestamppb.New(share.ExpiredAt),
	}, nil
}

func (s *CarpoolService) SOSOrder(ctx context.Context, req *v1.SOSOrderRequest) (*v1.SOSOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	if !isSOSAllowedStatus(order.Status) {
		return nil, errors.BadRequest(reasonCarpoolOrderStatus, "order cannot trigger sos")
	}
	currentLocation, err := normalizeLocation(req.GetCurrentLocation(), "current_location")
	if err != nil {
		return nil, err
	}
	sos, err := s.repo.SaveSOS(ctx, &data.CarpoolSOS{
		OrderID:         order.OrderID,
		PassengerID:     order.PassengerID,
		CurrentLocation: currentLocation,
		Message:         strings.TrimSpace(req.GetMessage()),
		CreatedAt:       time.Now(),
		Status:          "notified",
	})
	if err != nil {
		return nil, err
	}
	return &v1.SOSOrderReply{
		SosId:   sos.SOSID,
		Status:  sos.Status,
		Message: "platform customer service notified",
	}, nil
}

func (s *CarpoolService) ReviewOrder(ctx context.Context, req *v1.ReviewOrderRequest) (*v1.ReviewOrderReply, error) {
	order, err := s.mustGetPassengerOrder(ctx, req.GetOrderId(), req.GetPassengerId())
	if err != nil {
		return nil, err
	}
	if order.Status != data.CarpoolOrderStatusCompleted {
		return nil, errors.BadRequest(reasonCarpoolOrderStatus, "order is not completed")
	}
	if req.GetRating() < 1 || req.GetRating() > 5 {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "rating must be between 1 and 5")
	}
	content := strings.TrimSpace(req.GetContent())
	if len([]rune(content)) > 300 {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "review content is too long")
	}
	if containsSensitiveWord(content) {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "review content contains sensitive words")
	}
	existing, err := s.repo.FindReviewByOrder(ctx, order.OrderID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errors.BadRequest(reasonCarpoolReviewDuplicated, "order already reviewed")
	}
	review, err := s.repo.SaveReview(ctx, &data.CarpoolReview{
		OrderID:     order.OrderID,
		PassengerID: order.PassengerID,
		Rating:      req.GetRating(),
		Content:     content,
		CreatedAt:   time.Now(),
	})
	if err != nil {
		return nil, err
	}
	return &v1.ReviewOrderReply{ReviewId: review.ReviewID, Message: "review submitted"}, nil
}

type normalizedTripRequest struct {
	passengerID         string
	start               data.Location
	end                 data.Location
	departureMode       data.DepartureMode
	departureTime       time.Time
	specialRequirements []string
	passengerCount      int32
}

func (s *CarpoolService) normalizeTripRequest(passengerID string, startPB *v1.Location, endPB *v1.Location, modePB v1.DepartureMode, departureTimePB *timestamppb.Timestamp, requirements []string, passengerCount int32) (*normalizedTripRequest, error) {
	passengerID = strings.TrimSpace(passengerID)
	if passengerID == "" {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "passenger_id is required")
	}
	start, err := normalizeLocation(startPB, "start")
	if err != nil {
		return nil, err
	}
	end, err := normalizeLocation(endPB, "end")
	if err != nil {
		return nil, err
	}
	mode := data.DepartureModeImmediate
	departureTime := time.Now()
	if modePB == v1.DepartureMode_DEPARTURE_MODE_RESERVATION {
		mode = data.DepartureModeReservation
		if departureTimePB == nil {
			return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "departure_time is required for reservation")
		}
		departureTime = departureTimePB.AsTime()
		if departureTime.Before(time.Now()) {
			return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "departure_time cannot be earlier than now")
		}
	}
	if passengerCount <= 0 {
		passengerCount = 1
	}
	if passengerCount > 6 {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "passenger_count exceeds limit")
	}
	return &normalizedTripRequest{
		passengerID:         passengerID,
		start:               start,
		end:                 end,
		departureMode:       mode,
		departureTime:       departureTime,
		specialRequirements: normalizeRequirements(requirements),
		passengerCount:      passengerCount,
	}, nil
}

func (s *CarpoolService) checkPassengerRealName(ctx context.Context, passengerID string) error {
	if !s.config.GetPassengerRealNameRequired() {
		return nil
	}
	record, err := s.userRepo.FindRealName(ctx, passengerID)
	if err != nil {
		return err
	}
	if record == nil || record.Status != data.RealNameStatusVerified {
		return errors.BadRequest(reasonPassengerRealNameNeeded, "passenger must complete real-name verification")
	}
	return nil
}

func (s *CarpoolService) calculateOrderPrice(ctx context.Context, start data.Location, end data.Location, passengerCount int32) (*data.DrivingRoute, *data.CarpoolOrderPrice, error) {
	route, err := s.routeClient.BuildDrivingRoute(ctx, start, end)
	if err != nil {
		return nil, nil, err
	}
	distanceKM := math.Ceil(float64(route.DistanceMeters)/100) / 10
	basePrice := firstPositive(s.config.GetBasePrice(), 5)
	pricePerKM := firstPositive(s.config.GetPricePerKm(), 1.5)
	original := basePrice + distanceKM*pricePerKM
	discountRate := s.config.GetDiscountRate()
	if discountRate <= 0 || discountRate > 1 {
		discountRate = 1
	}
	discountAmount := 0.0
	if s.config.GetDiscountPassengerThreshold() > 0 && passengerCount >= s.config.GetDiscountPassengerThreshold() {
		discountAmount = original * (1 - discountRate)
	}
	payable := roundMoney(original - discountAmount)
	return route, &data.CarpoolOrderPrice{
		DistanceMeters: route.DistanceMeters,
		DistanceKM:     distanceKM,
		BasePrice:      basePrice,
		PricePerKM:     pricePerKM,
		OriginalAmount: roundMoney(original),
		DiscountAmount: roundMoney(discountAmount),
		PayableAmount:  payable,
		RuleVersion:    firstNonEmpty(s.config.GetRuleVersion(), "v1"),
	}, nil
}

func (s *CarpoolService) mustGetPassengerOrder(ctx context.Context, orderID string, passengerID string) (*data.CarpoolOrder, error) {
	orderID = strings.TrimSpace(orderID)
	passengerID = strings.TrimSpace(passengerID)
	if orderID == "" || passengerID == "" {
		return nil, errors.BadRequest(reasonCarpoolInvalidArgument, "order_id and passenger_id are required")
	}
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil || order.PassengerID != passengerID {
		return nil, errors.NotFound(reasonCarpoolOrderNotFound, "order not found")
	}
	return order, nil
}

func (s *CarpoolService) payTimeoutMinutes() int32 {
	if s.config.GetPayTimeoutMinutes() <= 0 {
		return 15
	}
	return s.config.GetPayTimeoutMinutes()
}

func (s *CarpoolService) insuranceNotice() string {
	return firstNonEmpty(s.config.GetInsuranceNotice(), "platform travel insurance applies to this order")
}

func (s *CarpoolService) shareBaseURL() string {
	return firstNonEmpty(s.config.GetShareBaseUrl(), "https://passenger.example.com/carpool/share")
}

func normalizeLocation(location *v1.Location, field string) (data.Location, error) {
	if location == nil {
		return data.Location{}, errors.BadRequest(reasonCarpoolInvalidArgument, field+" is required")
	}
	address := strings.TrimSpace(location.GetAddress())
	city := strings.TrimSpace(location.GetCity())
	if address == "" || city == "" {
		return data.Location{}, errors.BadRequest(reasonCarpoolInvalidArgument, field+" address and city are required")
	}
	if location.GetLongitude() == 0 || location.GetLatitude() == 0 {
		return data.Location{}, errors.BadRequest(reasonCarpoolInvalidArgument, field+" longitude and latitude are required")
	}
	return data.Location{
		Address:   address,
		City:      city,
		Longitude: location.GetLongitude(),
		Latitude:  location.GetLatitude(),
	}, nil
}

func normalizeRequirements(requirements []string) []string {
	allowed := map[string]struct{}{
		"baby_seat": {},
		"pet":       {},
	}
	result := make([]string, 0, len(requirements))
	seen := make(map[string]struct{})
	for _, item := range requirements {
		item = strings.TrimSpace(item)
		if _, ok := allowed[item]; !ok {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

func buildPBOrder(order *data.CarpoolOrder) *v1.CarpoolOrder {
	if order == nil {
		return nil
	}
	return &v1.CarpoolOrder{
		OrderId:             order.OrderID,
		PassengerId:         order.PassengerID,
		DriverId:            order.DriverID,
		TripId:              order.TripID,
		Start:               buildPBLocation(order.Start),
		End:                 buildPBLocation(order.End),
		DepartureMode:       toPBDepartureMode(order.DepartureMode),
		DepartureTime:       timestamppb.New(order.DepartureTime),
		SpecialRequirements: append([]string(nil), order.SpecialRequirements...),
		Status:              toPBOrderStatus(order.Status),
		Price:               buildPBPrice(&order.Price),
		PayDeadline:         timestamppb.New(order.PayDeadline),
		PaidAt:              toTimestamp(order.PaidAt),
		CompletedAt:         toTimestamp(order.CompletedAt),
		PassengerCount:      order.PassengerCount,
		RoutePolyline:       order.RoutePolyline,
		DistanceMeters:      order.DistanceMeters,
		DurationSeconds:     order.DurationSeconds,
	}
}

func buildPBLocation(location data.Location) *v1.Location {
	return &v1.Location{
		Address:   location.Address,
		City:      location.City,
		Longitude: location.Longitude,
		Latitude:  location.Latitude,
	}
}

func buildPBPrice(price *data.CarpoolOrderPrice) *v1.CarpoolPrice {
	if price == nil {
		return nil
	}
	return &v1.CarpoolPrice{
		DistanceMeters: price.DistanceMeters,
		DistanceKm:     price.DistanceKM,
		BasePrice:      price.BasePrice,
		PricePerKm:     price.PricePerKM,
		OriginalAmount: price.OriginalAmount,
		DiscountAmount: price.DiscountAmount,
		PayableAmount:  price.PayableAmount,
		RuleVersion:    price.RuleVersion,
	}
}

func toPBDepartureMode(mode data.DepartureMode) v1.DepartureMode {
	if mode == data.DepartureModeReservation {
		return v1.DepartureMode_DEPARTURE_MODE_RESERVATION
	}
	return v1.DepartureMode_DEPARTURE_MODE_IMMEDIATE
}

func toPBOrderStatus(status data.CarpoolOrderStatus) v1.OrderStatus {
	switch status {
	case data.CarpoolOrderStatusPaid:
		return v1.OrderStatus_ORDER_STATUS_PAID
	case data.CarpoolOrderStatusWaitingDriver:
		return v1.OrderStatus_ORDER_STATUS_WAITING_DRIVER
	case data.CarpoolOrderStatusAccepted:
		return v1.OrderStatus_ORDER_STATUS_ACCEPTED
	case data.CarpoolOrderStatusInProgress:
		return v1.OrderStatus_ORDER_STATUS_IN_PROGRESS
	case data.CarpoolOrderStatusCompleted:
		return v1.OrderStatus_ORDER_STATUS_COMPLETED
	case data.CarpoolOrderStatusCancelled:
		return v1.OrderStatus_ORDER_STATUS_CANCELLED
	case data.CarpoolOrderStatusClosed:
		return v1.OrderStatus_ORDER_STATUS_CLOSED
	default:
		return v1.OrderStatus_ORDER_STATUS_PENDING_PAYMENT
	}
}

func isCompletableStatus(status data.CarpoolOrderStatus) bool {
	return status == data.CarpoolOrderStatusWaitingDriver || status == data.CarpoolOrderStatusAccepted || status == data.CarpoolOrderStatusInProgress
}

func isShareableStatus(status data.CarpoolOrderStatus) bool {
	return status == data.CarpoolOrderStatusWaitingDriver || status == data.CarpoolOrderStatusAccepted || status == data.CarpoolOrderStatusInProgress
}

func isSOSAllowedStatus(status data.CarpoolOrderStatus) bool {
	return status == data.CarpoolOrderStatusWaitingDriver || status == data.CarpoolOrderStatusAccepted || status == data.CarpoolOrderStatusInProgress
}

func containsSensitiveWord(content string) bool {
	for _, word := range []string{"敏感词", "违法"} {
		if strings.Contains(content, word) {
			return true
		}
	}
	return false
}

func firstPositive(value float64, fallback float64) float64 {
	if value > 0 {
		return value
	}
	return fallback
}

func roundMoney(value float64) float64 {
	return math.Round(value*100) / 100
}
