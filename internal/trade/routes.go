package trade

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

var levels = []string{"", "empty", "very low", "low", "medium", "high", "very high", "full"}

// Level names an inventory level.
func Level(n int) string {
	if n < 0 || n >= len(levels) {
		return ""
	}
	return levels[n]
}

func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// In reports whether a terminal is in or at the place a player named. The game
// files write "Area18" where UEX writes "Area 18", so spacing is ignored. A
// system's name means that system, not a gateway elsewhere that leads to it.
func (d *Data) In(t Terminal, place string) bool {
	if slices.ContainsFunc(d.Terminals, func(o Terminal) bool { return squash(o.System) == squash(place) }) {
		return squash(t.System) == squash(place)
	}
	text := []string{t.Name, t.Short, t.Place, t.Moon, t.Planet, t.Near, t.System}
	return gamedata.Match(place, text...) || slices.ContainsFunc(text, func(s string) bool { return strings.Contains(squash(s), squash(place)) })
}

// Commodity finds one commodity by name or code.
func (d *Data) Commodity(q string) (Commodity, error) {
	return gamedata.Find("commodity", q, d.Commodities, func(c Commodity) string { return c.Code }, func(c Commodity) string { return c.Name })
}

// Terminal finds one terminal by code, name or the place it is in.
func (d *Data) Terminal(q string) (Terminal, error) {
	if squash(q) == "" {
		return Terminal{}, errors.New("give a terminal name")
	}
	var exact, hits []Terminal
	for _, t := range d.Terminals {
		if strings.EqualFold(t.Code, q) || strings.EqualFold(t.Name, q) {
			return t, nil
		}
		if squash(t.Short) == squash(q) || squash(t.Place) == squash(q) {
			exact = append(exact, t)
		}
		if d.In(t, q) {
			hits = append(hits, t)
		}
	}
	if len(exact) > 0 {
		hits = exact
	}
	switch len(hits) {
	case 0:
		return Terminal{}, fmt.Errorf("no commodity terminal matches %q", q)
	case 1:
		return hits[0], nil
	}
	var names []string
	for _, t := range hits[:min(len(hits), 12)] {
		names = append(names, t.Name)
	}
	return Terminal{}, fmt.Errorf("%q matches %d terminals, so be more specific: %s", q, len(hits), strings.Join(names, "; "))
}

// Distance is the quantum distance in gigametres, or false when unknown. Two
// terminals around the same planet or station are 0 apart.
func (d *Data) Distance(a, b Terminal) (float64, bool) {
	if a.Orbit == b.Orbit {
		return 0, true
	}
	if v, ok := d.Distances[pair(a.Orbit, b.Orbit)]; ok {
		return v, true
	}
	v, ok := d.Distances[pair(b.Orbit, a.Orbit)]
	return v, ok
}

// unbacked reports whether a run at least doubles the money on a price that no
// other terminal comes close to. One wrong report is enough to invent such a run.
func (d *Data) unbacked(r Route, since time.Time) bool {
	if r.ROI() < 100 {
		return false
	}
	const close = 0.75
	var buy, sell bool
	for _, p := range d.Prices {
		if p.Commodity != r.Commodity.ID || p.At.Before(since) {
			continue
		}
		buy = buy || p.Terminal != r.Buy.Terminal && p.Buy > 0 && p.Buy*close <= r.Buy.Buy
		sell = sell || p.Terminal != r.Sell.Terminal && p.Sell >= r.Sell.Sell*close
	}
	return !buy || !sell
}

// Query says which runs to look for.
type Query struct {
	Capacity  int     // SCU
	Budget    float64 // aUEC, 0 for no limit
	From, To  string
	Within    string
	Commodity int // 0 for any
	Illegal   bool
	Since     time.Time // ignore older reports
	SortBy    string
}

// Route is one buy-and-sell run.
type Route struct {
	Commodity Commodity
	From, To  Terminal
	Buy, Sell Price
	Load      int
	LimitedBy string
	Cost      float64
	Profit    float64
	Distance  float64
	Known     bool // whether Distance is known
	Others    int  // other profitable places to sell the same load
	Unbacked  bool // the profit is unusually high and no other terminal reports a similar price
}

// ROI is the profit as a percentage of the cost.
func (r Route) ROI() float64 { return 100 * r.Profit / r.Cost }

// PerGm is the profit for each gigametre flown, counting hops around one
// planet as 1. It is 0 when the distance is unknown.
func (r Route) PerGm() float64 {
	if !r.Known {
		return 0
	}
	return r.Profit / max(r.Distance, 1)
}

var routeSort = map[string]func(Route) float64{
	"profit": func(r Route) float64 { return r.Profit }, "profit_per_gm": Route.PerGm, "roi": Route.ROI,
}

// load works out how much can be bought here, carried and sold there.
func (q Query) load(buy, sell Price) (int, string) {
	// Boxes are never split, so both ends must handle the same size.
	step := 1
	if len(buy.Boxes) > 0 && len(sell.Boxes) > 0 {
		i := slices.IndexFunc(buy.Boxes, func(b int) bool { return slices.Contains(sell.Boxes, b) })
		if i < 0 {
			return 0, ""
		}
		step = buy.Boxes[i]
	} else if b := append(slices.Clone(buy.Boxes), sell.Boxes...); len(b) > 0 {
		step = b[0]
	}
	n, why := q.Capacity, "cargo space"
	if buy.Stock < n {
		n, why = buy.Stock, "stock"
	}
	if sell.Room != nil && *sell.Room < n {
		n, why = *sell.Room, "demand"
	}
	if q.Budget > 0 && q.Budget/buy.Buy < float64(n) {
		n, why = int(math.Floor(q.Budget/buy.Buy)), "budget"
	}
	return n / step * step, why
}

// Routes lists profitable runs, best first, with the best destination for each
// commodity and starting terminal.
func (d *Data) Routes(q Query) ([]Route, error) {
	if q.SortBy == "" {
		q.SortBy = "profit"
	}
	key := routeSort[q.SortBy]
	if key == nil {
		return nil, errors.New("sort_by must be one of: profit, profit_per_gm, roi")
	}
	better := func(a, b Route) int {
		return cmp.Or(cmp.Compare(key(b), key(a)), cmp.Compare(b.PerGm(), a.PerGm()), cmp.Compare(a.From.Name, b.From.Name), cmp.Compare(a.To.Name, b.To.Name))
	}
	terminals := map[int]Terminal{}
	for _, t := range d.Terminals {
		terminals[t.ID] = t
	}
	sells := map[int][]Price{}
	for _, p := range d.Prices {
		if p.Sell > 0 && !p.At.Before(q.Since) {
			sells[p.Commodity] = append(sells[p.Commodity], p)
		}
	}
	commodities := map[int]Commodity{}
	for _, c := range d.Commodities {
		if (q.Commodity == 0 || q.Commodity == c.ID) && (q.Illegal || !c.Illegal) {
			commodities[c.ID] = c
		}
	}
	at := func(t Terminal, place string) bool { return place == "" || d.In(t, place) }
	var out []Route
	for _, buy := range d.Prices {
		c, ok := commodities[buy.Commodity]
		from := terminals[buy.Terminal]
		if !ok || buy.Buy <= 0 || buy.Stock <= 0 || buy.At.Before(q.Since) || !at(from, q.From) || !at(from, q.Within) {
			continue
		}
		var best Route
		n := 0
		for _, sell := range sells[c.ID] {
			to := terminals[sell.Terminal]
			if sell.Sell <= buy.Buy || to.ID == from.ID || !at(to, q.To) || !at(to, q.Within) {
				continue
			}
			load, why := q.load(buy, sell)
			if load <= 0 {
				continue
			}
			r := Route{Commodity: c, From: from, To: to, Buy: buy, Sell: sell, Load: load, LimitedBy: why,
				Cost: float64(load) * buy.Buy, Profit: float64(load) * (sell.Sell - buy.Buy)}
			r.Distance, r.Known = d.Distance(from, to)
			if n++; n == 1 || better(r, best) < 0 {
				best = r
			}
		}
		if n > 0 {
			best.Others = n - 1
			best.Unbacked = d.unbacked(best, q.Since)
			out = append(out, best)
		}
	}
	slices.SortFunc(out, better)
	return out, nil
}
