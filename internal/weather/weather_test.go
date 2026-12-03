package weather

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/store"
)

func TestLatLonToGrid(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lat, lon float64
		nx, ny   int
	}{
		{"Seoul Jongno-gu", 37.5735, 126.9790, 60, 127},
		{"Seoul Gangnam-gu", 37.5172, 127.0473, 61, 126},
	} {
		nx, ny := LatLonToGrid(tc.lat, tc.lon)
		if nx != tc.nx || ny != tc.ny {
			t.Errorf("%s: got (%d,%d), want (%d,%d)", tc.name, nx, ny, tc.nx, tc.ny)
		}
	}
}

func TestBaseTime(t *testing.T) {
	for _, tc := range []struct{ now, date, hhmm string }{
		{"2026-12-03 01:30", "20261202", "2300"},
		{"2026-12-03 02:05", "20261202", "2300"},
		{"2026-12-03 02:15", "20261203", "0200"},
		{"2026-12-03 13:59", "20261203", "1100"},
		{"2026-12-03 23:40", "20261203", "2300"},
	} {
		now, _ := time.ParseInLocation("2006-01-02 15:04", tc.now, day.KST)
		d, h := BaseTime(now)
		if d != tc.date || h != tc.hhmm {
			t.Errorf("BaseTime(%s) = %s %s, want %s %s", tc.now, d, h, tc.date, tc.hhmm)
		}
	}
}

func TestAggregateSkipsPartialDays(t *testing.T) {
	var hours []Hourly
	for i := 0; i < 24; i++ {
		hours = append(hours, Hourly{Date: "20261204", Temp: float64(i), RH: 50, Sky: 1})
	}
	hours = append(hours, Hourly{Date: "20261203", Temp: 5, RH: 40, Sky: 4})
	got := Aggregate(hours, time.Now())
	if len(got) != 1 {
		t.Fatalf("days = %v, want only 2026-12-04", got)
	}
	d := got["2026-12-04"]
	if d.Temp != 11.5 || d.RH != 50 || d.SkyFactor != 1 {
		t.Errorf("aggregate = %+v", d)
	}
}

func TestMergeNewerWins(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := old.Add(time.Hour)
	w := &store.Weather{Days: map[string]store.DayWeather{"2026-12-03": {Temp: 1, FetchedAt: newer}}}
	Merge(w, map[string]store.DayWeather{"2026-12-03": {Temp: 9, FetchedAt: old}}, old)
	if w.Days["2026-12-03"].Temp != 1 {
		t.Error("older forecast overwrote newer one")
	}
	Merge(w, map[string]store.DayWeather{"2026-12-03": {Temp: 7, FetchedAt: newer.Add(time.Hour)}}, newer)
	if w.Days["2026-12-03"].Temp != 7 {
		t.Error("newer forecast did not overwrite")
	}
}

func d(s string) time.Time { t, _ := day.Parse(s); return t }

func TestResolverInterpolatesAndAverages(t *testing.T) {
	w := &store.Weather{Days: map[string]store.DayWeather{
		"2026-12-01": {Temp: 0, RH: 40, SkyFactor: 1},
		"2026-12-05": {Temp: 8, RH: 80, SkyFactor: 0.2},  // today
		"2026-12-06": {Temp: 10, RH: 60, SkyFactor: 0.6}, // forecast
	}}
	r := NewResolver(w, d("2026-12-05"))

	// Past gap: Dec 3 is halfway between Dec 1 and Dec 5.
	got := r.For(d("2026-12-03"))
	if got.Temp != 4 || got.RH != 60 || math.Abs(got.SkyFactor-0.6) > 1e-9 {
		t.Errorf("interpolated = %+v", got)
	}
	// Before the first record: nearest value.
	if got := r.For(d("2026-11-28")); got.Temp != 0 {
		t.Errorf("before first = %+v", got)
	}
	// Beyond the forecast: average of today and later.
	if got := r.For(d("2026-12-20")); got.Temp != 9 || got.RH != 70 {
		t.Errorf("future average = %+v", got)
	}
	if n := r.MissingPast(d("2026-12-01")); n != 3 {
		t.Errorf("MissingPast = %d, want 3 (Dec 2-4)", n)
	}
}

func TestResolverEmptyUsesDefault(t *testing.T) {
	r := NewResolver(&store.Weather{}, d("2026-12-05"))
	if !r.Empty() || r.For(d("2026-12-05")) != Default {
		t.Error("empty resolver should return Default")
	}
}

func TestForecastParsesAndHidesKey(t *testing.T) {
	const secret = "SECRET-KEY-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("serviceKey") != secret {
			http.Error(w, "bad key", http.StatusUnauthorized)
			return
		}
		var items []string
		for h := 0; h < 24; h++ {
			tm := fmt.Sprintf("%02d00", h)
			for _, c := range [][2]string{{"TMP", "5"}, {"REH", "55"}, {"SKY", "3"}, {"POP", "10"}} {
				items = append(items, fmt.Sprintf(
					`{"category":%q,"fcstDate":"20261204","fcstTime":%q,"fcstValue":%q}`, c[0], tm, c[1]))
			}
		}
		fmt.Fprintf(w, `{"response":{"header":{"resultCode":"00","resultMsg":"OK"},`+
			`"body":{"totalCount":%d,"items":{"item":[%s]}}}}`, len(items), strings.Join(items, ","))
	}))
	defer srv.Close()

	c := &Client{ServiceKey: secret, BaseURL: srv.URL}
	hours, err := c.Forecast(context.Background(), 60, 127, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(hours) != 24 || hours[0].Temp != 5 || hours[0].RH != 55 || hours[0].Sky != 3 {
		t.Errorf("hours = %d, first = %+v", len(hours), hours[0])
	}

	// Errors must never contain the key.
	bad := &Client{ServiceKey: secret, BaseURL: "http://127.0.0.1:1"}
	_, err = bad.Forecast(context.Background(), 60, 127, time.Now())
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("connection error leaked key or was nil: %v", err)
	}
}
