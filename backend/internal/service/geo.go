package service

import "math"

const earthRadiusM = 6371000.0

// distanceM calcule la distance en mètres entre deux points (formule de haversine).
func distanceM(lat1, lon1, lat2, lon2 float64) float64 {
	φ1, φ2 := rad(lat1), rad(lat2)
	dφ, dλ := rad(lat2-lat1), rad(lon2-lon1)
	a := math.Sin(dφ/2)*math.Sin(dφ/2) + math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	return 2 * earthRadiusM * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// bearingDeg calcule le cap (0 = nord, 90 = est) pour aller du point 1 au point 2.
func bearingDeg(lat1, lon1, lat2, lon2 float64) float64 {
	φ1, φ2 := rad(lat1), rad(lat2)
	dλ := rad(lon2 - lon1)
	y := math.Sin(dλ) * math.Cos(φ2)
	x := math.Cos(φ1)*math.Sin(φ2) - math.Sin(φ1)*math.Cos(φ2)*math.Cos(dλ)
	return math.Mod(deg(math.Atan2(y, x))+360, 360)
}

// cardinal renvoie la direction cardinale d'un cap (N, NE, E…).
func cardinal(bearing float64) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SO", "O", "NO"}
	return dirs[int(math.Round(bearing/45))%8]
}

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }
