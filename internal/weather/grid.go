package weather

import "math"

// KMA grid parameters (Lambert Conformal Conic projection, 5 km grid),
// as defined in the official KMA short-term forecast API guide.
const (
	earthRadiusKm = 6371.00877 // Earth radius (km)
	gridKm        = 5.0        // grid spacing (km)
	stdLat1       = 30.0       // standard latitude 1 (deg)
	stdLat2       = 60.0       // standard latitude 2 (deg)
	originLon     = 126.0      // origin longitude (deg)
	originLat     = 38.0       // origin latitude (deg)
	originX       = 43.0       // origin X (grid)
	originY       = 136.0      // origin Y (grid)
)

// LatLonToGrid converts WGS84 latitude/longitude to the KMA forecast grid (nx, ny).
func LatLonToGrid(lat, lon float64) (nx, ny int) {
	const deg = math.Pi / 180.0

	re := earthRadiusKm / gridKm
	slat1 := stdLat1 * deg
	slat2 := stdLat2 * deg
	olon := originLon * deg
	olat := originLat * deg

	sn := math.Tan(math.Pi*0.25+slat2*0.5) / math.Tan(math.Pi*0.25+slat1*0.5)
	sn = math.Log(math.Cos(slat1)/math.Cos(slat2)) / math.Log(sn)
	sf := math.Tan(math.Pi*0.25 + slat1*0.5)
	sf = math.Pow(sf, sn) * math.Cos(slat1) / sn
	ro := math.Tan(math.Pi*0.25 + olat*0.5)
	ro = re * sf / math.Pow(ro, sn)

	ra := math.Tan(math.Pi*0.25 + lat*deg*0.5)
	ra = re * sf / math.Pow(ra, sn)
	theta := lon*deg - olon
	if theta > math.Pi {
		theta -= 2.0 * math.Pi
	}
	if theta < -math.Pi {
		theta += 2.0 * math.Pi
	}
	theta *= sn

	nx = int(math.Floor(ra*math.Sin(theta) + originX + 0.5))
	ny = int(math.Floor(ro - ra*math.Cos(theta) + originY + 0.5))
	return nx, ny
}
