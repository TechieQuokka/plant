package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPlantsIDsNeverReused(t *testing.T) {
	ps := &Plants{}
	a, b := &Plant{Name: "a"}, &Plant{Name: "b"}
	ps.Add(a)
	ps.Add(b)
	ps.Remove(b.ID)
	c := &Plant{Name: "c"}
	ps.Add(c)
	if a.ID != 1 || b.ID != 2 || c.ID != 3 {
		t.Fatalf("IDs = %d,%d,%d; want 1,2,3", a.ID, b.ID, c.ID)
	}
}

func TestValidateName(t *testing.T) {
	ps := &Plants{}
	basil := &Plant{Name: "Basil"}
	ps.Add(basil)
	for _, bad := range []string{"", "12", "two words", "basil"} {
		if err := ps.ValidateName(bad, nil); err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", bad)
		}
	}
	if err := ps.ValidateName("basil", basil); err != nil {
		t.Errorf("renaming to own name: %v", err)
	}
	if err := ps.ValidateName("mint-2", nil); err != nil {
		t.Errorf("ValidateName(mint-2): %v", err)
	}
}

func TestFindByIDAndName(t *testing.T) {
	ps := &Plants{}
	ps.Add(&Plant{Name: "basil"})
	ps.Add(&Plant{Name: "Mint"})
	if p, err := ps.Find("2"); err != nil || p.Name != "Mint" {
		t.Errorf("Find(2) = %v, %v", p, err)
	}
	if p, err := ps.Find("mint"); err != nil || p.ID != 2 {
		t.Errorf("Find(mint) = %v, %v", p, err)
	}
	if _, err := ps.Find("9"); err == nil {
		t.Error("Find(9) should fail")
	}
	got, err := ps.FindAll([]string{"1", "basil", "2"})
	if err != nil || len(got) != 2 {
		t.Errorf("FindAll dedupe = %d plants, %v", len(got), err)
	}
}

func TestAddWateringSortedAndUnique(t *testing.T) {
	p := &Plant{Waterings: []string{"2026-12-01"}}
	d := func(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }
	if !p.AddWatering(d("2026-11-25")) {
		t.Fatal("AddWatering returned false")
	}
	if p.AddWatering(d("2026-12-01")) {
		t.Error("duplicate date accepted")
	}
	if got := p.LastWatered(); !got.Equal(d("2026-12-01")) {
		t.Errorf("LastWatered = %v", got)
	}
}

func TestSaveLoadRoundTripAndPerms(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "plants.json")
	ps := &Plants{}
	ps.Add(&Plant{Name: "basil", Waterings: []string{"2026-12-01"}})
	if err := Save(path, ps); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v, want 0600", fi.Mode().Perm())
	}
	got, err := LoadPlants(path)
	if err != nil || len(got.Items) != 1 || got.NextID != 2 {
		t.Fatalf("LoadPlants = %+v, %v", got, err)
	}
	if _, err := LoadSettings(filepath.Join(dir, "missing.json")); err != ErrNotInitialized {
		t.Errorf("LoadSettings missing = %v, want ErrNotInitialized", err)
	}
}

func TestWeatherPrune(t *testing.T) {
	w := &Weather{Days: map[string]DayWeather{
		"2026-11-20": {}, "2026-11-30": {}, "2026-12-02": {},
	}}
	w.Prune(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	if len(w.Days) != 2 {
		t.Errorf("after prune: %v", w.Days)
	}
}
