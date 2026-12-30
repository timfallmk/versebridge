package server_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/contracts"
	"github.com/timfallmk/versebridge/internal/gamedata"
	"github.com/timfallmk/versebridge/internal/trade"
)

// TestRealData downloads from the real sources, to notice when one changes
// shape. It runs only in the "Outside checks" workflow.
func TestRealData(t *testing.T) {
	if os.Getenv("VERSEBRIDGE_REAL_DATA") == "" {
		t.Skip("set VERSEBRIDGE_REAL_DATA=1 to download real data")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	t.Run("game files", func(t *testing.T) {
		st := gamedata.NewStore(t.TempDir())
		source := watch(st.HTTP)
		d, warning, err := st.Get(ctx)
		source.check(t, err, "")
		if warning != "" {
			t.Log(warning) // shared build machines often hit GitHub's lookup limit
		}
		t.Logf("%s: %d ships, %d components, %d blueprints, %d locations", d.Version, len(d.Ships), len(d.Components), len(d.Blueprints), len(d.Locations))
		if d.Version == "" || len(d.Ships) < 100 || len(d.Components) < 100 || len(d.Blueprints) < 100 || len(d.Locations) < 100 {
			t.Error("far less data than expected")
		}
	})
	t.Run("trade", func(t *testing.T) {
		st := trade.NewStore(t.TempDir())
		source := watch(st.HTTP)
		d, warning, err := st.Get(ctx)
		source.check(t, err, warning)
		t.Logf("%d commodities, %d terminals, %d prices, %d distances", len(d.Commodities), len(d.Terminals), len(d.Prices), len(d.Distances))
		if len(d.Commodities) < 50 || len(d.Terminals) < 50 || len(d.Prices) < 200 {
			t.Error("far less data than expected")
		}
		routes, err := d.Routes(trade.Query{Capacity: 46, Budget: 200000, Since: time.Now().AddDate(0, 0, -7)})
		if err != nil || len(routes) == 0 {
			t.Fatal("no routes", err)
		}
		doubled, flagged := 0, map[string]bool{}
		for _, r := range routes {
			if r.ROI() >= 100 {
				doubled++
			}
			if r.Unbacked {
				flagged[r.Commodity.Name] = true
			}
		}
		t.Logf("%d routes, %d at least double the money, unbacked: %v", len(routes), doubled, flagged)
	})
	t.Run("contracts", func(t *testing.T) {
		st := contracts.NewStore(t.TempDir())
		source := watch(st.HTTP)
		d, warning, err := st.Get(ctx)
		source.check(t, err, warning)
		paid, placed := 0, 0
		for _, c := range d.Contracts {
			if c.PayMax > 0 {
				paid++
			}
			if len(c.Systems) > 0 {
				placed++
			}
		}
		t.Logf("%s: %d contracts (%d missing), %d with pay, %d with a system", d.Version, len(d.Contracts), d.Missing, paid, placed)
		if len(d.Contracts) < 1000 || paid < 200 || placed < 1000 {
			t.Error("far less data than expected")
		}
		r, err := d.Search(contracts.Query{Type: "Hauling", Systems: []string{"Stanton"}, MinPay: 100000, NoFighting: true})
		if err != nil || len(r.Groups) == 0 {
			t.Fatal("no well paid hauling", err)
		}
		v, err := st.Detail(ctx, r.Groups[0][0].ID)
		source.check(t, err, "")
		if v.Description == "" || len(v.Cargo) == 0 {
			t.Errorf("%+v", v)
		}
	})
}
