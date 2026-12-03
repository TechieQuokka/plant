package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/TechieQuokka/plant/internal/config"
	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/model"
	"github.com/TechieQuokka/plant/internal/preset"
	"github.com/TechieQuokka/plant/internal/store"
	"github.com/TechieQuokka/plant/internal/ui"
	"github.com/TechieQuokka/plant/internal/weather"
)

// refreshAfter is how long fetched forecasts are reused before refetching.
const refreshAfter = 3 * time.Hour

// app bundles everything a command needs for one run.
type app struct {
	cmd      *cobra.Command
	paths    config.Paths
	today    time.Time
	settings *store.Settings
	plants   *store.Plants
	weather  *store.Weather
	resolver *weather.Resolver
	warnings []string
}

// loadApp loads paths, settings and plants. When needSettings is true and
// 'plant init' has not been run, it returns store.ErrNotInitialized.
func loadApp(cmd *cobra.Command, needSettings bool) (*app, error) {
	paths, err := config.Resolve()
	if err != nil {
		return nil, err
	}
	a := &app{cmd: cmd, paths: paths, today: day.Today()}
	a.settings, err = store.LoadSettings(paths.Settings)
	if err != nil && (needSettings || !errors.Is(err, store.ErrNotInitialized)) {
		return nil, err
	}
	if a.plants, err = store.LoadPlants(paths.Plants); err != nil {
		return nil, err
	}
	return a, nil
}

// loadWeather loads stored weather, refreshes the forecast when it is stale,
// prunes old records and prepares the resolver. Fetch problems become
// warnings: the CLI keeps working with stored or default weather.
func (a *app) loadWeather() error {
	var err error
	if a.weather, err = store.LoadWeather(a.paths.Weather); err != nil {
		return err
	}
	_, haveToday := a.weather.Days[day.Format(a.today)]
	if time.Since(a.weather.FetchedAt) > refreshAfter || !haveToday {
		if err := a.fetch(); errors.Is(err, config.ErrNoKey) {
			a.warn("No weather API key (%s). Using stored weather.", a.paths.Key)
		} else if err != nil {
			a.warn("Weather update failed: %v. Using stored weather.", err)
		}
	}
	if oldest, ok := a.oldestWatering(); ok {
		a.weather.Prune(day.Add(oldest, -1))
	}
	if err := store.Save(a.paths.Weather, a.weather); err != nil {
		return err
	}
	a.resolver = weather.NewResolver(a.weather, a.today)
	if a.resolver.Empty() {
		a.warn("No weather data yet. Using default values.")
	} else if oldest, ok := a.oldestWatering(); ok {
		if n := a.resolver.MissingPast(day.Add(oldest, 1)); n > 0 {
			a.warn("Weather for %d %s was estimated (no forecast stored for those days).", n, plural(n, "day", "days"))
		}
	}
	return nil
}

func (a *app) fetch() error {
	key, err := config.LoadKey(a.paths)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	now := time.Now()
	c := &weather.Client{ServiceKey: key}
	hours, err := c.Forecast(ctx, a.settings.NX, a.settings.NY, now)
	if err != nil {
		return err
	}
	weather.Merge(a.weather, weather.Aggregate(hours, now), now)
	return nil
}

func (a *app) oldestWatering() (time.Time, bool) {
	var oldest time.Time
	for _, p := range a.plants.Items {
		if lw := p.LastWatered(); oldest.IsZero() || lw.Before(oldest) {
			oldest = lw
		}
	}
	return oldest, !oldest.IsZero()
}

func (a *app) env() model.Env {
	return model.Env{
		IndoorTemp:     a.settings.IndoorTemp,
		HumidityOffset: float64(a.settings.HumidityOffset),
		WindowFactor:   preset.Light[a.settings.Light],
		Latitude:       a.settings.Lat,
	}
}

// predict computes the watering state of p. loadWeather must run first.
func (a *app) predict(p *store.Plant) model.Prediction {
	pot, _ := preset.FindPot(p.Pot)
	soil, _ := preset.FindSoil(p.Soil)
	spec := model.Plant{Kc: p.Kc, Threshold: p.Threshold, Depth: pot.Depth, AW: soil.AW}
	return model.Predict(spec, a.env(), p.LastWatered(), a.today, a.resolver.For)
}

func (a *app) savePlants() error { return store.Save(a.paths.Plants, a.plants) }

func (a *app) warn(format string, args ...any) {
	a.warnings = append(a.warnings, fmt.Sprintf(format, args...))
}

// out writes to stdout, downsampling or stripping colors as the terminal
// requires (NO_COLOR is honored).
func (a *app) out(format string, args ...any) {
	lipgloss.Fprint(a.cmd.OutOrStdout(), fmt.Sprintf(format, args...))
}

func (a *app) flushWarnings() {
	for _, w := range a.warnings {
		a.out("%s\n", ui.Warn.Render("⚠ "+w))
	}
	a.warnings = nil
}

// nextText describes when to water next, e.g. "Next: Dec 8 (Tue)".
func nextText(p model.Prediction) string {
	switch {
	case p.Capped:
		return "Next: after " + day.Short(p.Due)
	case p.DaysLeft > 0:
		return "Next: " + day.Short(p.Due)
	case p.DaysLeft == 0:
		return "Water today!"
	}
	n := -p.DaysLeft
	return fmt.Sprintf("Overdue by %d %s", n, plural(n, "day", "days"))
}

// dueSummary is a colored one-liner such as "Dec 10 (Thu), D-7".
func dueSummary(p model.Prediction) string {
	return fmt.Sprintf("%s, %s", day.Short(p.Due), ui.Paint(p, ui.DDay(p)))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// confirm asks a yes/no question on stdin; only "y" or "yes" confirms.
func confirm(cmd *cobra.Command, question string) bool {
	fmt.Fprintf(cmd.OutOrStdout(), "%s [y/N] ", question)
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// parseDate parses an optional --date/--watered value; it must not be in
// the future.
func parseDate(s string, today time.Time) (time.Time, error) {
	if s == "" || s == "today" {
		return today, nil
	}
	d, err := day.Parse(s)
	if err != nil {
		return time.Time{}, err
	}
	if d.After(today) {
		return time.Time{}, fmt.Errorf("date %s is in the future", s)
	}
	return d, nil
}
