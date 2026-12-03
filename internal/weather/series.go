package weather

import (
	"sort"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/model"
	"github.com/TechieQuokka/plant/internal/store"
)

// minSlotsPerDay is the minimum number of hourly slots needed to trust a
// day's average (a forecast often covers only the end of the first day).
const minSlotsPerDay = 6

// Default is used when no weather has ever been fetched.
var Default = model.Weather{Temp: 10, RH: 60, SkyFactor: 0.6}

// SkyFactor maps a KMA SKY code to a daylight factor.
func SkyFactor(sky int) float64 {
	switch sky {
	case 1:
		return 1.0
	case 3:
		return 0.6
	case 4:
		return 0.35
	}
	return 0.6
}

// Aggregate turns hourly slots into per-day averages keyed by YYYY-MM-DD.
// Days with fewer than minSlotsPerDay slots are skipped.
func Aggregate(hours []Hourly, fetchedAt time.Time) map[string]store.DayWeather {
	type acc struct {
		temp, rh, sky float64
		n             int
	}
	sums := map[string]*acc{}
	for _, h := range hours {
		a := sums[h.Date]
		if a == nil {
			a = &acc{}
			sums[h.Date] = a
		}
		a.temp += h.Temp
		a.rh += h.RH
		a.sky += SkyFactor(h.Sky)
		a.n++
	}
	out := map[string]store.DayWeather{}
	for d, a := range sums {
		if a.n < minSlotsPerDay {
			continue
		}
		t, err := time.Parse("20060102", d)
		if err != nil {
			continue
		}
		n := float64(a.n)
		out[day.Format(t)] = store.DayWeather{
			Temp: a.temp / n, RH: a.rh / n, SkyFactor: a.sky / n, FetchedAt: fetchedAt,
		}
	}
	return out
}

// Merge stores the days into w; a newer forecast overwrites the same date.
func Merge(w *store.Weather, days map[string]store.DayWeather, fetchedAt time.Time) {
	if w.Days == nil {
		w.Days = map[string]store.DayWeather{}
	}
	for k, v := range days {
		if old, ok := w.Days[k]; !ok || !old.FetchedAt.After(v.FetchedAt) {
			w.Days[k] = v
		}
	}
	w.FetchedAt = fetchedAt
}

type known struct {
	d time.Time
	w model.Weather
}

// Resolver answers the weather of any day:
//   - a stored day is used as is;
//   - a missing past day is linearly interpolated between the nearest stored
//     days before and after it (or copies the only side available);
//   - a future day beyond the forecast uses the average of the forecast days
//     (today onward).
type Resolver struct {
	today     time.Time
	byDate    map[string]model.Weather
	known     []known
	future    model.Weather
	hasFuture bool
}

// NewResolver builds a resolver over the stored weather records.
func NewResolver(w *store.Weather, today time.Time) *Resolver {
	r := &Resolver{today: today, byDate: map[string]model.Weather{}}
	var sum model.Weather
	n := 0
	for k, v := range w.Days {
		d, err := day.Parse(k)
		if err != nil {
			continue
		}
		mw := model.Weather{Temp: v.Temp, RH: v.RH, SkyFactor: v.SkyFactor}
		r.byDate[k] = mw
		r.known = append(r.known, known{d, mw})
		if !d.Before(today) {
			sum.Temp += mw.Temp
			sum.RH += mw.RH
			sum.SkyFactor += mw.SkyFactor
			n++
		}
	}
	sort.Slice(r.known, func(i, j int) bool { return r.known[i].d.Before(r.known[j].d) })
	if n > 0 {
		f := float64(n)
		r.future = model.Weather{Temp: sum.Temp / f, RH: sum.RH / f, SkyFactor: sum.SkyFactor / f}
		r.hasFuture = true
	}
	return r
}

// Empty reports whether no weather has been stored at all.
func (r *Resolver) Empty() bool { return len(r.known) == 0 }

// For returns the weather of day d.
func (r *Resolver) For(d time.Time) model.Weather {
	if w, ok := r.byDate[day.Format(d)]; ok {
		return w
	}
	if len(r.known) == 0 {
		return Default
	}
	if d.After(r.today) {
		if r.hasFuture {
			return r.future
		}
		return r.known[len(r.known)-1].w
	}
	i := sort.Search(len(r.known), func(i int) bool { return r.known[i].d.After(d) })
	switch {
	case i == 0:
		return r.known[0].w
	case i == len(r.known):
		return r.known[i-1].w
	}
	a, b := r.known[i-1], r.known[i]
	t := float64(day.Between(a.d, d)) / float64(day.Between(a.d, b.d))
	return model.Weather{
		Temp:      lerp(a.w.Temp, b.w.Temp, t),
		RH:        lerp(a.w.RH, b.w.RH, t),
		SkyFactor: lerp(a.w.SkyFactor, b.w.SkyFactor, t),
	}
}

// MissingPast counts the days in [from, today) that have no stored weather
// and are therefore estimated.
func (r *Resolver) MissingPast(from time.Time) int {
	n := 0
	for d := from; d.Before(r.today); d = day.Add(d, 1) {
		if _, ok := r.byDate[day.Format(d)]; !ok {
			n++
		}
	}
	return n
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
