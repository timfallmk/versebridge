package mining_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/mining"
	"github.com/timfallmk/versebridge/internal/mining/miningtest"
)

func data(t *testing.T) *mining.Data {
	t.Helper()
	d, warning, err := miningtest.New(t).Store(t.TempDir()).Get(t.Context())
	if err != nil || warning != "" {
		t.Fatal(err, warning)
	}
	return d
}

func TestDeposits(t *testing.T) {
	d := data(t)
	if len(d.Ores) != 3 || len(d.Deposits) != 4 {
		t.Fatalf("%d ores, %+v", len(d.Ores), d.Deposits)
	}
	halo := d.Deposits[slices.IndexFunc(d.Deposits, func(x mining.Deposit) bool { return x.ID == "HPP_AaronHalo" })]
	if !slices.Equal(halo.Places, []mining.Place{{Name: "Aaron Halo", Near: "Stanton"}}) || len(halo.Rocks) != 2 {
		t.Errorf("the Halo's many entries should be one place: %+v", halo)
	}
	if rich := halo.Rocks[1]; rich.Share != 40 || !slices.Equal(rich.Ores, []mining.Content{{Ore: "Testite (Ore)", Min: 25, Max: 75}, {Ore: "Raw Slush", Min: 0, Max: 10}}) {
		t.Errorf("both qualities of an ore should count: %+v", rich)
	}
	moon := d.Deposits[slices.IndexFunc(d.Deposits, func(x mining.Deposit) bool { return x.ID == "HPP_MoonA" })]
	if !slices.Equal(moon.Places, []mining.Place{{Name: "Moon A", Near: "Planet"}, {Name: "Moon A asteroid belt", Near: "Moon A"}, {Name: "Moon B", Near: "Planet"}}) {
		t.Errorf("places with the same mix should share a deposit: %+v", moon.Places)
	}
}

func TestSpots(t *testing.T) {
	d := data(t)
	price := func(ore string) float64 { return map[string]float64{"Testite (Ore)": 100, "Raw Slush": 10}[ore] }
	first := func(q mining.Query) (string, float64, int) {
		t.Helper()
		q.Price = price
		s, err := d.Spots(q)
		if err != nil || len(s) == 0 {
			t.Fatal(err, s)
		}
		return s[0].Places[0].Name, s[0].Score, len(s)
	}
	// 40% rich rocks at 50 + 0.5, and 60% icy ones at 5.
	if p, v, n := first(mining.Query{Avoid: []string{"pyro"}}); p != "Aaron Halo" || v < 23.19 || v > 23.21 || n != 2 {
		t.Error(p, v, n)
	}
	if p, v, _ := first(mining.Query{Ore: "Raw Slush", Avoid: []string{"Pyro"}}); p != "Moon A" || v < 45.49 || v > 45.51 {
		t.Error(p, v)
	}
	// A system's name doesn't match a place elsewhere that is named after it.
	if _, _, n := first(mining.Query{Within: "stanton"}); n != 2 {
		t.Error(n)
	}
	if s, _ := d.Spots(mining.Query{Within: "moon b", Price: price}); len(s) != 1 || len(s[0].Places) != 1 {
		t.Errorf("only the place asked for: %+v", s)
	}
}

func TestOreNames(t *testing.T) {
	d := &mining.Data{Ores: []mining.Ore{{Name: "Quantainium (Raw)", SoldAs: "Quantainium"}, {Name: "Raw Ice", SoldAs: "Pressurized Ice"}, {Name: "Tin (Ore)", SoldAs: "Tin"}}}
	for q, want := range map[string]string{"quantanium": "Quantainium (Raw)", "Ice (Raw)": "Raw Ice", "pressurized ice": "Raw Ice", "TIN": "Tin (Ore)"} {
		if o, err := d.Ore(q); err != nil || o.Name != want {
			t.Error(q, o.Name, err)
		}
	}
	if _, err := d.Ore(""); err == nil {
		t.Error("an empty name should be refused")
	}
}

func TestDownloadsOnlyForANewVersion(t *testing.T) {
	src, dir, now := miningtest.New(t), t.TempDir(), miningtest.Now
	get := func() (*mining.Data, string) {
		t.Helper()
		s := src.Store(dir)
		s.Now = func() time.Time { return now }
		d, warning, err := s.Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return d, warning
	}
	get()
	if n := src.Requests.Load(); n != 6 {
		t.Errorf("%d requests at first; plants and unfound ores need none", n)
	}
	get()
	now = now.Add(25 * time.Hour)
	get()
	if n := src.Requests.Load(); n != 7 {
		t.Errorf("%d requests; a day later only the version should be checked", n)
	}
	now = now.Add(25 * time.Hour)
	src.Down.Store(true)
	if d, warning := get(); warning == "" || d.Version != "5.0" {
		t.Error("an outage should fall back to the saved copy and say so")
	}
	src.Down.Store(false)
	src.Patched.Store(true)
	if d, warning := get(); warning != "" || d.Version != "5.1" {
		t.Error(d.Version, warning)
	}
}

func TestIncompleteDownloads(t *testing.T) {
	src := miningtest.New(t)
	src.NoSlush.Store(true)
	d, _, err := src.Store(t.TempDir()).Get(t.Context())
	if err != nil || !slices.Equal(d.Missing, []string{"Raw Slush"}) || len(d.Ores) != 2 {
		t.Errorf("one missing ore should be named, not fatal: %v %+v", err, d)
	}
	src.Changing.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || !strings.Contains(err.Error(), "version changed") {
		t.Error(err)
	}
	src.Down.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || !strings.Contains(err.Error(), "try again later") {
		t.Error(err)
	}
	src.Moved.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || strings.Contains(err.Error(), "try again later") {
		t.Error("a wrong address isn't an outage:", err)
	}
}
