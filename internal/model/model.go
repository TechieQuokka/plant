// Package model implements the watering prediction: an indoor
// evapotranspiration estimate driven by vapor pressure deficit (VPD) and
// light, combined with a FAO-56 style soil water balance for a pot.
//
//	e_s(T)  = 0.6108 * exp(17.27 T / (T + 237.3))            [kPa]
//	RH_in   = RH_out * e_s(T_out) / e_s(T_in) + offset         (clamped)
//	VPD_in  = e_s(T_in) * (1 - RH_in)                          [kPa]
//	ET_c    = K_c * (alpha * VPD_in + beta * L)                [mm/day]
//	TAW     = 1000 * AW * Z                                     [mm]
//	RAW     = p * TAW                                           [mm]
//	D_t     = clamp(D_{t-1} + ET_c,t, 0, TAW),  D = 0 on the watering day
//	due day = first day whose cumulative ET_c reaches RAW
package model

import (
	"math"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
)

// Default coefficients. They are rough starting values tuned so that a
// typical seedling (Kc 0.7) in a 9cm plastic pot in a heated, dim room
// needs water about once a week.
const (
	DefaultAlpha = 0.7 // mm/day per kPa of indoor VPD
	DefaultBeta  = 0.5 // mm/day at full light index

	// Indoor relative humidity is clamped to a realistic range: heating
	// rarely drops a lived-in room below 10%, and air conditioning keeps
	// it from staying near saturation.
	minIndoorRH = 0.10
	maxIndoorRH = 0.75

	// MaxHorizon caps how far ahead a due day is searched.
	MaxHorizon = 90
)

// Env is the shared indoor environment set by 'plant init'.
type Env struct {
	IndoorTemp     float64 // °C
	HumidityOffset float64 // extra indoor RH in percentage points
	WindowFactor   float64 // 0..1, how much daylight reaches the plants
	Alpha, Beta    float64 // ET coefficients; zero means default
}

// Weather is one day of outdoor weather.
type Weather struct {
	Temp      float64 // daily mean outdoor temperature, °C
	RH        float64 // daily mean outdoor relative humidity, %
	SkyFactor float64 // 0..1, 1 = clear sky
}

// Plant holds the traits that drive one plant's water use.
type Plant struct {
	Kc        float64 // water-use coefficient
	Threshold float64 // p: fraction of TAW used before watering
	Depth     float64 // soil depth, m
	AW        float64 // available water fraction of the soil (θFC − θWP)
}

// SatVaporPressure returns the saturation vapor pressure at t °C in kPa.
func SatVaporPressure(t float64) float64 {
	return 0.6108 * math.Exp(17.27*t/(t+237.3))
}

// IndoorRH estimates indoor relative humidity (0..1). The outdoor vapor
// pressure is assumed to reach the room through ventilation.
func IndoorRH(env Env, w Weather) float64 {
	eOut := w.RH / 100 * SatVaporPressure(w.Temp)
	rh := eOut/SatVaporPressure(env.IndoorTemp) + env.HumidityOffset/100
	return clamp(rh, minIndoorRH, maxIndoorRH)
}

// IndoorVPD returns the indoor vapor pressure deficit in kPa.
func IndoorVPD(env Env, w Weather) float64 {
	return SatVaporPressure(env.IndoorTemp) * (1 - IndoorRH(env, w))
}

// DailyET returns the plant's water loss for one day in mm.
func DailyET(env Env, kc float64, w Weather) float64 {
	alpha, beta := env.Alpha, env.Beta
	if alpha == 0 {
		alpha = DefaultAlpha
	}
	if beta == 0 {
		beta = DefaultBeta
	}
	light := clamp(w.SkyFactor, 0, 1) * clamp(env.WindowFactor, 0, 1)
	return kc * (alpha*IndoorVPD(env, w) + beta*light)
}

// TAW returns the total available water of the pot in mm.
func (p Plant) TAW() float64 { return 1000 * p.AW * p.Depth }

// RAW returns the readily available water (watering threshold) in mm.
func (p Plant) RAW() float64 { return p.Threshold * p.TAW() }

// Prediction is the watering state of one plant on a given day.
type Prediction struct {
	Deficit  float64   // water deficit at the start of today, mm
	RAW, TAW float64   // thresholds, mm
	Due      time.Time // day on which the deficit reaches RAW
	DaysLeft int       // Due - today; 0 = water today, negative = overdue
	Capped   bool      // due day is beyond MaxHorizon
}

// Moisture returns the remaining available water as a fraction 0..1.
func (p Prediction) Moisture() float64 {
	if p.TAW <= 0 {
		return 0
	}
	return clamp(1-p.Deficit/p.TAW, 0, 1)
}

// DueRatio returns r = D / RAW before the due day (0..1).
func (p Prediction) DueRatio() float64 {
	if p.RAW <= 0 {
		return 1
	}
	return clamp(p.Deficit/p.RAW, 0, 1)
}

// OverdueRatio returns s = (D − RAW) / (TAW − RAW) once overdue (0..1).
func (p Prediction) OverdueRatio() float64 {
	if p.TAW <= p.RAW {
		return 1
	}
	return clamp((p.Deficit-p.RAW)/(p.TAW-p.RAW), 0, 1)
}

// Predict computes the watering state. lastWatered is the day the deficit
// was reset to zero; weatherFor returns the (observed, interpolated or
// forecast) weather of any day.
//
// The deficit shown for today is measured at the start of today, so on the
// due day the plant still looks pale green and turns red only afterwards.
func Predict(pl Plant, env Env, lastWatered, today time.Time, weatherFor func(time.Time) Weather) Prediction {
	pr := Prediction{RAW: pl.RAW(), TAW: pl.TAW()}

	deficit := 0.0 // deficit at the start of day d
	cum := 0.0     // cumulative ET since watering (not capped at TAW)
	found := false
	limit := day.Add(today, MaxHorizon)
	for d := day.Add(lastWatered, 1); !d.After(limit); d = day.Add(d, 1) {
		if d.Equal(today) {
			pr.Deficit = deficit
		}
		et := DailyET(env, pl.Kc, weatherFor(d))
		cum += et
		deficit = math.Min(deficit+et, pr.TAW)
		if !found && cum >= pr.RAW {
			pr.Due, found = d, true
		}
		if found && !d.Before(today) {
			break
		}
	}
	if !found {
		pr.Due, pr.Capped = limit, true
	}
	pr.DaysLeft = day.Between(today, pr.Due)
	return pr
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}
