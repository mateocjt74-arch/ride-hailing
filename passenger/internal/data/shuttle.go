package data

import (
	"context"
	"sort"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

// ShuttleRepo queries shuttle routes, stations, and trips.
type ShuttleRepo interface {
	ListRoutes(ctx context.Context) ([]*ShuttleRoute, error)
	GetRoute(ctx context.Context, routeID string) (*ShuttleRoute, error)
	ListRouteStations(ctx context.Context, routeID string) ([]*ShuttleStation, error)
	ListRouteTrips(ctx context.Context, routeID string, travelDate string) ([]*ShuttleTrip, error)
	GetTrip(ctx context.Context, tripID string) (*ShuttleTrip, error)
}

type ShuttleRouteStatus int

const (
	ShuttleRouteStatusDraft ShuttleRouteStatus = iota + 1
	ShuttleRouteStatusOperating
	ShuttleRouteStatusDisabled
)

type ShuttleTripStatus int

const (
	ShuttleTripStatusAvailable ShuttleTripStatus = iota + 1
	ShuttleTripStatusSoldOut
	ShuttleTripStatusDeparted
	ShuttleTripStatusCancelled
)

type ShuttleStationType int

const (
	ShuttleStationTypeBoarding ShuttleStationType = iota + 1
	ShuttleStationTypeDropoff
	ShuttleStationTypePassing
)

type ShuttleRoute struct {
	RouteID              string
	RouteNo              string
	RouteName            string
	StartStationID       string
	EndStationID         string
	TotalDurationMinutes int32
	Tags                 []*ShuttleRouteTag
	Status               ShuttleRouteStatus
}

type ShuttleRouteTag struct {
	Name    string
	Visible bool
}

type ShuttleStation struct {
	StationID                string
	StationName              string
	StationType              ShuttleStationType
	DurationFromStartMinutes int32
	Longitude                float64
	Latitude                 float64
}

type ShuttleTrip struct {
	TripID        string
	RouteID       string
	DepartureDate string
	DepartureTime string
	Status        ShuttleTripStatus
}

type ShuttleRouteMap struct {
	Points          []*GeoPoint
	Polyline        string
	DistanceMeters  int32
	DurationSeconds int32
}

type GeoPoint struct {
	Longitude float64
	Latitude  float64
}

type shuttleRepo struct {
	routes   []*ShuttleRoute
	stations map[string][]*ShuttleStation
	trips    []*ShuttleTrip
	log      *log.Helper
}

// NewShuttleRepo creates a shuttle repository.
func NewShuttleRepo(data *Data, logger log.Logger) ShuttleRepo {
	return &shuttleRepo{
		routes:   seedShuttleRoutes(),
		stations: seedShuttleStations(),
		trips:    seedShuttleTrips(),
		log:      log.NewHelper(logger),
	}
}

func (r *shuttleRepo) ListRoutes(ctx context.Context) ([]*ShuttleRoute, error) {
	return append([]*ShuttleRoute(nil), r.routes...), nil
}

func (r *shuttleRepo) GetRoute(ctx context.Context, routeID string) (*ShuttleRoute, error) {
	for _, route := range r.routes {
		if route.RouteID == routeID {
			cloned := *route
			cloned.Tags = append([]*ShuttleRouteTag(nil), route.Tags...)
			return &cloned, nil
		}
	}
	return nil, nil
}

func (r *shuttleRepo) ListRouteStations(ctx context.Context, routeID string) ([]*ShuttleStation, error) {
	stations := append([]*ShuttleStation(nil), r.stations[routeID]...)
	sort.SliceStable(stations, func(i, j int) bool {
		return stations[i].DurationFromStartMinutes < stations[j].DurationFromStartMinutes
	})
	return stations, nil
}

func (r *shuttleRepo) ListRouteTrips(ctx context.Context, routeID string, travelDate string) ([]*ShuttleTrip, error) {
	now := time.Now()
	result := make([]*ShuttleTrip, 0)
	for _, trip := range r.trips {
		if trip.RouteID != routeID || trip.DepartureDate != travelDate {
			continue
		}
		if trip.Status == ShuttleTripStatusCancelled || trip.Status == ShuttleTripStatusDeparted {
			continue
		}
		departureAt, err := time.ParseInLocation("2006-01-02 15:04", trip.DepartureDate+" "+trip.DepartureTime, time.Local)
		if err == nil && departureAt.Before(now) {
			continue
		}
		cloned := *trip
		result = append(result, &cloned)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].DepartureTime < result[j].DepartureTime
	})
	return result, nil
}

func (r *shuttleRepo) GetTrip(ctx context.Context, tripID string) (*ShuttleTrip, error) {
	for _, trip := range r.trips {
		if trip.TripID == tripID {
			cloned := *trip
			return &cloned, nil
		}
	}
	return nil, nil
}

func seedShuttleRoutes() []*ShuttleRoute {
	return []*ShuttleRoute{
		{
			RouteID:              "route-commute-001",
			RouteNo:              "B001",
			RouteName:            "软件园通勤线",
			StartStationID:       "station-a",
			EndStationID:         "station-d",
			TotalDurationMinutes: 40,
			Tags: []*ShuttleRouteTag{
				{Name: "工作日", Visible: true},
				{Name: "快速", Visible: true},
				{Name: "后台内部", Visible: false},
			},
			Status: ShuttleRouteStatusOperating,
		},
		{
			RouteID:              "route-airport-002",
			RouteNo:              "A002",
			RouteName:            "机场专线",
			StartStationID:       "station-e",
			EndStationID:         "station-g",
			TotalDurationMinutes: 55,
			Tags: []*ShuttleRouteTag{
				{Name: "机场", Visible: true},
				{Name: "大件行李", Visible: true},
			},
			Status: ShuttleRouteStatusOperating,
		},
		{
			RouteID:              "route-draft-003",
			RouteNo:              "D003",
			RouteName:            "未上架线路",
			StartStationID:       "station-a",
			EndStationID:         "station-b",
			TotalDurationMinutes: 20,
			Tags:                 []*ShuttleRouteTag{{Name: "内测", Visible: false}},
			Status:               ShuttleRouteStatusDraft,
		},
	}
}

func seedShuttleStations() map[string][]*ShuttleStation {
	return map[string][]*ShuttleStation{
		"route-commute-001": {
			{StationID: "station-a", StationName: "软件园一期", StationType: ShuttleStationTypeBoarding, DurationFromStartMinutes: 0, Longitude: 116.481028, Latitude: 39.989643},
			{StationID: "station-c", StationName: "望京南", StationType: ShuttleStationTypePassing, DurationFromStartMinutes: 40, Longitude: 116.481634, Latitude: 39.976346},
			{StationID: "station-d", StationName: "国贸", StationType: ShuttleStationTypeDropoff, DurationFromStartMinutes: 30, Longitude: 116.45758, Latitude: 39.908498},
			{StationID: "station-b", StationName: "酒仙桥", StationType: ShuttleStationTypeBoarding, DurationFromStartMinutes: 20, Longitude: 116.496858, Latitude: 39.976193},
		},
		"route-airport-002": {
			{StationID: "station-e", StationName: "西直门", StationType: ShuttleStationTypeBoarding, DurationFromStartMinutes: 0, Longitude: 116.355426, Latitude: 39.940474},
			{StationID: "station-f", StationName: "三元桥", StationType: ShuttleStationTypeBoarding, DurationFromStartMinutes: 25, Longitude: 116.456997, Latitude: 39.961508},
			{StationID: "station-g", StationName: "首都机场T3", StationType: ShuttleStationTypeDropoff, DurationFromStartMinutes: 55, Longitude: 116.615584, Latitude: 40.052657},
		},
	}
}

func seedShuttleTrips() []*ShuttleTrip {
	tomorrow := time.Now().Add(24 * time.Hour).Format("2006-01-02")
	return []*ShuttleTrip{
		{TripID: "trip-001", RouteID: "route-commute-001", DepartureDate: tomorrow, DepartureTime: "08:00", Status: ShuttleTripStatusAvailable},
		{TripID: "trip-002", RouteID: "route-commute-001", DepartureDate: tomorrow, DepartureTime: "08:30", Status: ShuttleTripStatusSoldOut},
		{TripID: "trip-003", RouteID: "route-commute-001", DepartureDate: tomorrow, DepartureTime: "09:00", Status: ShuttleTripStatusCancelled},
		{TripID: "trip-004", RouteID: "route-airport-002", DepartureDate: tomorrow, DepartureTime: "10:00", Status: ShuttleTripStatusAvailable},
	}
}
