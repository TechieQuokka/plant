package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newRemove() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "remove <name|#>...",
		Short: "Delete plants and their watering history",
		Long: `Delete plants and their watering history. Asks for confirmation
unless --yes is given. This cannot be undone. IDs of removed plants
are never reused.`,
		Annotations: map[string]string{
			"args": "  <name|#>...  Plant names or ID numbers shown in 'plant'",
		},
		Example: `  # Remove mint (asks to confirm)
  plant remove mint

  # Remove #2 and #4 without asking
  plant remove 2 4 --yes`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := loadApp(cmd, false)
			if err != nil {
				return err
			}
			targets, err := a.plants.FindAll(args)
			if err != nil {
				return err
			}
			var names []string
			for _, p := range targets {
				names = append(names, fmt.Sprintf("#%d %s", p.ID, p.Name))
			}
			if !yes {
				a.out("Remove %d %s and %s watering history? This cannot be undone.\n",
					len(targets), plural(len(targets), "plant", "plants"), plural(len(targets), "its", "their"))
				for _, n := range names {
					a.out("  %s\n", n)
				}
				if !confirm(cmd, "Continue?") {
					a.out("Canceled. Nothing removed.\n")
					return nil
				}
			}
			for _, p := range targets {
				a.plants.Remove(p.ID)
			}
			if err := a.savePlants(); err != nil {
				return err
			}
			a.out("✓ Removed %s\n", strings.Join(names, ", "))
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "Skip confirmation")
	return c
}
