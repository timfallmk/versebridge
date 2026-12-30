package contracts_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/contracts"
	"github.com/timfallmk/versebridge/internal/contracts/contractstest"
)

func load(t *testing.T) *contracts.Data {
	t.Helper()
	d, warn, err := contractstest.New(t).Store(t.TempDir()).Get(t.Context())
	if err != nil || warn != "" {
		t.Fatal(err, warn)
	}
	return d
}

func TestCachesAndFallsBack(t *testing.T) {
	src, dir := contractstest.New(t), t.TempDir()
	now := contractstest.Now
	open := func() *contracts.Store {
		st := src.Store(dir)
		st.Now = func() time.Time { return now }
		return st
	}
	get := func(st *contracts.Store, wantWarning bool, wantRequests int32) {
		t.Helper()
		src.Requests.Store(0)
		d, warn, err := st.Get(t.Context())
		if err != nil || len(d.Contracts) != 7 || d.Missing != 1 || d.Version != "5.0" {
			t.Fatalf("%v %+v", err, d)
		}
		if (warn != "") != wantWarning || src.Requests.Load() != wantRequests {
			t.Errorf("warning %q after %d requests, want %d", warn, src.Requests.Load(), wantRequests)
		}
	}
	st := open()
	get(st, false, 2)
	get(st, false, 0)
	get(open(), false, 0) // a new process uses the saved copy
	now = now.Add(25 * time.Hour)
	src.Down.Store(true)
	get(st, true, 1)
	get(st, true, 0) // waits before trying again
	src.Down.Store(false)
	now = now.Add(6 * time.Minute)
	get(st, false, 2)
	now = now.Add(25 * time.Hour)
	src.Short.Store(true)
	get(st, true, 2) // a badly incomplete list never replaces a good one
}

func TestFirstDownloadFails(t *testing.T) {
	src := contractstest.New(t)
	src.Limited.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || !strings.Contains(err.Error(), "limiting requests") {
		t.Error(err)
	}
}

func TestSourceDown(t *testing.T) {
	src := contractstest.New(t)
	src.Down.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || !strings.Contains(err.Error(), "try again later") {
		t.Error(err)
	}
}

func TestReading(t *testing.T) {
	by := map[string]contracts.Contract{}
	for _, c := range load(t).Contracts {
		by[c.ID] = c
	}
	if c := by["a1"]; c.PayMin != 90000 || c.PayMax != 90000 || c.Fighting != contracts.FightingNone || c.Guessed || c.Rank != "Senior" || *c.Reputation != 500 {
		t.Errorf("%+v", c)
	}
	if c := by["a3"]; c.PayMax != 0 || c.Giver != "Testbin" || c.Rank != "" || c.Reputation == nil {
		t.Errorf("no pay figure, the faction as giver and no placeholder rank: %+v", c)
	}
	if c := by["a4"]; c.PayMin != 30000 || !c.PvP || c.Fighting != contracts.FightingLikely || !c.Guessed || !slices.Equal(c.Systems, []string{"Pyro"}) || c.Giver != "" || !strings.Contains(c.Title, "PU_PvP_Bounty_Pyro") {
		t.Errorf("%+v", c)
	}
	if c := by["a5"]; c.PayMax != 0 || c.Fighting != contracts.FightingLikely || len(c.Systems) != 0 {
		t.Errorf("%+v", c)
	}
	if by["a6"].Currency != "MER" || !by["a7"].Unreleased {
		t.Errorf("%+v %+v", by["a6"], by["a7"])
	}
}

func TestSearch(t *testing.T) {
	d := load(t)
	yes, no, zero := true, false, 0
	for _, tc := range []struct {
		name        string
		q           contracts.Query
		want        string // IDs, with versions of one contract joined by +
		pay, system int
	}{
		{"best paid first, unknown pay last, unreleased left out", contracts.Query{}, "a2+a1 a4 a6 a3 a5", 0, 0},
		{"unreleased", contracts.Query{Unreleased: true, Text: "secret"}, "a7", 0, 0},
		{"minimum pay counts what it can't judge", contracts.Query{MinPay: 50000}, "a2+a1", 2, 0},
		{"other currencies never count as aUEC", contracts.Query{MinPay: 1, Type: "other"}, "", 1, 0},
		{"system", contracts.Query{Systems: []string{"nyx"}}, "a3", 0, 1},
		{"avoiding a system drops contracts that touch it", contracts.Query{Avoid: []string{"Pyro"}}, "a1 a6 a3", 0, 1},
		{"no fighting", contracts.Query{NoFighting: true}, "a2+a1 a6 a3", 0, 0},
		{"no PvP", contracts.Query{NoPvP: true, Type: "Bounty Hunter"}, "", 0, 0},
		{"illegal", contracts.Query{Illegal: &yes}, "a5", 0, 0},
		{"legal", contracts.Query{Illegal: &no, Text: "testium"}, "a1", 0, 0},
		{"newcomer", contracts.Query{MaxReputation: &zero, Giver: "testalex"}, "a2", 0, 0},
		{"blueprints", contracts.Query{Blueprints: true, Text: "laser"}, "a3", 0, 0},
	} {
		r, err := d.Search(tc.q)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		var got []string
		for _, g := range r.Groups {
			var ids []string
			for _, c := range g {
				ids = append(ids, c.ID)
			}
			got = append(got, strings.Join(ids, "+"))
		}
		if s := strings.Join(got, " "); s != tc.want || r.UnknownPay != tc.pay || r.UnknownSystem != tc.system {
			t.Errorf("%s: %q, %d without pay, %d without a system", tc.name, s, r.UnknownPay, r.UnknownSystem)
		}
	}
}

func TestDetail(t *testing.T) {
	src := contractstest.New(t)
	st := src.Store(t.TempDir())
	v, err := st.Detail(t.Context(), "a2")
	if err != nil {
		t.Fatal(err)
	}
	if v.Description != "Hello,\n\nTake [Item] & go." || !slices.Equal(v.Places, []string{"Area18", "Stanton"}) || v.TimeLimit != 60 ||
		v.Cargo[0].MaxSCU != 96 || v.Cargo[0].What[0] != "Testium" || len(v.Gained) != 1 || !slices.Equal(v.After, []string{"Intro Haul"}) || *v.MaxCrimeStat != 2 {
		t.Errorf("%+v", v)
	}
	if _, _ = st.Detail(t.Context(), "a2"); src.Requests.Load() != 1 {
		t.Error("details should be kept")
	}
	if v, err = st.Detail(t.Context(), "a4"); err != nil || v.Enemies[0].Max != 3 || v.Enemies[0].Ships[0] != "Testworks Rover" || v.Blueprints[0].Chance != 50 || v.Items[0] != "2 x Scrip" {
		t.Errorf("%v %+v", err, v)
	}
}
