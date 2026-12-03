package ui

import (
	"testing"

	"github.com/TechieQuokka/plant/internal/model"
)

func pred(deficit float64, daysLeft int) model.Prediction {
	return model.Prediction{Deficit: deficit, RAW: 8, TAW: 16, DaysLeft: daysLeft}
}

func TestStatusColorEndpoints(t *testing.T) {
	if c := StatusColor(pred(0, 7)); c.Hex() != vivid.Hex() {
		t.Errorf("just watered = %s, want %s", c.Hex(), vivid.Hex())
	}
	if c := StatusColor(pred(8, 0)); c.Hex() != pale.Hex() {
		t.Errorf("due = %s, want %s", c.Hex(), pale.Hex())
	}
	if c := StatusColor(pred(16, -10)); c.Hex() != "#d50000" {
		t.Errorf("wilted = %s, want #d50000", c.Hex())
	}
}

func TestStatusColorEasing(t *testing.T) {
	// Halfway through the cycle (r=0.5 → c=0.25) the color must be much
	// closer to vivid than to pale.
	half := StatusColor(pred(4, 3))
	if half.DistanceCIEDE2000(vivid) >= half.DistanceCIEDE2000(pale) {
		t.Error("halfway color should still be closer to vivid green")
	}
	// One overdue step must already be clearly away from pale green.
	early := StatusColor(pred(8.2, -1))
	if early.DistanceCIEDE2000(pale) < 0.1 {
		t.Errorf("first overdue day too close to pale: %s", early.Hex())
	}
}

func TestDDay(t *testing.T) {
	for _, tc := range []struct {
		p    model.Prediction
		want string
	}{
		{model.Prediction{DaysLeft: 5}, "D-5"},
		{model.Prediction{DaysLeft: 0}, "D-Day"},
		{model.Prediction{DaysLeft: -2}, "D+2"},
		{model.Prediction{DaysLeft: 90, Capped: true}, "D-90+"},
	} {
		if got := DDay(tc.p); got != tc.want {
			t.Errorf("DDay(%d) = %s, want %s", tc.p.DaysLeft, got, tc.want)
		}
	}
}

func TestBar(t *testing.T) {
	if got := Bar(0.82); got != "████████░░" {
		t.Errorf("Bar(0.82) = %s", got)
	}
}
