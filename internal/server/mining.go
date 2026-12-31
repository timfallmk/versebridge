package server

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/mining"
	"github.com/timfallmk/versebridge/internal/trade"
)

const miningCaution = "Rankings are estimates from the average rock, for comparing places. They leave out rock size, travel, refining, whether your laser can crack the rock, and other players."

// AboutMining says where the rock data came from.
type AboutMining struct {
	Version string    `json:"game_version"`
	Source  string    `json:"source"`
	Checked time.Time `json:"checked_at"`
	Caution string    `json:"caution"`
	Missing []string  `json:"ores_missing_from_download,omitempty" jsonschema:"rocks that hold only these are left out"`
	Warning string    `json:"warning,omitempty"`
}

// AboutRefining says where the refinery data came from.
type AboutRefining struct {
	Source  string    `json:"source"`
	Checked time.Time `json:"downloaded_at"`
	Caution string    `json:"caution"`
	Warning string    `json:"warning,omitempty"`
}

const refiningCaution = "Players report these bonuses, and some reports are from before the current game version. Check the age. The source has no fees or refining times."

type findSpotsIn struct {
	Ore    string   `json:"ore,omitempty" jsonschema:"rank by how much of this ore the rocks hold, instead of by value"`
	Method string   `json:"method,omitempty" jsonschema:"ship (default, for the Prospector and MOLE), roc for ground vehicles, or hand for hand mining"`
	Within string   `json:"within,omitempty" jsonschema:"only this system, planet, moon, belt or Lagrange point"`
	Avoid  []string `json:"avoid_systems,omitempty" jsonschema:"leave out these star systems, such as Pyro. Their prices are left out too"`
	Limit  int      `json:"limit,omitempty" jsonschema:"1 to 50, default 8"`
}

// OreInRock is one ore in a kind of rock.
type OreInRock struct {
	Ore string  `json:"ore"`
	Min float64 `json:"min_percent_of_rock"`
	Max float64 `json:"max_percent_of_rock"`
}

// RockRow is a kind of rock in a deposit.
type RockRow struct {
	Rock  string      `json:"rock"`
	Share float64     `json:"percent_of_rocks"`
	Ores  []OreInRock `json:"ores"`
}

// SpotRow is a mix of rocks and everywhere it is found.
type SpotRow struct {
	System    string         `json:"system"`
	Places    []mining.Place `json:"places" jsonschema:"places that share this same mix of rocks"`
	More      int            `json:"more_places,omitempty"`
	Score     int            `json:"value_score,omitempty" jsonschema:"100 is the best in this answer. An estimate from ore content and prices, not earnings"`
	Content   float64        `json:"average_percent_of_ore,omitempty" jsonschema:"average share of the rock that is the ore asked for"`
	Rocks     []RockRow      `json:"rocks" jsonschema:"most common first"`
	AlsoThere int            `json:"other_mixes_at_first_place,omitempty" jsonschema:"the first place also has this many other mixes, so not every rock there comes from this one"`
}

// OrePrice is what an ore sells for and how hard it is to crack.
type OrePrice struct {
	Ore         string  `json:"ore"`
	SoldAs      string  `json:"sold_as"`
	Price       float64 `json:"typical_sell_price,omitempty" jsonschema:"aUEC per SCU, the middle of recent reports. Missing means no recent report, so it counts as nothing in the score"`
	Instability float64 `json:"instability" jsonschema:"higher is harder to keep under control; the highest is 1000"`
	Resistance  float64 `json:"resistance" jsonschema:"higher needs more laser power; can be below zero for easy ores"`
}

type findSpotsOut struct {
	About  AboutMining `json:"about"`
	Prices AboutPrices `json:"prices"`
	Method string      `json:"method"`
	Total  int         `json:"total_matches"`
	Spots  []SpotRow   `json:"spots" jsonschema:"best first"`
	Ores   []OrePrice  `json:"ores" jsonschema:"every ore in these spots, dearest first"`
}

type getOreIn struct {
	Name   string   `json:"name" jsonschema:"ore or gem, raw or refined, such as Quantainium"`
	Within string   `json:"within,omitempty" jsonschema:"only places to mine in this system, planet, moon, belt or Lagrange point"`
	Avoid  []string `json:"avoid_systems,omitempty" jsonschema:"leave out these star systems for mining, selling and refining"`
	Limit  int      `json:"limit,omitempty" jsonschema:"entries in each list, 1 to 50, default 6"`
}

type getOreOut struct {
	About      AboutMining    `json:"about"`
	Prices     *AboutPrices   `json:"prices,omitempty"`
	Refining   *AboutRefining `json:"refining,omitempty"`
	Ore        mining.Ore     `json:"ore"`
	Spots      []OreSpot      `json:"found_at" jsonschema:"richest first"`
	SpotTotal  int            `json:"found_total"`
	Sell       []Offer        `json:"sell_at" jsonschema:"where to sell it once refined, or as it is for gems; best price first"`
	SellTotal  int            `json:"sell_total"`
	Refineries []OreBonus     `json:"refineries" jsonschema:"best bonus first"`
	Warnings   []string       `json:"warnings,omitempty"`
}

// OreSpot is where one ore is found.
type OreSpot struct {
	Method  string         `json:"method"`
	System  string         `json:"system"`
	Places  []mining.Place `json:"places"`
	More    int            `json:"more_places,omitempty"`
	Content float64        `json:"average_percent_of_ore"`
	Rocks   []RockRow      `json:"rocks" jsonschema:"only rocks that hold this ore"`
}

// OreBonus is one refinery's bonus for an ore.
type OreBonus struct {
	Refinery string  `json:"refinery"`
	System   string  `json:"system"`
	Percent  float64 `json:"bonus_percent" jsonschema:"below zero means the refinery gives back less"`
	Age      float64 `json:"report_age_days"`
}

type findRefineriesIn struct {
	Ores   []string `json:"ores,omitempty" jsonschema:"what you have to refine; left out, every ore counts"`
	Within string   `json:"within,omitempty" jsonschema:"only this system, planet or station"`
	Avoid  []string `json:"avoid_systems,omitempty" jsonschema:"leave out these star systems"`
	Limit  int      `json:"limit,omitempty" jsonschema:"1 to 50, default 8"`
}

// RefineryRow is a refinery with its bonuses.
type RefineryRow struct {
	Refinery string     `json:"refinery"`
	Near     string     `json:"near,omitempty"`
	System   string     `json:"system"`
	Average  float64    `json:"average_bonus_percent" jsonschema:"over the ores asked for, counting an ore with no report as 0"`
	Bonuses  []OreYield `json:"bonuses"`
	Unknown  []string   `json:"no_report_for,omitempty"`
}

// OreYield is a bonus for one ore.
type OreYield struct {
	Ore     string  `json:"ore"`
	Percent float64 `json:"bonus_percent"`
	Age     float64 `json:"report_age_days"`
}

// MethodRow is a way to refine.
type MethodRow struct {
	Name  string `json:"method"`
	Yield string `json:"yield"`
	Cost  string `json:"cost"`
	Speed string `json:"speed"`
}

type findRefineriesOut struct {
	About      AboutRefining `json:"about"`
	Total      int           `json:"total_matches"`
	Refineries []RefineryRow `json:"refineries" jsonschema:"best average bonus first"`
	Methods    []MethodRow   `json:"methods" jsonschema:"the same at every refinery; best yield first"`
}

const mostPlaces = 10

func firstPlaces(p []mining.Place) ([]mining.Place, int) {
	n := min(len(p), mostPlaces)
	return p[:n], len(p) - n
}

// rockRows lists a deposit's rocks, or only those holding one ore.
func rockRows(d mining.Deposit, only string) []RockRow {
	var out []RockRow
	for _, r := range d.Rocks {
		if only != "" && !slices.ContainsFunc(r.Ores, func(c mining.Content) bool { return c.Ore == only }) {
			continue
		}
		v := RockRow{Rock: r.Name, Share: tenth(r.Share)}
		for _, c := range r.Ores {
			v.Ores = append(v.Ores, OreInRock{c.Ore, tenth(c.Min), tenth(c.Max)})
		}
		out = append(out, v)
	}
	return out
}

func tenth(f float64) float64 { return math.Round(f*10) / 10 }

func ageDays(now, at time.Time) float64 { return tenth(now.Sub(at).Hours() / 24) }

func rating(n int, words ...string) string {
	if n < 1 || n > len(words) {
		return "not known"
	}
	return words[n-1]
}

func addMining(s *mcp.Server, store *mining.Store, prices *trade.Store) {
	load := func(ctx context.Context) (*mining.Data, AboutMining, error) {
		d, warn, err := store.Get(ctx)
		if err != nil {
			return nil, AboutMining{}, err
		}
		return d, AboutMining{d.Version, mining.Source, d.Checked, miningCaution, d.Missing, warn}, nil
	}
	loadPrices := func(ctx context.Context) (*trade.Data, AboutPrices, error) {
		d, warn, err := prices.Get(ctx)
		if err != nil {
			return nil, AboutPrices{}, err
		}
		return d, AboutPrices{trade.Source, d.PricesAt, tradeCaution, warn}, nil
	}
	loadRefining := func(ctx context.Context) (*trade.Refining, AboutRefining, error) {
		d, warn, err := prices.Refining(ctx)
		if err != nil {
			return nil, AboutRefining{}, err
		}
		return d, AboutRefining{"UEX (uexcorp.space), reported by players", d.At, refiningCaution, warn}, nil
	}
	avoided := func(system string, avoid []string) bool {
		return slices.ContainsFunc(avoid, func(a string) bool { return strings.EqualFold(strings.TrimSpace(a), system) })
	}
	// sales lists recent places to sell something, best price first.
	sales := func(d *trade.Data, name string, avoid []string) []Offer {
		var out []Offer
		i := slices.IndexFunc(d.Commodities, func(c trade.Commodity) bool { return strings.EqualFold(c.Name, name) })
		if i < 0 {
			return nil
		}
		at := map[int]trade.Terminal{}
		for _, t := range d.Terminals {
			at[t.ID] = t
		}
		for _, p := range d.Prices {
			t, ok := at[p.Terminal]
			if !ok || p.Commodity != d.Commodities[i].ID || p.Sell <= 0 || p.At.Before(prices.Now().AddDate(0, 0, -maxAge)) || avoided(t.System, avoid) {
				continue
			}
			_, sell := offers(p, prices.Now())
			st := stop(t)
			sell.At = &st
			out = append(out, sell)
		}
		slices.SortStableFunc(out, func(a, b Offer) int { return cmp.Compare(b.Price, a.Price) })
		return out
	}

	add(s, "find_mining_spots", "Find mining spots", "Rank places to mine by the likely value of an average rock, or by how much of one ore the rocks hold. Shows the mix of rocks, what each ore sells for and how hard it is to crack.",
		func(ctx context.Context, in findSpotsIn) (out findSpotsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			q := mining.Query{Method: in.Method, Within: in.Within, Avoid: in.Avoid}
			if in.Ore != "" {
				o, err := d.Ore(in.Ore)
				if err != nil {
					return out, err
				}
				q.Ore = o.Name
			}
			p, aboutPrices, err := loadPrices(ctx)
			if err != nil {
				return out, err
			}
			// The middle price, because one wrong report shouldn't decide the ranking.
			ores := map[string]OrePrice{}
			for _, o := range d.Ores {
				v := OrePrice{Ore: o.Name, SoldAs: o.SoldAs, Instability: o.Instability, Resistance: o.Resistance}
				if l := sales(p, o.SoldAs, in.Avoid); len(l) > 0 {
					v.Price = l[len(l)/2].Price
				}
				ores[o.Name] = v
			}
			q.Price = func(ore string) float64 { return ores[ore].Price }
			spots, err := d.Spots(q)
			if err != nil {
				return out, err
			}
			out = findSpotsOut{About: about, Prices: aboutPrices, Method: strings.ToLower(cmp.Or(in.Method, mining.Ship)), Total: len(spots), Spots: []SpotRow{}, Ores: []OrePrice{}}
			shown := map[string]bool{}
			for _, x := range spots[:min(len(spots), limit(in.Limit, 8, 50))] {
				v := SpotRow{System: x.System, Rocks: rockRows(x.Deposit, "")}
				v.Places, v.More = firstPlaces(x.Places)
				for _, o := range d.Deposits {
					if o.ID != x.ID && o.System == x.System && o.Method == x.Method && slices.Contains(o.Places, x.Places[0]) {
						v.AlsoThere++
					}
				}
				if q.Ore != "" {
					v.Content = tenth(x.Score)
				} else if spots[0].Score > 0 {
					v.Score = int(math.Round(100 * x.Score / spots[0].Score))
				}
				out.Spots = append(out.Spots, v)
				for _, r := range x.Rocks {
					for _, c := range r.Ores {
						if o, ok := ores[c.Ore]; ok && !shown[c.Ore] {
							shown[c.Ore] = true
							out.Ores = append(out.Ores, o)
						}
					}
				}
			}
			slices.SortStableFunc(out.Ores, func(a, b OrePrice) int {
				return cmp.Or(cmp.Compare(b.Price, a.Price), strings.Compare(a.Ore, b.Ore))
			})
			return out, nil
		})

	add(s, "get_ore", "Ore details", "Where one ore or gem is found, how hard it is to crack, where it sells and which refineries give the best bonus for it.",
		func(ctx context.Context, in getOreIn) (out getOreOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			o, err := d.Ore(in.Name)
			if err != nil {
				return out, err
			}
			n := limit(in.Limit, 6, 50)
			out = getOreOut{About: about, Ore: o, Spots: []OreSpot{}, Sell: []Offer{}, Refineries: []OreBonus{}}
			var found []mining.Spot
			for _, m := range o.Methods {
				l, err := d.Spots(mining.Query{Method: m, Ore: o.Name, Within: in.Within, Avoid: in.Avoid})
				if err != nil {
					return out, err
				}
				found = append(found, l...)
			}
			slices.SortStableFunc(found, func(a, b mining.Spot) int { return cmp.Compare(b.Score, a.Score) })
			out.SpotTotal = len(found)
			for _, x := range found[:min(n, len(found))] {
				v := OreSpot{Method: x.Method, System: x.System, Content: tenth(x.Score), Rocks: rockRows(x.Deposit, o.Name)}
				v.Places, v.More = firstPlaces(x.Places)
				out.Spots = append(out.Spots, v)
			}
			// UEX being down shouldn't hide where the ore is.
			if p, a, err := loadPrices(ctx); err != nil {
				out.Warnings = append(out.Warnings, err.Error())
			} else {
				l := sales(p, o.SoldAs, in.Avoid)
				out.Prices, out.SellTotal, out.Sell = &a, len(l), append(out.Sell, l[:min(n, len(l))]...)
			}
			if !o.Refines {
				return out, nil
			}
			r, a, err := loadRefining(ctx)
			if err != nil {
				out.Warnings = append(out.Warnings, err.Error())
				return out, nil
			}
			out.Refining = &a
			for _, f := range r.Refineries {
				for _, b := range f.Bonuses {
					if mining.Base(b.Ore) == mining.Base(o.Name) && !avoided(f.System, in.Avoid) {
						out.Refineries = append(out.Refineries, OreBonus{f.Name, f.System, b.Percent, ageDays(prices.Now(), b.At)})
					}
				}
			}
			slices.SortStableFunc(out.Refineries, func(a, b OreBonus) int {
				return cmp.Or(cmp.Compare(b.Percent, a.Percent), cmp.Compare(a.Age, b.Age))
			})
			out.Refineries = out.Refineries[:min(n, len(out.Refineries))]
			return out, nil
		})

	add(s, "find_refineries", "Find refineries", "Rank refineries by their bonus for the ores you have, with how old each report is, and compare refining methods.",
		func(ctx context.Context, in findRefineriesIn) (out findRefineriesOut, err error) {
			r, about, err := loadRefining(ctx)
			if err != nil {
				return out, err
			}
			for _, a := range in.Avoid {
				if !slices.ContainsFunc(r.Refineries, func(f trade.Refinery) bool { return avoided(f.System, []string{a}) }) {
					return out, fmt.Errorf("no refineries are listed in a system called %q; check the spelling", a)
				}
			}
			want := map[string]string{}
			if len(in.Ores) > 0 {
				d, _, err := load(ctx)
				if err != nil {
					return out, err
				}
				for _, q := range in.Ores {
					o, err := d.Ore(q)
					if err != nil {
						return out, err
					}
					want[mining.Base(o.Name)] = o.Name
				}
			}
			out = findRefineriesOut{About: about, Refineries: []RefineryRow{}}
			for _, f := range r.Refineries {
				if avoided(f.System, in.Avoid) || (in.Within != "" && !r.In(f, in.Within)) {
					continue
				}
				v := RefineryRow{Refinery: f.Name, Near: f.Near, System: f.System, Bonuses: []OreYield{}}
				var sum float64
				known := map[string]bool{}
				for _, b := range f.Bonuses {
					if k := mining.Base(b.Ore); len(want) == 0 || want[k] != "" {
						known[k] = true
						sum += b.Percent
						v.Bonuses = append(v.Bonuses, OreYield{b.Ore, b.Percent, ageDays(prices.Now(), b.At)})
					}
				}
				for k, name := range want {
					if !known[k] {
						v.Unknown = append(v.Unknown, name)
					}
				}
				slices.Sort(v.Unknown)
				if n := cmp.Or(len(want), len(v.Bonuses)); n > 0 {
					v.Average = tenth(sum / float64(n))
				}
				slices.SortStableFunc(v.Bonuses, func(a, b OreYield) int {
					return cmp.Or(cmp.Compare(b.Percent, a.Percent), strings.Compare(a.Ore, b.Ore))
				})
				out.Refineries = append(out.Refineries, v)
			}
			slices.SortStableFunc(out.Refineries, func(a, b RefineryRow) int {
				return cmp.Or(cmp.Compare(b.Average, a.Average), cmp.Compare(len(a.Unknown), len(b.Unknown)))
			})
			out.Total = len(out.Refineries)
			out.Refineries = out.Refineries[:min(out.Total, limit(in.Limit, 8, 50))]
			for _, m := range r.Methods {
				out.Methods = append(out.Methods, MethodRow{m.Name, rating(m.Yield, "low", "medium", "high"), rating(m.Cost, "low", "medium", "high"), rating(m.Speed, "slow", "medium", "fast")})
			}
			return out, nil
		})
}
