package infrastructure

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
)

//go:embed demo_routes.json
var demoRoadData []byte

type demoRoads struct {
	points [4]domain.Point
	legs   map[[2]int]domain.RoadPath
}

func NewDemoRoads() (application.RoadRouter, error) {
	points := domain.DemoRoadPoints()
	var rows []struct {
		From int `json:"from"`
		To   int `json:"to"`
		domain.RoadPath
	}
	if err := json.Unmarshal(demoRoadData, &rows); err != nil {
		return nil, fmt.Errorf("demo roads: %w", err)
	}
	legs := make(map[[2]int]domain.RoadPath, len(rows))
	for _, row := range rows {
		key := [2]int{row.From, row.To}
		if row.From < 0 || row.From >= len(points) || row.To <= 0 || row.To >= len(points) ||
			row.From == row.To || len(row.Geometry) < 2 || row.DistanceMeters <= 0 || row.DurationSeconds <= 0 {
			return nil, fmt.Errorf("invalid demo road leg %v", key)
		}
		if _, exists := legs[key]; exists {
			return nil, fmt.Errorf("duplicate demo road leg %v", key)
		}
		var prev domain.Point
		for i, pair := range row.Geometry {
			p := domain.Point{Latitude: pair[0], Longitude: pair[1]}
			if !p.Valid() || (i == 0 && p.Distance(points[row.From]) > 50) ||
				(i == len(row.Geometry)-1 && p.Distance(points[row.To]) > 50) ||
				(i > 0 && p.Distance(prev) > 1000) {
				return nil, fmt.Errorf("invalid geometry in demo road leg %v", key)
			}
			prev = p
		}
		legs[key] = row.RoadPath
	}
	if len(legs) != 9 {
		return nil, fmt.Errorf("incomplete demo road network: %d legs", len(legs))
	}
	return &demoRoads{points: points, legs: legs}, nil
}

func (r *demoRoads) Stop(area domain.Point) domain.Point {
	best := 1
	distance := math.Inf(1)
	for i := 1; i < len(r.points); i++ {
		if d := r.points[i].Distance(area); d < distance {
			best, distance = i, d
		}
	}
	return r.points[best]
}

func (r *demoRoads) Route(stops []domain.Point) (domain.RoadPath, bool) {
	var path domain.RoadPath
	from := 0
	for _, stop := range stops {
		to := 1
		for ; to < len(r.points) && r.points[to] != stop; to++ {
		}
		if to == from {
			continue
		}
		leg, ok := r.legs[[2]int{from, to}]
		if !ok {
			return domain.RoadPath{}, false
		}
		part := leg.Geometry
		if n := len(path.Geometry); n > 0 && path.Geometry[n-1] == part[0] {
			part = part[1:]
		}
		path.Geometry = append(path.Geometry, part...)
		path.DistanceMeters += leg.DistanceMeters
		path.DurationSeconds += leg.DurationSeconds
		from = to
	}
	return path, len(path.Geometry) > 1
}
