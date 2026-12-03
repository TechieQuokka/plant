// Package ui renders watering status: D-day text, moisture bars and the
// green → pale green → red color gradient.
package ui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/TechieQuokka/plant/internal/model"
)

var (
	vivid = mustHex("#00C853") // just watered
	pale  = mustHex("#B9F6CA") // due today

	// Overdue gradient: pale green → amber → orange → red (at wilting point).
	overdueStops = []stop{
		{0, pale},
		{0.4, mustHex("#FFD740")},
		{0.7, mustHex("#FF6D00")},
		{1, mustHex("#D50000")},
	}

	// Dim is used for secondary text.
	Dim  = lipgloss.NewStyle().Faint(true)
	Bold = lipgloss.NewStyle().Bold(true)
	Warn = lipgloss.NewStyle().Foreground(mustHex("#FFB300"))
)

type stop struct {
	at float64
	c  colorful.Color
}

func mustHex(s string) colorful.Color {
	c, err := colorful.Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// StatusColor maps a prediction to its color. Before the due day the color
// fades from vivid to pale green with an ease-in curve (c = r²), so it stays
// green for most of the cycle. Once overdue it moves toward red with an
// ease-out curve (c = √s), so even one missed day is clearly visible.
// Colors are blended in OKLCH to avoid muddy RGB midpoints.
func StatusColor(p model.Prediction) colorful.Color {
	if p.DaysLeft >= 0 {
		r := p.DueRatio()
		return vivid.BlendOkLch(pale, r*r).Clamped()
	}
	// Overdue: at least a visible step past pale even if the deficit model
	// says the soil is barely beyond the threshold.
	s := math.Max(p.OverdueRatio(), 0.05)
	return gradient(overdueStops, math.Sqrt(s))
}

func gradient(stops []stop, t float64) colorful.Color {
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].at {
			a, b := stops[i-1], stops[i]
			return a.c.BlendOkLch(b.c, (t-a.at)/(b.at-a.at)).Clamped()
		}
	}
	return stops[len(stops)-1].c
}

// DDay formats days left as "D-5", "D-Day" or "D+2".
func DDay(p model.Prediction) string {
	switch {
	case p.Capped:
		return fmt.Sprintf("D-%d+", p.DaysLeft)
	case p.DaysLeft > 0:
		return fmt.Sprintf("D-%d", p.DaysLeft)
	case p.DaysLeft == 0:
		return "D-Day"
	}
	return fmt.Sprintf("D+%d", -p.DaysLeft)
}

// Bar renders remaining moisture as a 10-cell bar.
func Bar(moisture float64) string {
	const cells = 10
	n := int(math.Round(moisture * cells))
	return strings.Repeat("█", n) + strings.Repeat("░", cells-n)
}

// Pad right-pads s to width w using display width.
func Pad(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// Paint renders s in the status color of p.
func Paint(p model.Prediction, s string) string {
	return lipgloss.NewStyle().Foreground(StatusColor(p)).Render(s)
}
