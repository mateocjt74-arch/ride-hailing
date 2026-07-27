package data

import (
	"context"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
)

type CarpoolOrderStatus int

const (
	CarpoolOrderStatusPendingPayment CarpoolOrderStatus = iota + 1
	CarpoolOrderStatusPaid
	CarpoolOrderStatusWaitingDriver
	CarpoolOrderStatusAccepted
	CarpoolOrderStatusInProgress
	CarpoolOrderStatusCompleted
	CarpoolOrderStatusCancelled
	CarpoolOrderStatusClosed
)

type DepartureMode int

const (
	DepartureModeImmediate DepartureMode = iota + 1
	DepartureModeReservation
)

type Location struct {
	Address   string
	City      string
	Longitude float64
	Latitude  float64
}

type DrivingRoute struct {
	DistanceMeters  int32
	DurationSeconds int32
	Polyline        string
}

type CarpoolOrder struct {
	OrderID             string
	PassengerID         string
	DriverID            string
	TripID              string
	Start               Location
	End                 Location
	DepartureMode       DepartureMode
	DepartureTime       time.Time
	SpecialRequirements []string
	Status              CarpoolOrderStatus
	Price               CarpoolOrderPrice
	PayDeadline         time.Time
	PaidAt              *time.Time
	CompletedAt         *time.Time
	PassengerCount      int32
	RoutePolyline       string
	DistanceMeters      int32
	DurationSeconds     int32
	InsuranceConfirmed  bool
}

type CarpoolOrderPrice struct {
	DistanceMeters int32
	DistanceKM     float64
	BasePrice      float64
	PricePerKM     float64
	OriginalAmount float64
	DiscountAmount float64
	PayableAmount  float64
	RuleVersion    string
}

type CarpoolShare struct {
	ShareToken string
	OrderID    string
	ExpiredAt  time.Time
}

type CarpoolSOS struct {
	SOSID           string
	OrderID         string
	PassengerID     string
	CurrentLocation Location
	Message         string
	CreatedAt       time.Time
	Status          string
}

type CarpoolReview struct {
	ReviewID    string
	OrderID     string
	PassengerID string
	Rating      int32
	Content     string
	CreatedAt   time.Time
}

type CarpoolRepo interface {
	SaveOrder(ctx context.Context, order *CarpoolOrder) (*CarpoolOrder, error)
	GetOrder(ctx context.Context, orderID string) (*CarpoolOrder, error)
	UpdateOrder(ctx context.Context, order *CarpoolOrder) (*CarpoolOrder, error)
	SaveShare(ctx context.Context, share *CarpoolShare) (*CarpoolShare, error)
	SaveSOS(ctx context.Context, sos *CarpoolSOS) (*CarpoolSOS, error)
	SaveReview(ctx context.Context, review *CarpoolReview) (*CarpoolReview, error)
	FindReviewByOrder(ctx context.Context, orderID string) (*CarpoolReview, error)
}

type carpoolRepo struct {
	mu      sync.RWMutex
	orders  map[string]*CarpoolOrder
	shares  map[string]*CarpoolShare
	sos     map[string]*CarpoolSOS
	reviews map[string]*CarpoolReview
	log     *log.Helper
}

func NewCarpoolRepo(data *Data, logger log.Logger) CarpoolRepo {
	return &carpoolRepo{
		orders:  make(map[string]*CarpoolOrder),
		shares:  make(map[string]*CarpoolShare),
		sos:     make(map[string]*CarpoolSOS),
		reviews: make(map[string]*CarpoolReview),
		log:     log.NewHelper(logger),
	}
}

func (r *carpoolRepo) SaveOrder(ctx context.Context, order *CarpoolOrder) (*CarpoolOrder, error) {
	cloned := cloneCarpoolOrder(order)
	if cloned.OrderID == "" {
		cloned.OrderID = "cp_" + uuid.NewString()
	}
	r.mu.Lock()
	r.orders[cloned.OrderID] = cloned
	r.mu.Unlock()
	return cloneCarpoolOrder(cloned), nil
}

func (r *carpoolRepo) GetOrder(ctx context.Context, orderID string) (*CarpoolOrder, error) {
	r.mu.RLock()
	order := r.orders[orderID]
	r.mu.RUnlock()
	return cloneCarpoolOrder(order), nil
}

func (r *carpoolRepo) UpdateOrder(ctx context.Context, order *CarpoolOrder) (*CarpoolOrder, error) {
	cloned := cloneCarpoolOrder(order)
	r.mu.Lock()
	r.orders[cloned.OrderID] = cloned
	r.mu.Unlock()
	return cloneCarpoolOrder(cloned), nil
}

func (r *carpoolRepo) SaveShare(ctx context.Context, share *CarpoolShare) (*CarpoolShare, error) {
	cloned := *share
	if cloned.ShareToken == "" {
		cloned.ShareToken = "share_" + uuid.NewString()
	}
	r.mu.Lock()
	r.shares[cloned.ShareToken] = &cloned
	r.mu.Unlock()
	return &cloned, nil
}

func (r *carpoolRepo) SaveSOS(ctx context.Context, sos *CarpoolSOS) (*CarpoolSOS, error) {
	cloned := *sos
	if cloned.SOSID == "" {
		cloned.SOSID = "sos_" + uuid.NewString()
	}
	r.mu.Lock()
	r.sos[cloned.SOSID] = &cloned
	r.mu.Unlock()
	return &cloned, nil
}

func (r *carpoolRepo) SaveReview(ctx context.Context, review *CarpoolReview) (*CarpoolReview, error) {
	cloned := *review
	if cloned.ReviewID == "" {
		cloned.ReviewID = "review_" + uuid.NewString()
	}
	r.mu.Lock()
	r.reviews[cloned.OrderID] = &cloned
	r.mu.Unlock()
	return &cloned, nil
}

func (r *carpoolRepo) FindReviewByOrder(ctx context.Context, orderID string) (*CarpoolReview, error) {
	r.mu.RLock()
	review := r.reviews[orderID]
	r.mu.RUnlock()
	if review == nil {
		return nil, nil
	}
	cloned := *review
	return &cloned, nil
}

func cloneCarpoolOrder(order *CarpoolOrder) *CarpoolOrder {
	if order == nil {
		return nil
	}
	cloned := *order
	cloned.SpecialRequirements = append([]string(nil), order.SpecialRequirements...)
	cloned.PaidAt = cloneTime(order.PaidAt)
	cloned.CompletedAt = cloneTime(order.CompletedAt)
	return &cloned
}
