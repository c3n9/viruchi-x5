package domain

type RoadPath struct {
	Geometry        [][2]float64 `json:"geometry"`
	DistanceMeters  int          `json:"distance_m"`
	DurationSeconds int          `json:"duration_s"`
}
