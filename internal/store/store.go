// Package store persists settings, plants and weather records as JSON files.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TechieQuokka/plant/internal/day"
)

// Settings is the shared environment written by 'plant init'.
type Settings struct {
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	NX             int     `json:"nx"`
	NY             int     `json:"ny"`
	IndoorTemp     float64 `json:"indoor_temp"`
	Light          string  `json:"light"`
	HumidityOffset int     `json:"humidity_offset"`
}

// Plant is one registered plant. Waterings holds YYYY-MM-DD dates in
// ascending order; the last one is the most recent watering.
type Plant struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type,omitempty"`
	Kc        float64  `json:"kc"`
	Pot       string   `json:"pot"`
	Soil      string   `json:"soil"`
	Threshold float64  `json:"threshold"`
	Waterings []string `json:"waterings"`
}

// LastWatered returns the most recent watering date.
func (p *Plant) LastWatered() time.Time {
	t, _ := day.Parse(p.Waterings[len(p.Waterings)-1])
	return t
}

// AddWatering records a watering date. It returns false if that date is
// already recorded.
func (p *Plant) AddWatering(d time.Time) bool {
	s := day.Format(d)
	for _, w := range p.Waterings {
		if w == s {
			return false
		}
	}
	p.Waterings = append(p.Waterings, s)
	sort.Strings(p.Waterings)
	return true
}

// Plants is the plant registry.
type Plants struct {
	NextID int      `json:"next_id"`
	Items  []*Plant `json:"plants"`
}

var numeric = regexp.MustCompile(`^[0-9]+$`)

// ValidateName checks that a plant name is usable and unique.
// self is the plant being renamed (nil when adding).
func (ps *Plants) ValidateName(name string, self *Plant) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("plant name must not be empty")
	case strings.ContainsAny(name, " \t\n"):
		return fmt.Errorf("plant name %q must not contain spaces (use '-' instead)", name)
	case numeric.MatchString(name):
		return fmt.Errorf("plant name %q must not be purely numeric (numbers are IDs)", name)
	}
	for _, p := range ps.Items {
		if p != self && strings.EqualFold(p.Name, name) {
			return fmt.Errorf("a plant named %q already exists (#%d)", p.Name, p.ID)
		}
	}
	return nil
}

// Add registers a plant and assigns it a new, never reused ID.
func (ps *Plants) Add(p *Plant) {
	if ps.NextID < 1 {
		ps.NextID = 1
	}
	p.ID = ps.NextID
	ps.NextID++
	ps.Items = append(ps.Items, p)
}

// Find resolves a plant by ID number or (case-insensitive) name.
func (ps *Plants) Find(ref string) (*Plant, error) {
	if numeric.MatchString(ref) {
		id, _ := strconv.Atoi(ref)
		for _, p := range ps.Items {
			if p.ID == id {
				return p, nil
			}
		}
		return nil, fmt.Errorf("no plant with ID #%d (run 'plant' to see IDs)", id)
	}
	for _, p := range ps.Items {
		if strings.EqualFold(p.Name, ref) {
			return p, nil
		}
	}
	return nil, fmt.Errorf("no plant named %q (run 'plant' to see your plants)", ref)
}

// FindAll resolves several references, rejecting duplicates.
func (ps *Plants) FindAll(refs []string) ([]*Plant, error) {
	seen := map[int]bool{}
	var out []*Plant
	for _, r := range refs {
		p, err := ps.Find(r)
		if err != nil {
			return nil, err
		}
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	return out, nil
}

// Remove deletes the plant with the given ID.
func (ps *Plants) Remove(id int) {
	out := ps.Items[:0]
	for _, p := range ps.Items {
		if p.ID != id {
			out = append(out, p)
		}
	}
	ps.Items = out
}

// DayWeather is the aggregated weather of one day.
type DayWeather struct {
	Temp      float64 `json:"temp"`
	RH        float64 `json:"rh"`
	SkyFactor float64 `json:"sky_factor"`
	// FetchedAt is when the forecast for this day was fetched; a newer
	// forecast overwrites an older one.
	FetchedAt time.Time `json:"fetched_at"`
}

// Weather holds per-day weather records keyed by YYYY-MM-DD.
type Weather struct {
	FetchedAt time.Time             `json:"fetched_at"`
	Days      map[string]DayWeather `json:"days"`
}

// Prune drops records older than the given date.
func (w *Weather) Prune(before time.Time) {
	cut := day.Format(before)
	for k := range w.Days {
		if k < cut {
			delete(w.Days, k)
		}
	}
}

// ErrNotInitialized means 'plant init' has not been run.
var ErrNotInitialized = errors.New("not initialized: run 'plant init --lat <lat> --lon <lon>' first")

// LoadSettings reads settings, returning ErrNotInitialized if absent.
func LoadSettings(path string) (*Settings, error) {
	var s Settings
	ok, err := load(path, &s)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotInitialized
	}
	return &s, nil
}

// LoadPlants reads the plant registry (empty if absent).
func LoadPlants(path string) (*Plants, error) {
	ps := &Plants{NextID: 1}
	if _, err := load(path, ps); err != nil {
		return nil, err
	}
	return ps, nil
}

// LoadWeather reads weather records (empty if absent).
func LoadWeather(path string) (*Weather, error) {
	w := &Weather{}
	if _, err := load(path, w); err != nil {
		return nil, err
	}
	if w.Days == nil {
		w.Days = map[string]DayWeather{}
	}
	return w, nil
}

func load(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	return true, nil
}

// Save writes v as indented JSON atomically (temp file + rename) with
// owner-only permissions.
func Save(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
