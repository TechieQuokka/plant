package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/store"
	"github.com/TechieQuokka/plant/internal/ui"
)

func newWater() *cobra.Command {
	var (
		date        string
		due, cancel bool
		yes         bool
	)
	c := &cobra.Command{
		Use:   "water [name|#]...",
		Short: "Record watering (resets the countdown)",
		Long: `Record that you watered plants. Resets their water deficit to zero
and starts a new countdown to the next watering day.

Give plant names or IDs, or use --due to record every plant that is
due today or overdue. --cancel undoes the most recent record.`,
		Annotations: map[string]string{
			"args": "  [name|#]...  Plant names or ID numbers shown in 'plant'",
		},
		Example: `  # Watered basil just now
  plant water basil

  # Watered plants #1 and #3
  plant water 1 3

  # Watered everything that was due (asks to confirm)
  plant water --due

  # Forgot to record yesterday's watering
  plant water basil --date 2026-12-02

  # Recorded the wrong plant, undo it
  plant water 2 --cancel`,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			switch {
			case len(args) == 0 && !due:
				return errors.New("give plant names/IDs or --due (see 'plant water --help')")
			case len(args) > 0 && due:
				return errors.New("use either plant names/IDs or --due, not both")
			case cancel && (due || f.Changed("date")):
				return errors.New("--cancel cannot be combined with --due or --date")
			case yes && !due:
				return errors.New("--yes is only used with --due")
			}
			a, err := loadApp(cmd, true)
			if err != nil {
				return err
			}
			when, err := parseDate(date, a.today)
			if err != nil {
				return err
			}
			if cancel {
				return cancelWatering(a, args)
			}

			var targets []*store.Plant
			if due {
				if len(a.plants.Items) == 0 {
					a.out("No plants yet. Add one with 'plant add <name>'.\n")
					return nil
				}
				if err := a.loadWeather(); err != nil {
					return err
				}
				for _, p := range a.plants.Items {
					if a.predict(p).DaysLeft <= 0 {
						targets = append(targets, p)
					}
				}
				if len(targets) == 0 {
					a.out("No plants are due today.\n")
					a.flushWarnings()
					return nil
				}
				a.out("%d %s due:\n", len(targets), plural(len(targets), "plant is", "plants are"))
				for _, p := range targets {
					pr := a.predict(p)
					a.out("  #%d %s %s\n", p.ID, ui.Pad(p.Name, 10), ui.Paint(pr, ui.DDay(pr)))
				}
				question := "Record watering for it?"
				if len(targets) > 1 {
					question = fmt.Sprintf("Record watering for all %d?", len(targets))
				}
				if !yes && !confirm(cmd, question) {
					a.out("Canceled. Nothing recorded.\n")
					return nil
				}
			} else if targets, err = a.plants.FindAll(args); err != nil {
				return err
			}

			var skipped []string
			for _, p := range targets {
				if !p.AddWatering(when) {
					skipped = append(skipped, p.Name)
				}
			}
			if err := a.savePlants(); err != nil {
				return err
			}
			if !due { // with --due the weather is already loaded
				if err := a.loadWeather(); err != nil {
					return err
				}
			}

			if due {
				var next []string
				for _, p := range targets {
					pr := a.predict(p)
					next = append(next, p.Name+" "+ui.Paint(pr, ui.DDay(pr)))
				}
				a.out("✓ Watered %d %s. Next: %s\n", len(targets), plural(len(targets), "plant", "plants"), strings.Join(next, ", "))
			} else {
				for _, p := range targets {
					a.out("✓ Watered #%d %s on %s. Next: %s\n", p.ID, p.Name, day.Short(when), dueSummary(a.predict(p)))
				}
			}
			for _, n := range skipped {
				a.out("  (%s already had a watering on %s)\n", n, day.Short(when))
			}
			a.flushWarnings()
			return nil
		},
	}
	f := c.Flags()
	f.SortFlags = false
	f.BoolVar(&due, "due", false, "All plants due today or overdue")
	f.StringVar(&date, "date", "", "Watering date if not today, YYYY-MM-DD")
	f.BoolVar(&cancel, "cancel", false, "Undo the most recent watering record")
	f.BoolVarP(&yes, "yes", "y", false, "Skip confirmation (with --due)")
	return c
}

func cancelWatering(a *app, refs []string) error {
	targets, err := a.plants.FindAll(refs)
	if err != nil {
		return err
	}
	var undone []*store.Plant
	var removed []string
	for _, p := range targets {
		if len(p.Waterings) <= 1 {
			a.out("✗ #%d %s: nothing to undo (only the initial record remains)\n", p.ID, p.Name)
			continue
		}
		last := p.Waterings[len(p.Waterings)-1]
		p.Waterings = p.Waterings[:len(p.Waterings)-1]
		undone = append(undone, p)
		removed = append(removed, last)
	}
	if len(undone) == 0 {
		return nil
	}
	if err := a.savePlants(); err != nil {
		return err
	}
	if err := a.loadWeather(); err != nil {
		return err
	}
	for i, p := range undone {
		d, _ := day.Parse(removed[i])
		pr := a.predict(p)
		a.out("#%d %s: Canceled watering on %s. Last watered: %s (%s)\n",
			p.ID, p.Name, d.Format("Jan 2"), p.LastWatered().Format("Jan 2"), ui.Paint(pr, ui.DDay(pr)))
	}
	a.flushWarnings()
	return nil
}
