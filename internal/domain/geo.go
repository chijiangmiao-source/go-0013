package domain

import "math"

func NormalizeLongitude(lon float64) float64 {
	for lon < -180 {
		lon += 360
	}
	for lon >= 180 {
		lon -= 360
	}
	return lon
}

func ShortestDeltaLongitude(from, to float64) float64 {
	delta := NormalizeLongitude(to) - NormalizeLongitude(from)
	if delta >= 180 {
		delta -= 360
	}
	if delta < -180 {
		delta += 360
	}
	return delta
}

func ApproxDistanceMM(a, b NavPoint, crossesAntimeridian bool) int64 {
	const metersPerDegreeLat = 111_320.0
	latRad := ((a.LatitudeDeg + b.LatitudeDeg) / 2) * math.Pi / 180
	deltaLon := b.LongitudeDeg - a.LongitudeDeg
	if crossesAntimeridian {
		deltaLon = ShortestDeltaLongitude(a.LongitudeDeg, b.LongitudeDeg)
	}
	dx := deltaLon * metersPerDegreeLat * math.Cos(latRad)
	dy := (b.LatitudeDeg - a.LatitudeDeg) * metersPerDegreeLat
	return int64(math.Round(math.Hypot(dx, dy) * 1000))
}
