package model

import (
	"math"
	"testing"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func date(s string) time.Time { t, _ := day.Parse(s); return t }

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

func TestIndoorTempFollowsWarmOutdoors(t *testing.T) {
	env := Env{IndoorTemp: 20}
	if got := IndoorTemp(env, Weather{Temp: 2}); got != 20 {
		t.Errorf("winter indoor = %v, want set point 20", got)
	}
	if got := IndoorTemp(env, Weather{Temp: 27}); got != 27 {
		t.Errorf("summer indoor = %v, want outdoor 27", got)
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

func TestExtraterrestrialRadiation(t *testing.T) {
	// FAO-56 Example 8: 20°S on 3 September (J = 246) gives Ra = 32.2 MJ/m²/day.
	if got := ExtraterrestrialRadiation(-20, 246) / 0.408; !near(got, 32.2, 0.1) {
		t.Errorf("Ra 20S Sep 3 = %.2f MJ, want 32.2", got)
	}
	// Seoul: summer solstice Ra is roughly 2.5-3x the winter solstice value.
	ratio := ExtraterrestrialRadiation(37.5, 172) / ExtraterrestrialRadiation(37.5, 355)
	if ratio < 2.4 || ratio > 3.0 {
		t.Errorf("Seoul Jun/Dec Ra ratio = %.2f, want 2.4-3.0", ratio)
	}
}

func TestSeasonalLightSeoul(t *testing.T) {
	dec := SeasonalLight(37.5, date("2026-12-21"))
	jun := SeasonalLight(37.5, date("2026-06-21"))
	if dec < 0.45 || dec > 0.65 || jun < 1.35 || jun > 1.55 {
		t.Errorf("seasonal light Dec %.2f, Jun %.2f; want ~0.55 / ~1.45", dec, jun)
	}
}

func TestGrowthFactorRange(t *testing.T) {
	if got := GrowthFactor(date("2026-07-15")); !near(got, 1.10, 0.005) {
		t.Errorf("July growth = %.3f, want 1.10", got)
	}
	if got := GrowthFactor(date("2026-01-14")); !near(got, 0.80, 0.005) {
		t.Errorf("January growth = %.3f, want 0.80", got)
	}
}

var (
	kitchen     = Env{IndoorTemp: 22, WindowFactor: 0.5, Latitude: 37.5}
	winterDay   = Weather{Temp: 2, RH: 60, SkyFactor: 1}
	summerDay   = Weather{Temp: 27, RH: 75, SkyFactor: 0.6}
	seedling9cm = Plant{Kc: 0.7, Threshold: 0.5, Depth: 0.08, AW: 0.20}
)

func TestDefaultsGiveWeeklyWinterFasterSummer(t *testing.T) {
	winter := DailyET(kitchen, 0.7, date("2026-12-15"), winterDay)
	summer := DailyET(kitchen, 0.7, date("2026-07-15"), summerDay)
	// RAW 8 mm: ~7 days in winter, ~5 days in summer.
	if days := 8 / winter; days < 6 || days > 8 {
		t.Errorf("winter interval %.1f days (ET %.2f), want ~7", days, winter)
	}
	if days := 8 / summer; days < 4 || days > 6.5 {
		t.Errorf("summer interval %.1f days (ET %.2f), want ~5", days, summer)
	}
	if summer <= winter {
		t.Errorf("summer ET %.2f should exceed winter ET %.2f", summer, winter)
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

func constWeather(w Weather) func(time.Time) Weather {
	return func(time.Time) Weather { return w }
}

// expected replays the water balance independently of Predict.
func expected(pl Plant, env Env, last, today time.Time, w Weather) (due time.Time, deficit float64) {
	cum, def := 0.0, 0.0
	for d := day.Add(last, 1); ; d = day.Add(d, 1) {
		if d.Equal(today) {
			deficit = def
		}
		et := DailyET(env, pl.Kc, d, w)
		cum += et
		def = math.Min(def+et, pl.TAW())
		if due.IsZero() && cum >= pl.RAW() {
			due = d
		}
		if !due.IsZero() && !d.Before(today) {
			return due, deficit
		}
	}
}

func TestPredictMatchesWaterBalance(t *testing.T) {
	last := date("2026-12-01")
	for _, offset := range []int{0, 3, 7, 10, 30} {
		today := day.Add(last, offset)
		p := Predict(seedling9cm, kitchen, last, today, constWeather(winterDay))
		due, deficit := expected(seedling9cm, kitchen, last, today, winterDay)
		if !p.Due.Equal(due) || p.DaysLeft != day.Between(today, due) {
			t.Errorf("+%d: Due %s DaysLeft %d, want %s", offset, day.Format(p.Due), p.DaysLeft, day.Format(due))
		}
		if !near(p.Deficit, deficit, 1e-9) {
			t.Errorf("+%d: Deficit %.3f, want %.3f", offset, p.Deficit, deficit)
		}
	}
	// Watered today: nothing used yet, color ratios at zero.
	p := Predict(seedling9cm, kitchen, last, last, constWeather(winterDay))
	if p.Deficit != 0 || p.DueRatio() != 0 || p.DaysLeft <= 0 {
		t.Errorf("watered today: %+v", p)
	}
	// Long overdue: soil fully dry.
	p = Predict(seedling9cm, kitchen, last, day.Add(last, 40), constWeather(winterDay))
	if p.Deficit != p.TAW || p.OverdueRatio() != 1 || p.DaysLeft >= 0 {
		t.Errorf("wilted: %+v", p)
	}
}

func TestPredictUsesDailyWeather(t *testing.T) {
	last := date("2026-12-01")
	humid := Weather{Temp: 2, RH: 100, SkyFactor: 0}
	mixed := func(d time.Time) Weather {
		if day.Between(last, d) <= 3 {
			return humid
		}
		return winterDay
	}
	pDry := Predict(seedling9cm, kitchen, last, last, constWeather(winterDay))
	pMixed := Predict(seedling9cm, kitchen, last, last, mixed)
	if pMixed.DaysLeft <= pDry.DaysLeft {
		t.Errorf("mixed DaysLeft %d should exceed dry %d", pMixed.DaysLeft, pDry.DaysLeft)
	}
}

func TestPredictCapped(t *testing.T) {
	last := date("2026-12-01")
	pl := seedling9cm
	pl.Kc = 0.001
	p := Predict(pl, kitchen, last, last, constWeather(winterDay))
	if !p.Capped || p.DaysLeft != MaxHorizon {
		t.Errorf("Capped=%v DaysLeft=%d, want capped at %d", p.Capped, p.DaysLeft, MaxHorizon)
	}
}
