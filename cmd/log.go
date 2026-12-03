package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/ui"
)

func newLog() *cobra.Command {
	return &cobra.Command{
		Use:   "log <name|#>",
		Short: "Show a plant's watering history",
		Long: `Show every recorded watering of a plant with the interval since the
previous one, the average interval, and the predicted next watering.`,
		Annotations: map[string]string{
			"args": "  <name|#>  Plant name or ID number shown in 'plant'",
		},
		Example: `  # History of basil
  plant log basil

  # History of plant #2
  plant log 2`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := loadApp(cmd, true)
			if err != nil {
				return err
			}
			p, err := a.plants.Find(args[0])
			if err != nil {
				return err
			}
			if err := a.loadWeather(); err != nil {
				return err
			}

			a.out("%s\n", ui.Bold.Render(fmt.Sprintf("Watering log — #%d %s", p.ID, p.Name)))
			a.out("%s\n\n", ui.Dim.Render(describe(p)))
			a.out("  %s  %s\n", ui.Dim.Render(ui.Pad("Date", 14)), ui.Dim.Render("Interval"))
			total, n := 0, 0
			for i, s := range p.Waterings {
				d, _ := day.Parse(s)
				interval := "-"
				if i > 0 {
					prev, _ := day.Parse(p.Waterings[i-1])
					gap := day.Between(prev, d)
					interval = fmt.Sprintf("%d %s", gap, plural(gap, "day", "days"))
					total += gap
					n++
				}
				a.out("  %s  %s\n", ui.Pad(day.Short(d), 14), interval)
			}
			a.out("\n")
			if n > 0 {
				a.out("  Average interval: %.1f days\n", float64(total)/float64(n))
			}
			a.out("  Next watering:    %s\n", dueSummary(a.predict(p)))
			a.flushWarnings()
			return nil
		},
	}
}
