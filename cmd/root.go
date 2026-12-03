// Package cmd implements the plant CLI commands.
package cmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/TechieQuokka/plant/internal/model"
	"github.com/TechieQuokka/plant/internal/ui"
)

// Version is the CLI version.
const Version = "1.0.0"

// NewRoot builds the command tree.
func NewRoot() *cobra.Command {
	cobra.EnableCommandSorting = false

	root := &cobra.Command{
		Use:           "plant",
		Version:       Version,
		Short:         "Show watering status of all plants",
		Long:          "plant - keep your plants watered on schedule",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runStatus,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(newInit(), newAdd(), newWater(), newEdit(), newRemove(), newLog())
	for _, c := range append(root.Commands(), root) {
		c.Flags().BoolP("help", "h", false, "Show this help")
	}
	root.SetHelpFunc(func(c *cobra.Command, _ []string) {
		if c == root {
			printTree(c.OutOrStdout(), root)
			return
		}
		printCommandHelp(c.OutOrStdout(), c)
	})
	return root
}

func runStatus(cmd *cobra.Command, _ []string) error {
	a, err := loadApp(cmd, true)
	if err != nil {
		return err
	}
	if len(a.plants.Items) == 0 {
		a.out("No plants yet. Add one with 'plant add <name>'.\n")
		return nil
	}
	if err := a.loadWeather(); err != nil {
		return err
	}

	type row struct {
		id   int
		name string
		p    model.Prediction
	}
	rows := make([]row, 0, len(a.plants.Items))
	for _, p := range a.plants.Items {
		rows = append(rows, row{p.ID, p.Name, a.predict(p)})
	}
	// Most urgent first: fewest days left, then driest soil, then ID.
	sort.SliceStable(rows, func(i, j int) bool {
		ri, rj := rows[i], rows[j]
		if ri.p.DaysLeft != rj.p.DaysLeft {
			return ri.p.DaysLeft < rj.p.DaysLeft
		}
		if ri.p.Deficit != rj.p.Deficit {
			return ri.p.Deficit > rj.p.Deficit
		}
		return ri.id < rj.id
	})

	idW, nameW, nextW := len("#"), len("Plant"), 0
	for _, r := range rows {
		idW = max(idW, len(fmt.Sprint(r.id)))
		nameW = max(nameW, len([]rune(r.name)))
		nextW = max(nextW, len(nextText(r.p)))
	}

	a.out("%s\n\n", ui.Bold.Render("🌱 Plant Watering Status — "+a.today.Format("Jan 2, 2006")))
	a.out("  %s  %s  %s  %s  %s\n",
		ui.Dim.Render(ui.Pad("#", idW)),
		ui.Dim.Render(ui.Pad("Plant", nameW)),
		ui.Dim.Render(ui.Pad("Status", 6)),
		ui.Dim.Render(ui.Pad("", nextW)),
		ui.Dim.Render("Moisture"))
	for _, r := range rows {
		a.out("  %s  %s  %s  %s  %s %3.0f%%\n",
			ui.Dim.Render(ui.Pad(fmt.Sprint(r.id), idW)),
			ui.Pad(r.name, nameW),
			ui.Paint(r.p, ui.Pad(ui.DDay(r.p), 6)),
			ui.Pad(nextText(r.p), nextW),
			ui.Paint(r.p, ui.Bar(r.p.Moisture())),
			r.p.Moisture()*100)
	}
	if len(a.warnings) > 0 {
		a.out("\n")
	}
	a.flushWarnings()
	return nil
}

// ---------- help ----------

// printTree prints the compact command tree for 'plant --help'.
func printTree(w io.Writer, root *cobra.Command) {
	type line struct{ prefix, name, desc string }
	var lines []line

	var cmds []*cobra.Command
	for _, c := range root.Commands() {
		if c.IsAvailableCommand() && c.Name() != "help" {
			cmds = append(cmds, c)
		}
	}
	// 'help' is always printed last, so every command uses a middle branch.
	for _, c := range cmds {
		const cont = "│   "
		lines = append(lines, line{"├── ", c.Use, c.Short})
		var flags []*pflag.Flag
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Name != "help" && !f.Hidden {
				flags = append(flags, f)
			}
		})
		for j, f := range flags {
			leaf := "├── "
			if j == len(flags)-1 {
				leaf = "└── "
			}
			name := "--" + f.Name
			if f.Shorthand != "" {
				name = "-" + f.Shorthand + ", " + name
			}
			_, usage := pflag.UnquoteUsage(f)
			lines = append(lines, line{cont + leaf, name, strings.SplitN(usage, "\n", 2)[0]})
		}
	}
	lines = append(lines, line{"└── ", "help [command]", "Show help for a command"})

	width := len(root.Use)
	for _, l := range lines {
		width = max(width, len([]rune(l.prefix+l.name)))
	}
	width += 3

	fmt.Fprintf(w, "%s\n\nUsage: plant [command] [flags]\n\n", root.Long)
	fmt.Fprintf(w, "%s%s\n", ui.Pad(root.Use, width), root.Short)
	for _, l := range lines {
		fmt.Fprintf(w, "%s%s\n", ui.Pad(l.prefix+l.name, width), l.desc)
	}
	fmt.Fprint(w, "\nRun 'plant <command> --help' for details, 'plant --version' for the version.\n")
}

// printCommandHelp prints description, arguments, flags and examples.
func printCommandHelp(w io.Writer, c *cobra.Command) {
	fmt.Fprintf(w, "%s\n\nUsage:\n  %s\n", strings.TrimSpace(c.Long), c.UseLine())
	if args := c.Annotations["args"]; args != "" {
		fmt.Fprintf(w, "\nArguments:\n%s\n", strings.TrimRight(args, "\n"))
	}
	fmt.Fprintf(w, "\nFlags:\n%s", c.LocalFlags().FlagUsagesWrapped(0))
	if c.Example != "" {
		fmt.Fprintf(w, "\nExamples:\n%s\n", strings.TrimRight(c.Example, "\n"))
	}
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	root := NewRoot()
	if err := root.Execute(); err != nil {
		fmt.Fprintf(root.ErrOrStderr(), "error: %v\n", err)
		return 1
	}
	return 0
}
