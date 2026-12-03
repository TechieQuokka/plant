package model

import (
	"math"
	"testing"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestSatVaporPressure(t *testing.T) {
	// FAO-56 Annex 2 table values.
	for _, tc := range []struct{ t, want float64 }{
		{0, 0.611}, {20, 2.338}, {22, 2.645}, {30, 4.243},
	} {
		if got := SatVaporPressure(tc.t); !near(got, tc.want, 0.002) {
			t.Errorf("e_s(%v) = %.4f, want %.3f", tc.t, got, tc.want)
		}
	}
}

func TestIndoorRHWinter(t *testing.T) {
	env := Env{IndoorTemp: 22}
	w := Weather{Temp: 2, RH: 60}
	// e_out = 0.6 * 0.7056 = 0.423; 0.423 / 2.645 = 0.16
	if got := IndoorRH(env, w); !near(got, 0.16, 0.005) {
		t.Errorf("IndoorRH = %.3f, want ~0.16", got)
	}
	env.HumidityOffset = 5
	if got := IndoorRH(env, w); !near(got, 0.21, 0.005) {
		t.Errorf("IndoorRH with offset = %.3f, want ~0.21", got)
	}
}

func TestIndoorRHClamped(t *testing.T) {
	env := Env{IndoorTemp: 22}
	if got := IndoorRH(env, Weather{Temp: 30, RH: 90}); got != maxIndoorRH {
		t.Errorf("humid summer RH = %.3f, want clamp %.2f", got, maxIndoorRH)
	}
	if got := IndoorRH(env, Weather{Temp: -15, RH: 30}); got != minIndoorRH {
		t.Errorf("dry winter RH = %.3f, want clamp %.2f", got, minIndoorRH)
	}
}

var (
	winterEnv     = Env{IndoorTemp: 22, WindowFactor: 0.5}
	winterWeather = Weather{Temp: 2, RH: 60, SkyFactor: 1}
	seedling9cm   = Plant{Kc: 0.7, Threshold: 0.5, Depth: 0.08, AW: 0.20}
)

func constWeather(w Weather) func(time.Time) Weather {
	return func(time.Time) Weather { return w }
}

func TestDailyETWinter(t *testing.T) {
	// VPD = 2.645 * 0.84 = 2.222; ET = 0.7 * (0.7*2.222 + 0.5*0.5) = 1.264
	if got := DailyET(winterEnv, 0.7, winterWeather); !near(got, 1.264, 0.01) {
		t.Errorf("DailyET = %.3f, want ~1.264", got)
	}
}

func TestPlantCapacity(t *testing.T) {
	if got := seedling9cm.TAW(); !near(got, 16, 1e-9) {
		t.Errorf("TAW = %v, want 16", got)
	}
	if got := seedling9cm.RAW(); !near(got, 8, 1e-9) {
		t.Errorf("RAW = %v, want 8", got)
	}
}

func TestPredictWeeklyInWinter(t *testing.T) {
	last := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w := constWeather(winterWeather)

	// RAW 8 / ET 1.264 = 6.3 -> due on day 7.
	tests := []struct {
		name      string
		today     time.Time
		daysLeft  int
		deficit   float64
		dueRatio  float64
		overRatio float64
	}{
		{"watered today", last, 7, 0, 0, 0},
		{"three days later", day.Add(last, 3), 4, 2 * 1.264, 2 * 1.264 / 8, 0},
		{"due day", day.Add(last, 7), 0, 6 * 1.264, 6 * 1.264 / 8, 0},
		{"overdue 3 days", day.Add(last, 10), -3, 9 * 1.264, 1, (9*1.264 - 8) / 8},
		{"wilted", day.Add(last, 30), -23, 16, 1, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Predict(seedling9cm, winterEnv, last, tc.today, w)
			if p.DaysLeft != tc.daysLeft {
				t.Errorf("DaysLeft = %d, want %d", p.DaysLeft, tc.daysLeft)
			}
			if !p.Due.Equal(day.Add(last, 7)) {
				t.Errorf("Due = %s, want %s", day.Format(p.Due), day.Format(day.Add(last, 7)))
			}
			if !near(p.Deficit, tc.deficit, 0.02) {
				t.Errorf("Deficit = %.3f, want %.3f", p.Deficit, tc.deficit)
			}
			if !near(p.DueRatio(), tc.dueRatio, 0.01) {
				t.Errorf("DueRatio = %.3f, want %.3f", p.DueRatio(), tc.dueRatio)
			}
			if !near(p.OverdueRatio(), tc.overRatio, 0.01) {
				t.Errorf("OverdueRatio = %.3f, want %.3f", p.OverdueRatio(), tc.overRatio)
			}
		})
	}
}

func TestPredictUsesDailyWeather(t *testing.T) {
	last := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	humid := Weather{Temp: 2, RH: 100, SkyFactor: 0}
	dry := winterWeather
	// A wetter first half must push the due day later than constant dry air.
	mixed := func(d time.Time) Weather {
		if day.Between(last, d) <= 3 {
			return humid
		}
		return dry
	}
	pDry := Predict(seedling9cm, winterEnv, last, last, constWeather(dry))
	pMixed := Predict(seedling9cm, winterEnv, last, last, mixed)
	if pMixed.DaysLeft <= pDry.DaysLeft {
		t.Errorf("mixed DaysLeft %d should exceed dry %d", pMixed.DaysLeft, pDry.DaysLeft)
	}
}

func TestPredictCapped(t *testing.T) {
	last := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	pl := seedling9cm
	pl.Kc = 0.001
	p := Predict(pl, winterEnv, last, last, constWeather(winterWeather))
	if !p.Capped || p.DaysLeft != MaxHorizon {
		t.Errorf("Capped=%v DaysLeft=%d, want capped at %d", p.Capped, p.DaysLeft, MaxHorizon)
	}
}
