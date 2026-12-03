// Package preset holds lookup tables for pots, soils, window distances and
// plant species. Values are rough horticultural starting points, meant to be
// tuned per plant with 'plant edit'.
package preset

import (
	"fmt"
	"sort"
	"strings"
)

// Pot is a standard plastic nursery pot.
type Pot struct {
	Name  string
	Depth float64 // soil depth, m
}

// Pots lists supported plastic nursery pot sizes (diameter).
var Pots = []Pot{
	{"7.5cm", 0.065},
	{"9cm", 0.080},
	{"10.5cm", 0.090},
	{"12cm", 0.105},
}

// DefaultPot is the pot used when --pot is not given.
const DefaultPot = "9cm"

// Soil is a potting medium.
type Soil struct {
	Name string
	AW   float64 // available water fraction (θFC − θWP)
}

// Soils lists supported soil types.
var Soils = []Soil{
	{"potting", 0.20},
	{"cactus", 0.12},
	{"peat", 0.25},
}

// DefaultSoil is the soil used when --soil is not given.
const DefaultSoil = "potting"

// Light maps the distance to the window to a daylight factor.
var Light = map[string]float64{
	"near": 1.0,
	"mid":  0.5,
	"far":  0.25,
}

// LightLevels lists the light levels in display order.
var LightLevels = []string{"near", "mid", "far"}

// Species is a plant type preset.
type Species struct {
	Name      string
	Kc        float64
	Threshold float64
	Soil      string
}

// SpeciesList lists the presets for --type.
var SpeciesList = []Species{
	{"basil", 0.80, 0.40, "potting"},
	{"cactus", 0.20, 0.70, "cactus"},
	{"fern", 0.85, 0.35, "peat"},
	{"lavender", 0.40, 0.60, "potting"},
	{"lettuce", 0.80, 0.40, "potting"},
	{"mint", 0.90, 0.40, "potting"},
	{"monstera", 0.60, 0.50, "potting"},
	{"pepper", 0.70, 0.50, "potting"},
	{"pothos", 0.50, 0.55, "potting"},
	{"rosemary", 0.40, 0.65, "potting"},
	{"strawberry", 0.75, 0.45, "potting"},
	{"succulent", 0.25, 0.70, "cactus"},
	{"tomato", 0.80, 0.45, "potting"},
}

// Defaults when neither a flag nor a --type preset gives a value.
const (
	DefaultKc        = 0.7
	DefaultThreshold = 0.5
)

// FindPot returns the pot with the given name.
func FindPot(name string) (Pot, error) {
	for _, p := range Pots {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
	}
	return Pot{}, fmt.Errorf("unknown pot %q (one of: %s)", name, PotNames())
}

// FindSoil returns the soil with the given name.
func FindSoil(name string) (Soil, error) {
	for _, s := range Soils {
		if strings.EqualFold(s.Name, name) {
			return s, nil
		}
	}
	return Soil{}, fmt.Errorf("unknown soil %q (one of: %s)", name, SoilNames())
}

// FindSpecies returns the species preset with the given name.
func FindSpecies(name string) (Species, error) {
	for _, s := range SpeciesList {
		if strings.EqualFold(s.Name, name) {
			return s, nil
		}
	}
	return Species{}, fmt.Errorf("unknown type %q (one of: %s)", name, SpeciesNames())
}

// PotNames returns "7.5cm | 9cm | ...".
func PotNames() string {
	n := make([]string, len(Pots))
	for i, p := range Pots {
		n[i] = p.Name
	}
	return strings.Join(n, " | ")
}

// SoilNames returns "potting | cactus | peat".
func SoilNames() string {
	n := make([]string, len(Soils))
	for i, s := range Soils {
		n[i] = s.Name
	}
	return strings.Join(n, " | ")
}

// SpeciesNames returns the sorted species names joined by ", ".
func SpeciesNames() string {
	n := make([]string, len(SpeciesList))
	for i, s := range SpeciesList {
		n[i] = s.Name
	}
	sort.Strings(n)
	return strings.Join(n, ", ")
}
