package gamedata_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/timfallmk/versebridge/internal/gamedata"
	"github.com/timfallmk/versebridge/internal/gamedata/gamedatatest"
)

func load(t *testing.T) *gamedata.Data {
	t.Helper()
	d, warn, err := gamedatatest.New(t).Store(t.TempDir()).Get(t.Context())
	if err != nil || warn != "" {
		t.Fatal(warn, err)
	}
	return d
}

func TestParsing(t *testing.T) {
	d := load(t)
	if d.Version != "5.0.0-LIVE.123" {
		t.Error("version", d.Version)
	}
	if len(d.Ships) != 3 || len(d.Components) != 5 || len(d.Blueprints) != 1 || len(d.Locations) != 3 {
		t.Fatalf("counts %d %d %d %d: placeholders, AI and test entries must be skipped", len(d.Ships), len(d.Components), len(d.Blueprints), len(d.Locations))
	}
	s, err := d.Ship("hauler")
	if err != nil {
		t.Fatal(err)
	}
	if s.QuantumRange != 422 || s.QuantumSpeed != 238.3 || s.PilotDPS != 1201 || s.Hull != 1000 {
		t.Errorf("stats %+v", s)
	}
	if len(s.Slots) != 4 || s.Slots[0].Count != 2 || s.Slots[1].Location != "crew turret" {
		t.Errorf("slots %+v", s.Slots)
	}
	if c, _ := d.Component("alpha cannon"); c.Stats["dps"] != 450 || c.Stats["alpha_damage"] != 15 {
		t.Errorf("the strongest fire mode should be used: %+v", c.Stats)
	}
	if b := d.Blueprints[0]; len(b.Ingredients) != 2 || b.Ingredients[0].Part != "Frame" || b.Ingredients[1].Quantity != 7 {
		t.Errorf("blueprint %+v", b)
	}
	for _, l := range d.Locations {
		if l.Name == "Area18" && strings.Join(l.Path, "/") != "Stanton/ArcCorp" {
			t.Errorf("path %v", l.Path)
		}
	}
}

func TestNames(t *testing.T) {
	d := load(t)
	for q, want := range map[string]string{"Testworks Hauler": "TEST_Hauler", "HAULER": "TEST_Hauler", "special edition": "TEST_Hauler_Special", "test_rover": "TEST_Rover"} {
		if s, err := d.Ship(q); err != nil || s.Class != want {
			t.Errorf("%q = %q, %v", q, s.Class, err)
		}
	}
	if _, err := d.Ship("testworks"); err == nil || !strings.Contains(err.Error(), "Rover") {
		t.Errorf("an ambiguous name should list candidates: %v", err)
	}
	for _, q := range []string{"enterprise", "", "  "} {
		if _, err := d.Ship(q); err == nil {
			t.Errorf("%q should not match", q)
		}
	}
}

func TestFits(t *testing.T) {
	d := load(t)
	s, _ := d.Ship("hauler")
	fits := func(name string) (n int) {
		c, err := d.Component(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, sl := range s.Slots {
			if sl.Fits(c) {
				n++
			}
		}
		return n
	}
	for name, want := range map[string]int{"beta cannon": 2, "big cannon": 0, "hauler cannon": 1, "wall": 1} {
		if got := fits(name); got != want {
			t.Errorf("%s fits %d slot groups, want %d", name, got, want)
		}
	}
}

func TestCanCarry(t *testing.T) {
	d := load(t)
	s, _ := d.Ship("hauler")
	if c := d.CanCarry(s); len(c) != 1 || c[0].Class != "TEST_Rover" || c[0].Spare != 0.3 {
		t.Errorf("%+v", c)
	}
}

func TestStoreCachesAndSurvivesOutages(t *testing.T) {
	src, dir := gamedatatest.New(t), t.TempDir()
	get := func() (string, error) { _, warn, err := src.Store(dir).Get(t.Context()); return warn, err }
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	if _, err := get(); err != nil || src.Downloads.Load() != 4 {
		t.Errorf("an unchanged source was downloaded again (%d files): %v", src.Downloads.Load(), err)
	}
	src.SHA.Store("bbb")
	if _, err := get(); err != nil || src.Downloads.Load() != 8 {
		t.Errorf("a new revision was not downloaded (%d files): %v", src.Downloads.Load(), err)
	}
	src.Down.Store(true)
	if warn, err := get(); err != nil || warn == "" {
		t.Errorf("an outage should serve the saved copy with a warning: %q %v", warn, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gamedata.json"), []byte(`{"format":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := get(); err == nil {
		t.Error("a damaged cache with no network should be an error")
	}
	src.Down.Store(false)
	if _, err := get(); err != nil {
		t.Errorf("a damaged cache should be rebuilt: %v", err)
	}
}

func TestFirstRunWithoutARevision(t *testing.T) {
	src, dir := gamedatatest.New(t), t.TempDir()
	src.Limited.Store(true)
	d, warn, err := src.Store(dir).Get(t.Context())
	if err != nil || len(d.Ships) == 0 || d.Version != "unknown" || warn == "" {
		t.Fatalf("a first run should still work, with a warning: %q %v", warn, err)
	}
	src.Limited.Store(false)
	if d, warn, err = src.Store(dir).Get(t.Context()); err != nil || d.Version == "unknown" || warn != "" {
		t.Errorf("the version should be found later: %q %v", warn, err)
	}
}
