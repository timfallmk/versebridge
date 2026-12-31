package mining

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

// Base strips the words that the Wiki and UEX put around an ore's name
// differently, such as "Raw Ice" and "Ice (Raw)".
func Base(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, s := range []string{" (ore)", " (raw)", " (r)"} {
		n = strings.TrimSuffix(n, s)
	}
	return strings.TrimPrefix(n, "raw ")
}

// Ore finds one ore by its raw or refined name.
func (d *Data) Ore(q string) (Ore, error) {
	// The game has spelled this one both ways, and players mostly use the first.
	q = strings.ReplaceAll(strings.ToLower(q), "quantanium", "quantainium")
	for _, o := range d.Ores {
		if b := Base(q); b != "" && Base(o.Name) == b {
			return o, nil
		}
	}
	return gamedata.Find("ore", q, d.Ores, func(o Ore) string { return o.SoldAs }, func(o Ore) string { return o.Name })
}

// Expected is the average percent of a deposit's rock that is this ore, taking
// the middle of each rock's range.
func (d Deposit) Expected(ore string) float64 {
	var sum float64
	for _, r := range d.Rocks {
		for _, c := range r.Ores {
			if c.Ore == ore {
				sum += r.Share / 100 * (c.Min + c.Max) / 2
			}
		}
	}
	return sum
}

// Value is a deposit's average worth for each unit of rock, given what each ore
// sells for. It is only good for comparing deposits.
func (d Deposit) Value(price func(ore string) float64) float64 {
	var sum float64
	for _, r := range d.Rocks {
		for _, c := range r.Ores {
			sum += r.Share / 100 * (c.Min + c.Max) / 200 * price(c.Ore)
		}
	}
	return sum
}

// Query narrows a search. Empty fields don't filter.
type Query struct {
	Method string // ship when empty
	Ore    string // exact name from Ore
	Within string // words from the place, planet or system
	Avoid  []string
	Price  func(ore string) float64
}

// Spot is a deposit with its score: the ore's average content when one was
// asked for, otherwise the value.
type Spot struct {
	Deposit
	Score float64
}

// System resolves a star system's name.
func (d *Data) System(name string) (string, error) {
	var all []string
	for _, x := range d.Deposits {
		if strings.EqualFold(x.System, strings.TrimSpace(name)) {
			return x.System, nil
		}
		if !slices.Contains(all, x.System) {
			all = append(all, x.System)
		}
	}
	slices.Sort(all)
	return "", fmt.Errorf("system must be one of: %s", strings.Join(all, ", "))
}

// Spots lists matching deposits, best first. Places that don't match Within are dropped.
func (d *Data) Spots(q Query) ([]Spot, error) {
	method := strings.ToLower(cmp.Or(q.Method, Ship))
	if !slices.Contains(Methods, method) {
		return nil, fmt.Errorf("method must be one of: %s", strings.Join(Methods, ", "))
	}
	var avoid []string
	for _, a := range q.Avoid {
		s, err := d.System(a)
		if err != nil {
			return nil, err
		}
		avoid = append(avoid, s)
	}
	within, only := q.Within, ""
	if s, err := d.System(within); err == nil {
		within, only = "", s // "Nyx" means the system, not a place named after it
	}
	at := func(p Place, system string) bool { return gamedata.Match(within, p.Name, p.Near, system) }
	named := func(p Place) bool { return strings.EqualFold(p.Name, strings.TrimSpace(within)) }
	if slices.ContainsFunc(d.Deposits, func(x Deposit) bool { return slices.ContainsFunc(x.Places, named) }) {
		// "Pyro I" means that planet, not every place whose name contains those letters.
		at = func(p Place, _ string) bool { return named(p) || strings.EqualFold(p.Near, strings.TrimSpace(within)) }
	}
	var out []Spot
	for _, x := range d.Deposits {
		if x.Method != method || slices.Contains(avoid, x.System) || (only != "" && x.System != only) {
			continue
		}
		x.Places = slices.DeleteFunc(slices.Clone(x.Places), func(p Place) bool { return !at(p, x.System) })
		if len(x.Places) == 0 {
			continue
		}
		s := Spot{Deposit: x}
		if q.Ore != "" {
			if s.Score = x.Expected(q.Ore); s.Score == 0 {
				continue
			}
		} else {
			s.Score = x.Value(q.Price)
		}
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b Spot) int { return cmp.Compare(b.Score, a.Score) })
	return out, nil
}
