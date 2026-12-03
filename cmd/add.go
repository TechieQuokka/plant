package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/TechieQuokka/plant/internal/day"
	"github.com/TechieQuokka/plant/internal/preset"
	"github.com/TechieQuokka/plant/internal/store"
)

// traitFlags are the plant trait flags shared by 'add' and 'edit'.
type traitFlags struct {
	typ, pot, soil string
	kc, threshold  float64
}

func (t *traitFlags) register(f *pflag.FlagSet, withDefaults bool) {
	kcUsage := "Plant water-use coefficient\n0.3 = succulent, 0.7 = typical seedling, 1.0+ = thirsty"
	thUsage := "Fraction of available water used before watering\nrange 0.3 - 0.7, lower = water more often"
	f.StringVar(&t.typ, "type", "", "Species preset that fills kc, threshold and soil\none of: "+preset.SpeciesNames())
	if withDefaults {
		f.Float64Var(&t.kc, "kc", preset.DefaultKc, kcUsage)
		f.StringVar(&t.pot, "pot", preset.DefaultPot, "Plastic nursery pot diameter\none of: "+preset.PotNames())
		f.StringVar(&t.soil, "soil", preset.DefaultSoil, "Soil type\none of: "+preset.SoilNames())
		f.Float64Var(&t.threshold, "threshold", preset.DefaultThreshold, thUsage)
		return
	}
	f.Float64Var(&t.kc, "kc", 0, kcUsage)
	f.StringVar(&t.pot, "pot", "", "Plastic nursery pot diameter\none of: "+preset.PotNames())
	f.StringVar(&t.soil, "soil", "", "Soil type\none of: "+preset.SoilNames())
	f.Float64Var(&t.threshold, "threshold", 0, thUsage)
}

// apply writes the given trait flags into p. A --type preset fills kc,
// threshold and soil unless those flags are given explicitly. It returns a
// list of "field old → new" changes.
func (t *traitFlags) apply(f *pflag.FlagSet, p *store.Plant) ([]string, error) {
	var changes []string
	set := func(field, old, new string) {
		if old != new {
			changes = append(changes, fmt.Sprintf("%s %s → %s", field, old, new))
		}
	}
	kc, th, soil := p.Kc, p.Threshold, p.Soil
	if f.Changed("type") {
		sp, err := preset.FindSpecies(t.typ)
		if err != nil {
			return nil, err
		}
		set("type", orDash(p.Type), sp.Name)
		p.Type = sp.Name
		kc, th, soil = sp.Kc, sp.Threshold, sp.Soil
	}
	if f.Changed("kc") {
		kc = t.kc
	}
	if f.Changed("threshold") {
		th = t.threshold
	}
	if f.Changed("soil") {
		soil = t.soil
	}
	if kc < 0.05 || kc > 1.5 {
		return nil, fmt.Errorf("--kc %.2f out of range 0.05-1.5", kc)
	}
	if th < 0.3 || th > 0.7 {
		return nil, fmt.Errorf("--threshold %.2f out of range 0.3-0.7", th)
	}
	s, err := preset.FindSoil(soil)
	if err != nil {
		return nil, err
	}
	pot := p.Pot
	if f.Changed("pot") {
		pt, err := preset.FindPot(t.pot)
		if err != nil {
			return nil, err
		}
		pot = pt.Name
	}
	set("kc", fmt.Sprintf("%.2f", p.Kc), fmt.Sprintf("%.2f", kc))
	set("threshold", fmt.Sprintf("%.2f", p.Threshold), fmt.Sprintf("%.2f", th))
	set("soil", p.Soil, s.Name)
	set("pot", p.Pot, pot)
	p.Kc, p.Threshold, p.Soil, p.Pot = kc, th, s.Name, pot
	return changes, nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// describe summarizes a plant's traits on one line.
func describe(p *store.Plant) string {
	parts := []string{}
	if p.Type != "" {
		parts = append(parts, "type "+p.Type)
	}
	parts = append(parts, fmt.Sprintf("kc %.2f", p.Kc), p.Pot+" pot", p.Soil+" soil",
		fmt.Sprintf("threshold %.2f", p.Threshold))
	return strings.Join(parts, ", ")
}

func newAdd() *cobra.Command {
	var (
		t       traitFlags
		watered string
	)
	c := &cobra.Command{
		Use:   "add <name>",
		Short: "Register a plant",
		Long: `Register a plant and predict its watering schedule.

The next watering day is calculated from the plant's traits, the pot
and soil water capacity, and the weather forecast for your location
(set via 'plant init'). The water deficit grows each day; when it
reaches the threshold, it is time to water.`,
		Annotations: map[string]string{
			"args": "  <name>    Unique plant name, no spaces, not purely numeric (e.g. basil, mint-2)",
		},
		Example: `  # Register basil watered today, using the basil preset
  plant add basil --type basil

  # Seedling in a 10.5cm pot, watered on Dec 1
  plant add pepper --kc 0.6 --pot 10.5cm --watered 2026-12-01

  # Drought-tolerant plant, let it dry out more
  plant add rosemary --kc 0.4 --threshold 0.65`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := loadApp(cmd, true)
			if err != nil {
				return err
			}
			name := args[0]
			if err := a.plants.ValidateName(name, nil); err != nil {
				return err
			}
			when, err := parseDate(watered, a.today)
			if err != nil {
				return err
			}
			p := &store.Plant{
				Name: name, Kc: preset.DefaultKc, Threshold: preset.DefaultThreshold,
				Pot: preset.DefaultPot, Soil: preset.DefaultSoil,
			}
			if _, err := t.apply(cmd.Flags(), p); err != nil {
				return err
			}
			p.AddWatering(when)
			a.plants.Add(p)
			if err := a.savePlants(); err != nil {
				return err
			}
			if err := a.loadWeather(); err != nil {
				return err
			}
			pr := a.predict(p)
			a.out("✓ Added #%d %s (%s)\n", p.ID, p.Name, describe(p))
			a.out("  Last watered %s → next watering %s\n", day.Short(when), dueSummary(pr))
			a.flushWarnings()
			return nil
		},
	}
	f := c.Flags()
	f.SortFlags = false
	t.register(f, true)
	f.StringVar(&watered, "watered", "", "Last watered date, YYYY-MM-DD (default today)")
	return c
}

func newEdit() *cobra.Command {
	var (
		t       traitFlags
		newName string
	)
	c := &cobra.Command{
		Use:   "edit <name|#>",
		Short: "Change a plant's name or traits",
		Long: `Change a registered plant's name or traits. Only the given flags
are updated; the watering history is kept and the schedule is
recalculated. Watering dates are changed with 'plant water'.`,
		Annotations: map[string]string{
			"args": "  <name|#>  Plant name or ID number shown in 'plant'",
		},
		Example: `  # Moved basil into a bigger pot
  plant edit basil --pot 12cm

  # Rename plant #2 and apply the pepper preset
  plant edit 2 --name pepper-red --type pepper`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if f.NFlag() == 0 {
				return fmt.Errorf("nothing to change: give at least one flag (see 'plant edit --help')")
			}
			a, err := loadApp(cmd, true)
			if err != nil {
				return err
			}
			p, err := a.plants.Find(args[0])
			if err != nil {
				return err
			}
			var changes []string
			if f.Changed("name") {
				if err := a.plants.ValidateName(newName, p); err != nil {
					return err
				}
				if newName != p.Name {
					changes = append(changes, fmt.Sprintf("name %s → %s", p.Name, newName))
					p.Name = newName
				}
			}
			traitChanges, err := t.apply(f, p)
			if err != nil {
				return err
			}
			changes = append(changes, traitChanges...)
			if len(changes) == 0 {
				a.out("No changes for #%d %s.\n", p.ID, p.Name)
				return nil
			}
			if err := a.savePlants(); err != nil {
				return err
			}
			if err := a.loadWeather(); err != nil {
				return err
			}
			a.out("✓ Updated #%d %s: %s\n", p.ID, p.Name, strings.Join(changes, ", "))
			a.out("  Next watering %s\n", dueSummary(a.predict(p)))
			a.flushWarnings()
			return nil
		},
	}
	f := c.Flags()
	f.SortFlags = false
	f.StringVar(&newName, "name", "", "New plant name (no spaces, not purely numeric)")
	t.register(f, false)
	return c
}
