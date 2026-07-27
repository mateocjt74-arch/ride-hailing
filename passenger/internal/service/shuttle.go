package service

import (
	"context"
	"strings"
	"time"

	v1 "passenger/api/shuttle/v1"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
)

const (
	reasonShuttleInvalidArgument = "SHUTTLE_INVALID_ARGUMENT"
	reasonRouteNotFound          = "SHUTTLE_ROUTE_NOT_FOUND"
	reasonTripNotFound           = "SHUTTLE_TRIP_NOT_FOUND"
)

// ShuttleService handles shuttle passenger business logic.
type ShuttleService struct {
	repo        data.ShuttleRepo
	routeClient data.RouteClient
	log         *log.Helper
}

// NewShuttleService creates a shuttle passenger service.
func NewShuttleService(repo data.ShuttleRepo, routeClient data.RouteClient, logger log.Logger) *ShuttleService {
	return &ShuttleService{
		repo:        repo,
		routeClient: routeClient,
		log:         log.NewHelper(logger),
	}
}

func (s *ShuttleService) ListRoutes(ctx context.Context, req *v1.ListRoutesRequest) (*v1.ListRoutesReply, error) {
	page, pageSize := normalizePage(req.GetPage(), req.GetPageSize())
	routes, err := s.repo.ListRoutes(ctx)
	if err != nil {
		return nil, err
	}
	visibleRoutes := make([]*data.ShuttleRoute, 0, len(routes))
	for _, route := range routes {
		if route.Status == data.ShuttleRouteStatusOperating {
			visibleRoutes = append(visibleRoutes, route)
		}
	}
	total := int64(len(visibleRoutes))
	start, end := pageWindow(page, pageSize, len(visibleRoutes))
	replyRoutes := make([]*v1.ShuttleRoute, 0, end-start)
	for _, route := range visibleRoutes[start:end] {
		stations, err := s.repo.ListRouteStations(ctx, route.RouteID)
		if err != nil {
			return nil, err
		}
		replyRoutes = append(replyRoutes, s.buildRoute(route, stations))
	}
	return &v1.ListRoutesReply{
		Routes:   replyRoutes,
		Page:     page,
		PageSize: pageSize,
		Total:    total,
	}, nil
}

func (s *ShuttleService) GetRoute(ctx context.Context, req *v1.GetRouteRequest) (*v1.GetRouteReply, error) {
	routeID := strings.TrimSpace(req.GetRouteId())
	if routeID == "" {
		return nil, errors.BadRequest(reasonShuttleInvalidArgument, "route_id is required")
	}
	route, stations, err := s.getOperatingRouteWithStations(ctx, routeID)
	if err != nil {
		return nil, err
	}
	routeMap, err := s.routeClient.BuildRouteMap(ctx, stations)
	if err != nil {
		return nil, err
	}
	return &v1.GetRouteReply{
		Route:    s.buildRoute(route, stations),
		Stations: s.buildStations(stations, ""),
		Map:      buildPBRouteMap(routeMap),
	}, nil
}

func (s *ShuttleService) ListRouteTrips(ctx context.Context, req *v1.ListRouteTripsRequest) (*v1.ListRouteTripsReply, error) {
	routeID := strings.TrimSpace(req.GetRouteId())
	travelDate := strings.TrimSpace(req.GetTravelDate())
	if routeID == "" {
		return nil, errors.BadRequest(reasonShuttleInvalidArgument, "route_id is required")
	}
	if _, err := time.Parse("2006-01-02", travelDate); err != nil {
		return nil, errors.BadRequest(reasonShuttleInvalidArgument, "travel_date must be yyyy-mm-dd")
	}
	_, stations, err := s.getOperatingRouteWithStations(ctx, routeID)
	if err != nil {
		return nil, err
	}
	trips, err := s.repo.ListRouteTrips(ctx, routeID, travelDate)
	if err != nil {
		return nil, err
	}
	replyTrips := make([]*v1.ShuttleTrip, 0, len(trips))
	for _, trip := range trips {
		replyTrips = append(replyTrips, s.buildTrip(trip, stations))
	}
	return &v1.ListRouteTripsReply{
		RouteId:    routeID,
		TravelDate: travelDate,
		Trips:      replyTrips,
	}, nil
}

func (s *ShuttleService) GetTrip(ctx context.Context, req *v1.GetTripRequest) (*v1.GetTripReply, error) {
	tripID := strings.TrimSpace(req.GetTripId())
	if tripID == "" {
		return nil, errors.BadRequest(reasonShuttleInvalidArgument, "trip_id is required")
	}
	trip, err := s.repo.GetTrip(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if trip == nil {
		return nil, errors.NotFound(reasonTripNotFound, "trip not found")
	}
	route, stations, err := s.getOperatingRouteWithStations(ctx, trip.RouteID)
	if err != nil {
		return nil, err
	}
	return &v1.GetTripReply{
		Trip:     s.buildTrip(trip, stations),
		Route:    s.buildRoute(route, stations),
		Stations: s.buildStations(stations, trip.DepartureTime),
	}, nil
}

func (s *ShuttleService) getOperatingRouteWithStations(ctx context.Context, routeID string) (*data.ShuttleRoute, []*data.ShuttleStation, error) {
	route, err := s.repo.GetRoute(ctx, routeID)
	if err != nil {
		return nil, nil, err
	}
	if route == nil || route.Status != data.ShuttleRouteStatusOperating {
		return nil, nil, errors.NotFound(reasonRouteNotFound, "route not found")
	}
	stations, err := s.repo.ListRouteStations(ctx, routeID)
	if err != nil {
		return nil, nil, err
	}
	if len(stations) > 0 && stations[0].DurationFromStartMinutes != 0 {
		return nil, nil, errors.BadRequest(reasonShuttleInvalidArgument, "first boarding station duration must be 0")
	}
	return route, stations, nil
}

func (s *ShuttleService) buildRoute(route *data.ShuttleRoute, stations []*data.ShuttleStation) *v1.ShuttleRoute {
	return &v1.ShuttleRoute{
		RouteId:              route.RouteID,
		RouteNo:              route.RouteNo,
		RouteName:            route.RouteName,
		StartStation:         findStation(stations, route.StartStationID),
		EndStation:           findStation(stations, route.EndStationID),
		TotalDurationMinutes: route.TotalDurationMinutes,
		VisibleTags:          visibleTags(route.Tags),
		Status:               toPBRouteStatus(route.Status),
	}
}

func (s *ShuttleService) buildStations(stations []*data.ShuttleStation, departureTime string) []*v1.RouteStation {
	result := make([]*v1.RouteStation, 0, len(stations))
	for _, station := range stations {
		result = append(result, buildPBStation(station, estimateArrival(departureTime, station.DurationFromStartMinutes)))
	}
	return result
}

func (s *ShuttleService) buildTrip(trip *data.ShuttleTrip, stations []*data.ShuttleStation) *v1.ShuttleTrip {
	arrivals := make([]*v1.StationArrival, 0, len(stations))
	for _, station := range stations {
		arrivals = append(arrivals, &v1.StationArrival{
			StationId:                station.StationID,
			StationName:              station.StationName,
			EstimatedArrivalTime:     estimateArrival(trip.DepartureTime, station.DurationFromStartMinutes),
			DurationFromStartMinutes: station.DurationFromStartMinutes,
		})
	}
	return &v1.ShuttleTrip{
		TripId:          trip.TripID,
		RouteId:         trip.RouteID,
		DepartureDate:   trip.DepartureDate,
		DepartureTime:   trip.DepartureTime,
		Status:          toPBTripStatus(trip.Status),
		StationArrivals: arrivals,
	}
}

func normalizePage(page int32, pageSize int32) (int32, int32) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}

func pageWindow(page int32, pageSize int32, total int) (int, int) {
	start := int((page - 1) * pageSize)
	if start > total {
		return total, total
	}
	end := start + int(pageSize)
	if end > total {
		end = total
	}
	return start, end
}

func visibleTags(tags []*data.ShuttleRouteTag) []string {
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag.Visible {
			result = append(result, tag.Name)
		}
	}
	return result
}

func findStation(stations []*data.ShuttleStation, stationID string) *v1.RouteStation {
	for _, station := range stations {
		if station.StationID == stationID {
			return buildPBStation(station, "")
		}
	}
	return nil
}

func buildPBStation(station *data.ShuttleStation, arrivalTime string) *v1.RouteStation {
	return &v1.RouteStation{
		StationId:                station.StationID,
		StationName:              station.StationName,
		StationType:              toPBStationType(station.StationType),
		DurationFromStartMinutes: station.DurationFromStartMinutes,
		EstimatedArrivalTime:     arrivalTime,
		Longitude:                station.Longitude,
		Latitude:                 station.Latitude,
	}
}

func buildPBRouteMap(routeMap *data.ShuttleRouteMap) *v1.RouteMap {
	if routeMap == nil {
		return nil
	}
	points := make([]*v1.GeoPoint, 0, len(routeMap.Points))
	for _, point := range routeMap.Points {
		points = append(points, &v1.GeoPoint{Longitude: point.Longitude, Latitude: point.Latitude})
	}
	return &v1.RouteMap{
		Points:          points,
		Polyline:        routeMap.Polyline,
		DistanceMeters:  routeMap.DistanceMeters,
		DurationSeconds: routeMap.DurationSeconds,
	}
}

func estimateArrival(departureTime string, durationMinutes int32) string {
	if strings.TrimSpace(departureTime) == "" {
		return ""
	}
	parsed, err := time.Parse("15:04", departureTime)
	if err != nil {
		return ""
	}
	return parsed.Add(time.Duration(durationMinutes) * time.Minute).Format("15:04")
}

func toPBRouteStatus(status data.ShuttleRouteStatus) v1.RouteStatus {
	switch status {
	case data.ShuttleRouteStatusOperating:
		return v1.RouteStatus_ROUTE_STATUS_OPERATING
	case data.ShuttleRouteStatusDisabled:
		return v1.RouteStatus_ROUTE_STATUS_DISABLED
	default:
		return v1.RouteStatus_ROUTE_STATUS_DRAFT
	}
}

func toPBTripStatus(status data.ShuttleTripStatus) v1.TripStatus {
	switch status {
	case data.ShuttleTripStatusSoldOut:
		return v1.TripStatus_TRIP_STATUS_SOLD_OUT
	case data.ShuttleTripStatusDeparted:
		return v1.TripStatus_TRIP_STATUS_DEPARTED
	case data.ShuttleTripStatusCancelled:
		return v1.TripStatus_TRIP_STATUS_CANCELLED
	default:
		return v1.TripStatus_TRIP_STATUS_AVAILABLE
	}
}

func toPBStationType(stationType data.ShuttleStationType) v1.StationType {
	switch stationType {
	case data.ShuttleStationTypeDropoff:
		return v1.StationType_STATION_TYPE_DROPOFF
	case data.ShuttleStationTypePassing:
		return v1.StationType_STATION_TYPE_PASSING
	default:
		return v1.StationType_STATION_TYPE_BOARDING
	}
}
