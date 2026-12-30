package trade_test

import (
	"strings"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/trade"
	"github.com/timfallmk/versebridge/internal/trade/tradetest"
)

func TestCachesAndFallsBack(t *testing.T) {
	src, dir := tradetest.New(t), t.TempDir()
	now := tradetest.Now
	open := func() *trade.Store {
		st := src.Store(dir)
		st.Now = func() time.Time { return now }
		return st
	}
	get := func(st *trade.Store, wantWarning bool, wantRequests int32) {
		t.Helper()
		src.Requests.Store(0)
		d, warn, err := st.Get(t.Context())
		if err != nil || len(d.Prices) != 10 || len(d.Terminals) != 3 {
			t.Fatalf("%v %+v", err, d)
		}
		if (warn != "") != wantWarning || src.Requests.Load() != wantRequests {
			t.Errorf("warning %q after %d requests, want %d", warn, src.Requests.Load(), wantRequests)
		}
	}
	st := open()
	get(st, false, 5) // commodities, terminals, two systems, prices
	get(st, false, 0)
	get(open(), false, 0) // a new process uses the saved copy
	now = now.Add(31 * time.Minute)
	get(st, false, 1) // only prices
	now = now.Add(13 * time.Hour)
	src.Down.Store(true)
	get(st, true, 2) // commodities and terminals, asked for together
	get(st, true, 0) // waits before trying again
	src.Down.Store(false)
	now = now.Add(6 * time.Minute)
	get(st, false, 5)
}

func TestFirstDownloadFails(t *testing.T) {
	src := tradetest.New(t)
	src.Limited.Store(true)
	if _, _, err := src.Store(t.TempDir()).Get(t.Context()); err == nil || !strings.Contains(err.Error(), "limiting requests") {
		t.Error(err)
	}
}

func TestRoutes(t *testing.T) {
	d, _, err := tradetest.New(t).Store(t.TempDir()).Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	week := tradetest.Now.AddDate(0, 0, -7)
	for _, tc := range []struct {
		name   string
		q      trade.Query
		to     string // of the best route; "" for no routes
		load   int
		limit  string
		profit float64
	}{
		{"cargo space", trade.Query{Capacity: 96, Commodity: 1, Since: week}, "TDD - Area 18", 96, "cargo space", 4800},
		{"demand", trade.Query{Capacity: 1000, Commodity: 1, Since: week}, "TDD - Area 18", 300, "demand", 15000},
		{"stock, when demand is unknown", trade.Query{Capacity: 1000, Commodity: 1}, "Outpost", 500, "stock", 50000},
		{"full terminal", trade.Query{Capacity: 10, Commodity: 4}, "", 0, "", 0},
		{"budget", trade.Query{Capacity: 96, Budget: 1050, Commodity: 1, Since: week}, "TDD - Area 18", 10, "budget", 500},
		{"budget below one SCU", trade.Query{Capacity: 96, Budget: 50, Commodity: 1}, "", 0, "", 0},
		{"whole boxes, and a shared box size", trade.Query{Capacity: 30, Commodity: 3}, "Mine", 24, "cargo space", 240},
		{"smaller than the smallest box", trade.Query{Capacity: 4, Commodity: 3}, "", 0, "", 0},
		{"illegal goods are opt-in", trade.Query{Capacity: 10, Commodity: 2}, "", 0, "", 0},
		{"illegal", trade.Query{Capacity: 10, Commodity: 2, Illegal: true}, "TDD - Area 18", 10, "cargo space", 9900},
		{"spacing in names", trade.Query{Capacity: 10, From: "aberdeen", To: "area18"}, "TDD - Area 18", 10, "cargo space", 500},
		{"within", trade.Query{Capacity: 10, Commodity: 1, Within: "Stanton"}, "TDD - Area 18", 10, "cargo space", 500},
	} {
		rs, err := d.Routes(tc.q)
		if err != nil {
			t.Fatal(err)
		}
		if tc.to == "" {
			if len(rs) > 0 {
				t.Errorf("%s: got %+v", tc.name, rs[0])
			}
			continue
		}
		if len(rs) == 0 {
			t.Errorf("%s: no routes", tc.name)
			continue
		}
		if r := rs[0]; r.To.Name != tc.to || r.Load != tc.load || r.LimitedBy != tc.limit || r.Profit != tc.profit {
			t.Errorf("%s: %s %d %s %v", tc.name, r.To.Name, r.Load, r.LimitedBy, r.Profit)
		}
	}
}

func TestUnbackedMargins(t *testing.T) {
	d := &trade.Data{Commodities: []trade.Commodity{{ID: 1, Name: "Testium"}}, Terminals: []trade.Terminal{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}}
	buy := func(at int, v float64) trade.Price { return trade.Price{Commodity: 1, Terminal: at, Buy: v, Stock: 9} }
	sell := func(at int, v float64) trade.Price { return trade.Price{Commodity: 1, Terminal: at, Sell: v} }
	for _, tc := range []struct {
		name   string
		prices []trade.Price
		want   bool
	}{
		{"one buyer and one seller", []trade.Price{buy(1, 100), sell(2, 300)}, true},
		{"ordinary margin", []trade.Price{buy(1, 100), sell(2, 150)}, false},
		{"similar prices elsewhere", []trade.Price{buy(1, 100), buy(3, 110), sell(2, 300), sell(4, 280)}, false},
		{"far above every other buyer", []trade.Price{buy(1, 100), buy(3, 110), sell(2, 900), sell(4, 280)}, true},
		{"far below every other seller", []trade.Price{buy(1, 10), buy(3, 110), sell(2, 300), sell(4, 280)}, true},
	} {
		d.Prices = tc.prices
		rs, err := d.Routes(trade.Query{Capacity: 1})
		if err != nil || len(rs) == 0 || rs[0].Unbacked != tc.want {
			t.Errorf("%s: %+v %v", tc.name, rs, err)
		}
	}
}

func TestDistance(t *testing.T) {
	d, _, err := tradetest.New(t).Store(t.TempDir()).Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	area18, mine, outpost := d.Terminals[0], d.Terminals[1], d.Terminals[2]
	if v, ok := d.Distance(mine, area18); !ok || v != 25 {
		t.Error("the reverse direction should be used", v, ok)
	}
	if v, ok := d.Distance(mine, mine); !ok || v != 0 {
		t.Error(v, ok)
	}
	if _, ok := d.Distance(mine, outpost); ok {
		t.Error("an unlisted distance is unknown, not zero")
	}
}

func TestRefining(t *testing.T) {
	src := tradetest.New(t)
	dir := t.TempDir()
	d, warning, err := src.Store(dir).Refining(t.Context())
	if err != nil || warning != "" || len(d.Refineries) != 2 || len(d.Refineries[0].Bonuses) != 2 || d.Methods[0].Name != "Careful" {
		t.Fatalf("%v %s %+v", err, warning, d)
	}
	if !d.In(d.Refineries[0], "stanton") || d.In(d.Refineries[1], "stanton") || !d.In(d.Refineries[1], "stanton gateway") {
		t.Error("Stanton Gateway in Pyro is not in Stanton")
	}
	src.Down.Store(true)
	st := src.Store(dir)
	st.Now = func() time.Time { return tradetest.Now.AddDate(0, 0, 2) }
	if _, warning, err := st.Refining(t.Context()); err != nil || warning == "" {
		t.Error("an outage should fall back to the saved copy and say so", err)
	}
}
