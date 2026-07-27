package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

// RouteClient queries map route geometry.
type RouteClient interface {
	BuildRouteMap(ctx context.Context, stations []*ShuttleStation) (*ShuttleRouteMap, error)
}

// DrivingRouteClient queries point-to-point driving route data.
type DrivingRouteClient interface {
	BuildDrivingRoute(ctx context.Context, start Location, end Location) (*DrivingRoute, error)
}

type amapRouteClient struct {
	enabled  bool
	endpoint string
	key      string
	client   *http.Client
	log      *log.Helper
}

// NewAmapRouteClient creates a route client backed by Amap Web Service.
func NewAmapRouteClient(data *Data, logger log.Logger) RouteClient {
	return newAmapRouteClient(data, logger)
}

// NewAmapDrivingRouteClient creates an Amap client for carpool route pricing.
func NewAmapDrivingRouteClient(data *Data, logger log.Logger) DrivingRouteClient {
	return newAmapRouteClient(data, logger)
}

func newAmapRouteClient(data *Data, logger log.Logger) *amapRouteClient {
	cfg := data.amapRoute
	timeout := 3 * time.Second
	if cfg.GetTimeout() != nil {
		timeout = cfg.GetTimeout().AsDuration()
	}
	return &amapRouteClient{
		enabled: cfg.GetEnabled(),
		endpoint: firstNonEmpty(
			cfg.GetEndpoint(),
			"https://restapi.amap.com/v5/direction/driving",
		),
		key: firstNonEmpty(
			os.Getenv("AMAP_WEB_SERVICE_KEY"),
			cfg.GetKey(),
		),
		client: &http.Client{Timeout: timeout},
		log:    log.NewHelper(logger),
	}
}

func (c *amapRouteClient) BuildRouteMap(ctx context.Context, stations []*ShuttleStation) (*ShuttleRouteMap, error) {
	fallback := buildFallbackRouteMap(stations)
	if !c.enabled || strings.TrimSpace(c.key) == "" || len(stations) < 2 {
		return fallback, nil
	}

	query := url.Values{}
	query.Set("key", c.key)
	query.Set("origin", formatLocation(stations[0]))
	query.Set("destination", formatLocation(stations[len(stations)-1]))
	query.Set("show_fields", "polyline,cost")
	if len(stations) > 2 {
		waypoints := make([]string, 0, len(stations)-2)
		for _, station := range stations[1 : len(stations)-1] {
			waypoints = append(waypoints, formatLocation(station))
		}
		query.Set("waypoints", strings.Join(waypoints, "|"))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return fallback, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		c.log.Warnf("amap route request failed: %v", err)
		return fallback, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fallback, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.log.Warnf("amap route status %d: %s", resp.StatusCode, string(body))
		return fallback, nil
	}

	routeMap, err := parseAmapRoute(body)
	if err != nil {
		c.log.Warnf("amap route parse failed: %v", err)
		return fallback, nil
	}
	if len(routeMap.Points) == 0 {
		return fallback, nil
	}
	return routeMap, nil
}

func (c *amapRouteClient) BuildDrivingRoute(ctx context.Context, start Location, end Location) (*DrivingRoute, error) {
	fallback := buildFallbackDrivingRoute(start, end)
	if !c.enabled || strings.TrimSpace(c.key) == "" {
		return fallback, nil
	}

	query := url.Values{}
	query.Set("key", c.key)
	query.Set("origin", formatDataLocation(start))
	query.Set("destination", formatDataLocation(end))
	query.Set("show_fields", "polyline,cost")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return fallback, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		c.log.Warnf("amap driving route request failed: %v", err)
		return fallback, nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fallback, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.log.Warnf("amap driving route status %d: %s", resp.StatusCode, string(body))
		return fallback, nil
	}

	routeMap, err := parseAmapRoute(body)
	if err != nil {
		c.log.Warnf("amap driving route parse failed: %v", err)
		return fallback, nil
	}
	if routeMap.DistanceMeters <= 0 {
		return fallback, nil
	}
	return &DrivingRoute{
		DistanceMeters:  routeMap.DistanceMeters,
		DurationSeconds: routeMap.DurationSeconds,
		Polyline:        routeMap.Polyline,
	}, nil
}

type amapRouteResponse struct {
	Status string `json:"status"`
	Info   string `json:"info"`
	Route  struct {
		Paths []struct {
			Distance string `json:"distance"`
			Cost     struct {
				Duration string `json:"duration"`
			} `json:"cost"`
			Steps []struct {
				Polyline string `json:"polyline"`
			} `json:"steps"`
		} `json:"paths"`
	} `json:"route"`
}

func parseAmapRoute(body []byte) (*ShuttleRouteMap, error) {
	var response amapRouteResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response.Status != "1" {
		return nil, fmt.Errorf("amap response status=%s info=%s", response.Status, response.Info)
	}
	if len(response.Route.Paths) == 0 {
		return nil, fmt.Errorf("amap response has no paths")
	}
	path := response.Route.Paths[0]
	polylineParts := make([]string, 0, len(path.Steps))
	for _, step := range path.Steps {
		if strings.TrimSpace(step.Polyline) != "" {
			polylineParts = append(polylineParts, step.Polyline)
		}
	}
	polyline := strings.Join(polylineParts, ";")
	distance, _ := strconv.Atoi(path.Distance)
	duration, _ := strconv.Atoi(path.Cost.Duration)
	return &ShuttleRouteMap{
		Points:          parsePolyline(polyline),
		Polyline:        polyline,
		DistanceMeters:  int32(distance),
		DurationSeconds: int32(duration),
	}, nil
}

func parsePolyline(polyline string) []*GeoPoint {
	if strings.TrimSpace(polyline) == "" {
		return nil
	}
	parts := strings.Split(polyline, ";")
	points := make([]*GeoPoint, 0, len(parts))
	for _, part := range parts {
		lngLat := strings.Split(part, ",")
		if len(lngLat) != 2 {
			continue
		}
		lng, lngErr := strconv.ParseFloat(lngLat[0], 64)
		lat, latErr := strconv.ParseFloat(lngLat[1], 64)
		if lngErr != nil || latErr != nil {
			continue
		}
		points = append(points, &GeoPoint{Longitude: lng, Latitude: lat})
	}
	return points
}

func buildFallbackRouteMap(stations []*ShuttleStation) *ShuttleRouteMap {
	points := make([]*GeoPoint, 0, len(stations))
	polylineParts := make([]string, 0, len(stations))
	for _, station := range stations {
		points = append(points, &GeoPoint{Longitude: station.Longitude, Latitude: station.Latitude})
		polylineParts = append(polylineParts, formatLocation(station))
	}
	return &ShuttleRouteMap{
		Points:   points,
		Polyline: strings.Join(polylineParts, ";"),
	}
}

func formatLocation(station *ShuttleStation) string {
	return fmt.Sprintf("%.6f,%.6f", station.Longitude, station.Latitude)
}

func formatDataLocation(location Location) string {
	return fmt.Sprintf("%.6f,%.6f", location.Longitude, location.Latitude)
}

func buildFallbackDrivingRoute(start Location, end Location) *DrivingRoute {
	distance := haversineMeters(start.Latitude, start.Longitude, end.Latitude, end.Longitude)
	return &DrivingRoute{
		DistanceMeters:  int32(distance),
		DurationSeconds: int32(distance / 10),
		Polyline:        formatDataLocation(start) + ";" + formatDataLocation(end),
	}
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) int {
	const earthRadiusMeters = 6371000
	toRadians := func(value float64) float64 { return value * 3.141592653589793 / 180 }
	dLat := toRadians(lat2 - lat1)
	dLng := toRadians(lng2 - lng1)
	rLat1 := toRadians(lat1)
	rLat2 := toRadians(lat2)
	a := sinSquared(dLat/2) + sinSquared(dLng/2)*cos(rLat1)*cos(rLat2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return int(earthRadiusMeters * c)
}

func sinSquared(value float64) float64 {
	s := math.Sin(value)
	return s * s
}

func cos(value float64) float64 {
	return math.Cos(value)
}
