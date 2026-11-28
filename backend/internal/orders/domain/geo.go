package domain

import (
	"hash/fnv"
	"math"
	"strings"
)

type Point struct {
	Latitude  float64
	Longitude float64
}

func DemoStorePoint() Point { return Point{Latitude: 55.417, Longitude: 37.385} }

// DemoDeliveryArea keeps fictional addresses in one village without geocoding
// or sharing full addresses with helpers before an order is claimed.
func DemoDeliveryArea(address string) Point {
	seed := fnv.New32a()
	_, _ = seed.Write([]byte(strings.ToLower(strings.Join(strings.Fields(address), " "))))
	code := seed.Sum32()
	store := DemoStorePoint()
	return Point{
		Latitude:  store.Latitude + float64(int(code%13)-6)/1000,
		Longitude: store.Longitude + float64(int((code/13)%19)-9)/1000,
	}
}

func (p Point) Valid() bool {
	return !math.IsNaN(p.Latitude) && !math.IsNaN(p.Longitude) &&
		math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

func (p Point) Distance(other Point) float64 {
	const rad = math.Pi / 180
	lat := (other.Latitude - p.Latitude) * rad
	lon := (other.Longitude - p.Longitude) * rad
	a := math.Pow(math.Sin(lat/2), 2) +
		math.Cos(p.Latitude*rad)*math.Cos(other.Latitude*rad)*math.Pow(math.Sin(lon/2), 2)
	return 2 * 6371008 * math.Asin(math.Sqrt(min(1, a)))
}
