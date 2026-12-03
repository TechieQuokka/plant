package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/TechieQuokka/plant/internal/config"
	"github.com/TechieQuokka/plant/internal/preset"
	"github.com/TechieQuokka/plant/internal/store"
	"github.com/TechieQuokka/plant/internal/weather"
)

func newInit() *cobra.Command {
	var (
		lat, lon, temp float64
		light          string
		humidity       int
	)
	c := &cobra.Command{
		Use:   "init",
		Short: "Set location and indoor environment",
		Long: `Set your location and indoor environment. Required before 'plant add'.

Weather forecasts for this location are used to estimate how fast
indoor air dries your plants' soil. Run again to update settings;
flags you leave out keep their previous values.`,
		Example: `  # Seoul, indoor 22°C, plants a bit away from the window
  plant init --lat 37.57 --lon 126.98 --light mid

  # Kitchen with cooking humidity, warmer room
  plant init --lat 37.57 --lon 126.98 --temp 24 --humidity-offset 5`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := loadApp(cmd, false)
			if err != nil {
				return err
			}
			// KMA forecasts cover South Korea only.
			if lat < 32 || lat > 44 || lon < 123 || lon > 133 {
				return fmt.Errorf("location %.4f, %.4f is outside the KMA forecast area (South Korea)", lat, lon)
			}
			s := a.settings
			if s == nil {
				s = &store.Settings{IndoorTemp: 22, Light: "mid"}
			}
			f := cmd.Flags()
			if f.Changed("temp") {
				if temp < 5 || temp > 40 {
					return fmt.Errorf("--temp %.1f out of range 5-40 °C", temp)
				}
				s.IndoorTemp = temp
			}
			if f.Changed("light") {
				if _, ok := preset.Light[light]; !ok {
					return fmt.Errorf("unknown --light %q (one of: near | mid | far)", light)
				}
				s.Light = light
			}
			if f.Changed("humidity-offset") {
				if humidity < 0 || humidity > 50 {
					return fmt.Errorf("--humidity-offset %d out of range 0-50", humidity)
				}
				s.HumidityOffset = humidity
			}

			nx, ny := weather.LatLonToGrid(lat, lon)
			gridChanged := s.NX != nx || s.NY != ny
			s.Lat, s.Lon, s.NX, s.NY = lat, lon, nx, ny
			if err := store.Save(a.paths.Settings, s); err != nil {
				return err
			}
			// Stored weather belongs to the old grid cell.
			if gridChanged {
				if err := store.Save(a.paths.Weather, &store.Weather{}); err != nil {
					return err
				}
			}

			a.out("✓ Settings saved\n")
			a.out("  Location  %.4f, %.4f (KMA grid %d,%d)\n", s.Lat, s.Lon, s.NX, s.NY)
			a.out("  Indoor    %.1f°C, light %s, humidity +%d%%p\n", s.IndoorTemp, s.Light, s.HumidityOffset)
			if _, err := config.LoadKey(a.paths); errors.Is(err, config.ErrNoKey) {
				a.warn("No weather API key found. Put it in %s or set %s.", a.paths.Key, config.KeyEnv)
			}
			a.flushWarnings()
			if len(a.plants.Items) == 0 {
				a.out("Next: add a plant with 'plant add <name>'.\n")
			}
			return nil
		},
	}
	f := c.Flags()
	f.SortFlags = false
	f.Float64Var(&lat, "lat", 0, "Latitude in degrees (required)")
	f.Float64Var(&lon, "lon", 0, "Longitude in degrees (required)")
	f.Float64Var(&temp, "temp", 22, "Indoor temperature in °C (warmer outdoor days override it)")
	f.StringVar(&light, "light", "mid", "Distance to window: near | mid | far")
	f.IntVar(&humidity, "humidity-offset", 0, "Extra indoor humidity in %p\ne.g. 5 for a kitchen with cooking steam")
	_ = c.MarkFlagRequired("lat")
	_ = c.MarkFlagRequired("lon")
	return c
}
