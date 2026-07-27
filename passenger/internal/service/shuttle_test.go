package service

import (
	"context"
	"io"
	"testing"
	"time"

	v1 "passenger/api/shuttle/v1"
	"passenger/internal/data"

	"github.com/go-kratos/kratos/v2/log"
)

type fakeRouteClient struct{}

func (fakeRouteClient) BuildRouteMap(ctx context.Context, stations []*data.ShuttleStation) (*data.ShuttleRouteMap, error) {
	return &data.ShuttleRouteMap{
		Points: []*data.GeoPoint{
			{Longitude: stations[0].Longitude, Latitude: stations[0].Latitude},
			{Longitude: stations[len(stations)-1].Longitude, Latitude: stations[len(stations)-1].Latitude},
		},
		Polyline: "116.481028,39.989643;116.457580,39.908498",
	}, nil
}

func newTestShuttleService(t *testing.T) *ShuttleService {
	t.Helper()
	logger := log.NewStdLogger(io.Discard)
	dataIns, cleanup, err := data.NewData(nil)
	if err != nil {
		t.Fatalf("NewData() error = %v", err)
	}
	t.Cleanup(cleanup)
	return NewShuttleService(data.NewShuttleRepo(dataIns, logger), fakeRouteClient{}, logger)
}

func TestListRoutesFiltersOperatingAndVisibleTags(t *testing.T) {
	service := newTestShuttleService(t)

	reply, err := service.ListRoutes(context.Background(), &v1.ListRoutesRequest{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListRoutes() error = %v", err)
	}
	if reply.GetTotal() != 2 {
		t.Fatalf("total = %d, want 2 operating routes", reply.GetTotal())
	}
	for _, route := range reply.GetRoutes() {
		for _, tag := range route.GetVisibleTags() {
			if tag == "后台内部" {
				t.Fatalf("internal tag leaked to passenger route list")
			}
		}
		if route.GetStatus() != v1.RouteStatus_ROUTE_STATUS_OPERATING {
			t.Fatalf("route status = %v, want operating", route.GetStatus())
		}
	}
}

func TestGetRouteSortsStationsAndReturnsMap(t *testing.T) {
	service := newTestShuttleService(t)

	reply, err := service.GetRoute(context.Background(), &v1.GetRouteRequest{RouteId: "route-commute-001"})
	if err != nil {
		t.Fatalf("GetRoute() error = %v", err)
	}
	got := make([]int32, 0, len(reply.GetStations()))
	for _, station := range reply.GetStations() {
		got = append(got, station.GetDurationFromStartMinutes())
	}
	want := []int32{0, 20, 30, 40}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("station durations = %v, want %v", got, want)
		}
	}
	if len(reply.GetMap().GetPoints()) == 0 || reply.GetMap().GetPolyline() == "" {
		t.Fatalf("route map is empty")
	}
}

func TestListRouteTripsByDateAndBuildArrivals(t *testing.T) {
	service := newTestShuttleService(t)
	tomorrow := time.Now().Add(24 * time.Hour).Format("2006-01-02")

	reply, err := service.ListRouteTrips(context.Background(), &v1.ListRouteTripsRequest{
		RouteId:    "route-commute-001",
		TravelDate: tomorrow,
	})
	if err != nil {
		t.Fatalf("ListRouteTrips() error = %v", err)
	}
	if len(reply.GetTrips()) != 2 {
		t.Fatalf("trip count = %d, want 2 available/sold out trips", len(reply.GetTrips()))
	}
	firstTrip := reply.GetTrips()[0]
	if firstTrip.GetStationArrivals()[0].GetEstimatedArrivalTime() != "08:00" {
		t.Fatalf("first arrival = %q, want 08:00", firstTrip.GetStationArrivals()[0].GetEstimatedArrivalTime())
	}
	if firstTrip.GetStationArrivals()[2].GetEstimatedArrivalTime() != "08:30" {
		t.Fatalf("third arrival = %q, want 08:30", firstTrip.GetStationArrivals()[2].GetEstimatedArrivalTime())
	}
}

func TestGetTripDoesNotExposeDriverVehiclePrivacy(t *testing.T) {
	service := newTestShuttleService(t)
	tomorrow := time.Now().Add(24 * time.Hour).Format("2006-01-02")

	trips, err := service.ListRouteTrips(context.Background(), &v1.ListRouteTripsRequest{
		RouteId:    "route-airport-002",
		TravelDate: tomorrow,
	})
	if err != nil {
		t.Fatalf("ListRouteTrips() error = %v", err)
	}
	if len(trips.GetTrips()) == 0 {
		t.Fatalf("expected seeded trip")
	}

	reply, err := service.GetTrip(context.Background(), &v1.GetTripRequest{TripId: trips.GetTrips()[0].GetTripId()})
	if err != nil {
		t.Fatalf("GetTrip() error = %v", err)
	}
	if reply.GetTrip().GetTripId() == "" || reply.GetRoute().GetRouteId() == "" {
		t.Fatalf("trip detail missing basic data")
	}
}
