package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/gamedata"
	"github.com/timfallmk/versebridge/internal/trade"
)

// maxAge is how many days old a price report can be before it is left out.
const maxAge = 7

const tradeCaution = "Players report these prices, and stock and demand change all the time. Check the terminal before spending a lot."

const unbackedCaution = "Unusually high margin that no other terminal's prices back up. It may be real, or one wrong or outdated report. Check both terminals, or try a small load first."

// AboutPrices says where prices came from and when they were downloaded.
type AboutPrices struct {
	Source  string    `json:"source"`
	Checked time.Time `json:"downloaded_at"`
	Caution string    `json:"caution"`
	Warning string    `json:"warning,omitempty"`
}

// Stop is a terminal in an answer.
type Stop struct {
	Terminal    string `json:"terminal"`
	Place       string `json:"place,omitempty"`
	Body        string `json:"near,omitempty"`
	System      string `json:"system"`
	AutoLoad    bool   `json:"auto_load,omitempty"`
	LoadingDock bool   `json:"loading_dock,omitempty"`
	DockingPort bool   `json:"docking_port,omitempty"`
}

func stop(t trade.Terminal) Stop {
	return Stop{t.Name, t.Place, cmp.Or(t.Moon, t.Planet, t.Near), t.System, t.AutoLoad, t.LoadingDock, t.DockingPort}
}

type findCommoditiesIn struct {
	Query   string `json:"query,omitempty" jsonschema:"words from the name or kind, such as 'gold' or 'metal'"`
	Illegal *bool  `json:"illegal,omitempty" jsonschema:"true for only illegal goods, false for only legal ones"`
	Limit   int    `json:"limit,omitempty" jsonschema:"1 to 300, default 30"`
}

// CommodityRow is a commodity with its best recent prices.
type CommodityRow struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind,omitempty"`
	Illegal  bool     `json:"illegal,omitempty"`
	Hazards  []string `json:"hazards,omitempty"`
	BestBuy  float64  `json:"lowest_buy_price,omitempty" jsonschema:"aUEC per SCU the player pays"`
	BestSell float64  `json:"highest_sell_price,omitempty" jsonschema:"aUEC per SCU the player gets"`
}

type findCommoditiesOut struct {
	About       AboutPrices    `json:"about"`
	Total       int            `json:"total_matches"`
	Commodities []CommodityRow `json:"commodities"`
}

type getCommodityIn struct {
	Name   string `json:"name" jsonschema:"commodity name or code"`
	Within string `json:"within,omitempty" jsonschema:"only terminals in this system, planet, moon or station"`
	MaxAge int    `json:"max_age_days,omitempty" jsonschema:"leave out reports older than this, default 7"`
	Limit  int    `json:"limit,omitempty" jsonschema:"terminals in each list, 1 to 100, default 10"`
}

// Offer is one commodity's price at one terminal.
type Offer struct {
	Commodity string  `json:"commodity,omitempty"`
	At        *Stop   `json:"at,omitempty"`
	Price     float64 `json:"price" jsonschema:"aUEC per SCU"`
	Amount    *int    `json:"scu,omitempty" jsonschema:"stock when buying, or an estimate of how much more the terminal takes when selling. Missing means not known"`
	Level     string  `json:"terminal_inventory,omitempty" jsonschema:"how full the terminal is"`
	Boxes     []int   `json:"container_sizes,omitempty"`
	Age       float64 `json:"report_age_days"`
}

func offers(p trade.Price, now time.Time) (buy, sell Offer) {
	age := math.Round(now.Sub(p.At).Hours()/2.4) / 10
	return Offer{Price: p.Buy, Amount: &p.Stock, Level: trade.Level(p.BuyLevel), Boxes: p.Boxes, Age: age},
		Offer{Price: p.Sell, Amount: p.Room, Level: trade.Level(p.SellLevel), Boxes: p.Boxes, Age: age}
}

type getCommodityOut struct {
	About     AboutPrices     `json:"about"`
	Commodity trade.Commodity `json:"commodity"`
	Buy       []Offer         `json:"buy_at" jsonschema:"where the player can buy it, cheapest first"`
	BuyTotal  int             `json:"buy_total"`
	Sell      []Offer         `json:"sell_at" jsonschema:"where the player can sell it, best price first"`
	SellTotal int             `json:"sell_total"`
	Old       int             `json:"left_out_as_old,omitempty"`
}

type findTerminalsIn struct {
	Query       string `json:"query,omitempty" jsonschema:"words from the terminal, station, city, moon, planet or system"`
	LoadingDock bool   `json:"loading_dock,omitempty" jsonschema:"only places with an external loading area for large ships"`
	MinBox      int    `json:"min_container_scu,omitempty" jsonschema:"only places that handle containers this big, such as 32"`
	Limit       int    `json:"limit,omitempty" jsonschema:"1 to 200, default 20"`
}

// TerminalRow is a terminal summary.
type TerminalRow struct {
	Stop
	MaxBox int `json:"max_container_scu,omitempty"`
	Sells  int `json:"goods_you_can_buy"`
	Buys   int `json:"goods_you_can_sell"`
}

type findTerminalsOut struct {
	About     AboutPrices   `json:"about"`
	Total     int           `json:"total_matches"`
	Terminals []TerminalRow `json:"terminals"`
}

type getTerminalOut struct {
	About    AboutPrices `json:"about"`
	Terminal TerminalRow `json:"terminal"`
	Buy      []Offer     `json:"you_can_buy"`
	Sell     []Offer     `json:"you_can_sell"`
}

type findRoutesIn struct {
	Ship      string  `json:"ship,omitempty" jsonschema:"ship name, to use its cargo capacity. Give this or cargo_scu"`
	Cargo     int     `json:"cargo_scu,omitempty" jsonschema:"free cargo space; overrides the ship's capacity"`
	Budget    float64 `json:"budget_auec,omitempty" jsonschema:"money available to buy cargo. Left out, no limit"`
	From      string  `json:"from,omitempty" jsonschema:"buy at this terminal, station, moon, planet or system"`
	To        string  `json:"to,omitempty" jsonschema:"sell at this terminal, station, moon, planet or system"`
	Within    string  `json:"within,omitempty" jsonschema:"keep both ends in this system or planet, such as Stanton"`
	Commodity string  `json:"commodity,omitempty"`
	Illegal   bool    `json:"include_illegal,omitempty" jsonschema:"also show illegal goods, default false"`
	MaxAge    int     `json:"max_age_days,omitempty" jsonschema:"leave out reports older than this, default 7"`
	SortBy    string  `json:"sort_by,omitempty" jsonschema:"profit (default), profit_per_gm for short hops, or roi for a small budget"`
	Limit     int     `json:"limit,omitempty" jsonschema:"1 to 50, default 10"`
}

// RouteRow is one trade run.
type RouteRow struct {
	Commodity string   `json:"commodity"`
	Illegal   bool     `json:"illegal,omitempty"`
	Hazards   []string `json:"hazards,omitempty"`
	From      Stop     `json:"from"`
	To        Stop     `json:"to"`
	Buy       Offer    `json:"buy"`
	Sell      Offer    `json:"sell"`
	Load      int      `json:"load_scu"`
	LimitedBy string   `json:"load_limited_by" jsonschema:"cargo space, stock, demand or budget"`
	Cost      float64  `json:"cost_auec"`
	Profit    float64  `json:"profit_auec"`
	ROI       float64  `json:"roi_percent"`
	Distance  *float64 `json:"distance_gm,omitempty" jsonschema:"quantum distance in gigametres; 0 means both are around the same planet or station. Missing means not known"`
	Others    int      `json:"other_places_to_sell"`
	Caution   string   `json:"caution,omitempty" jsonschema:"tell the player this when suggesting the route"`
}

type findRoutesOut struct {
	About    AboutPrices `json:"about"`
	Capacity int         `json:"cargo_scu"`
	Total    int         `json:"total_matches"`
	Routes   []RouteRow  `json:"routes"`
	Note     string      `json:"note"`
}

func addTrade(s *mcp.Server, store *trade.Store, ships *gamedata.Store) {
	load := func(ctx context.Context) (*trade.Data, AboutPrices, error) {
		d, warn, err := store.Get(ctx)
		if err != nil {
			return nil, AboutPrices{}, err
		}
		return d, AboutPrices{trade.Source, d.PricesAt, tradeCaution, warn}, nil
	}
	since := func(days int) time.Time { return store.Now().AddDate(0, 0, -limit(days, maxAge, 3650)) }

	add(s, "find_commodities", "Find commodities", "Search tradeable commodities, with the lowest buying and highest selling price reported in the last week, and whether they are illegal or hazardous.",
		func(ctx context.Context, in findCommoditiesIn) (out findCommoditiesOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			buy, sell := map[int]float64{}, map[int]float64{}
			for _, p := range d.Prices {
				if p.At.Before(since(0)) {
					continue
				}
				if p.Buy > 0 && p.Stock > 0 && (buy[p.Commodity] == 0 || p.Buy < buy[p.Commodity]) {
					buy[p.Commodity] = p.Buy
				}
				sell[p.Commodity] = max(sell[p.Commodity], p.Sell)
			}
			out = findCommoditiesOut{About: about, Commodities: []CommodityRow{}}
			n := limit(in.Limit, 30, 300)
			for _, c := range d.Commodities {
				if !gamedata.Match(in.Query, c.Name, c.Kind, c.Code) || (in.Illegal != nil && *in.Illegal != c.Illegal) {
					continue
				}
				if out.Total++; len(out.Commodities) < n {
					out.Commodities = append(out.Commodities, CommodityRow{c.Name, c.Kind, c.Illegal, c.Hazards, buy[c.ID], sell[c.ID]})
				}
			}
			return out, nil
		})

	add(s, "get_commodity", "Commodity prices", "Where to buy and sell one commodity, with price, stock, demand and how old each report is.",
		func(ctx context.Context, in getCommodityIn) (out getCommodityOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			c, err := d.Commodity(in.Name)
			if err != nil {
				return out, err
			}
			at := map[int]trade.Terminal{}
			for _, t := range d.Terminals {
				if in.Within == "" || d.In(t, in.Within) {
					at[t.ID] = t
				}
			}
			out = getCommodityOut{About: about, Commodity: c, Buy: []Offer{}, Sell: []Offer{}}
			for _, p := range d.Prices {
				t, ok := at[p.Terminal]
				if !ok || p.Commodity != c.ID {
					continue
				}
				if p.At.Before(since(in.MaxAge)) {
					out.Old++
					continue
				}
				st := stop(t)
				buy, sell := offers(p, store.Now())
				buy.At, sell.At = &st, &st
				if p.Buy > 0 {
					out.Buy = append(out.Buy, buy)
				}
				if p.Sell > 0 {
					out.Sell = append(out.Sell, sell)
				}
			}
			slices.SortStableFunc(out.Buy, func(a, b Offer) int { return cmp.Compare(a.Price, b.Price) })
			slices.SortStableFunc(out.Sell, func(a, b Offer) int { return cmp.Compare(b.Price, a.Price) })
			n := limit(in.Limit, 10, 100)
			out.BuyTotal, out.SellTotal = len(out.Buy), len(out.Sell)
			out.Buy, out.Sell = out.Buy[:min(n, len(out.Buy))], out.Sell[:min(n, len(out.Sell))]
			return out, nil
		})

	row := func(d *trade.Data, t trade.Terminal) TerminalRow {
		r := TerminalRow{Stop: stop(t), MaxBox: t.MaxBox}
		for _, p := range d.Prices {
			if p.Terminal == t.ID && p.Buy > 0 {
				r.Sells++
			}
			if p.Terminal == t.ID && p.Sell > 0 {
				r.Buys++
			}
		}
		return r
	}

	add(s, "find_terminals", "Find trade terminals", "Search commodity terminals by place, container size or loading area.",
		func(ctx context.Context, in findTerminalsIn) (out findTerminalsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			out = findTerminalsOut{About: about, Terminals: []TerminalRow{}}
			n := limit(in.Limit, 20, 200)
			for _, t := range d.Terminals {
				if (in.Query != "" && !d.In(t, in.Query)) || (in.LoadingDock && !t.LoadingDock) || t.MaxBox < in.MinBox {
					continue
				}
				if out.Total++; len(out.Terminals) < n {
					out.Terminals = append(out.Terminals, row(d, t))
				}
			}
			return out, nil
		})

	add(s, "get_terminal", "Terminal prices", "Everything one commodity terminal buys and sells, with price, stock, demand and how old each report is.",
		func(ctx context.Context, in nameIn) (out getTerminalOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			t, err := d.Terminal(in.Name)
			if err != nil {
				return out, err
			}
			names := map[int]string{}
			for _, c := range d.Commodities {
				names[c.ID] = c.Name
			}
			out = getTerminalOut{About: about, Terminal: row(d, t), Buy: []Offer{}, Sell: []Offer{}}
			for _, p := range d.Prices {
				if p.Terminal != t.ID {
					continue
				}
				buy, sell := offers(p, store.Now())
				buy.Commodity, sell.Commodity = names[p.Commodity], names[p.Commodity]
				if p.Buy > 0 {
					out.Buy = append(out.Buy, buy)
				}
				if p.Sell > 0 {
					out.Sell = append(out.Sell, sell)
				}
			}
			byName := func(a, b Offer) int { return strings.Compare(a.Commodity, b.Commodity) }
			slices.SortFunc(out.Buy, byName)
			slices.SortFunc(out.Sell, byName)
			return out, nil
		})

	add(s, "find_trade_routes", "Find trade routes", "Rank buy-and-sell runs for a ship or cargo space and a budget. The load accounts for stock, known demand and container sizes. For a round trip, call it again with from and to swapped.",
		func(ctx context.Context, in findRoutesIn) (out findRoutesOut, err error) {
			q := trade.Query{Capacity: in.Cargo, Budget: in.Budget, From: in.From, To: in.To, Within: in.Within, Illegal: in.Illegal, Since: since(in.MaxAge), SortBy: in.SortBy}
			if in.Cargo < 0 || in.Budget < 0 {
				return out, errors.New("cargo_scu and budget_auec can't be negative")
			}
			if q.Capacity == 0 {
				if in.Ship == "" {
					return out, errors.New("give a ship or cargo_scu")
				}
				g, _, err := ships.Get(ctx)
				if err != nil {
					return out, err
				}
				v, err := g.Ship(in.Ship)
				if err != nil {
					return out, err
				}
				if q.Capacity = int(v.Cargo); q.Capacity == 0 {
					return out, fmt.Errorf("the %s has no cargo capacity in the game files; give cargo_scu instead", v.Name)
				}
			}
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			if in.Commodity != "" {
				c, err := d.Commodity(in.Commodity)
				if err != nil {
					return out, err
				}
				if c.Illegal && !in.Illegal {
					return out, fmt.Errorf("%s is illegal; set include_illegal to see routes for it", c.Name)
				}
				q.Commodity = c.ID
			}
			routes, err := d.Routes(q)
			if err != nil {
				return out, err
			}
			out = findRoutesOut{About: about, Capacity: q.Capacity, Total: len(routes), Routes: []RouteRow{},
				Note: "One route per commodity and starting terminal, using its best destination. Destinations last reported as full are left out. When sell.scu is missing, demand is not known and the terminal may not take the whole load. Travel time, fuel and landing limits for large ships are not included."}
			for _, r := range routes[:min(len(routes), limit(in.Limit, 10, 50))] {
				buy, _ := offers(r.Buy, store.Now())
				_, sell := offers(r.Sell, store.Now())
				v := RouteRow{Commodity: r.Commodity.Name, Illegal: r.Commodity.Illegal, Hazards: r.Commodity.Hazards, From: stop(r.From), To: stop(r.To), Buy: buy, Sell: sell,
					Load: r.Load, LimitedBy: r.LimitedBy, Cost: math.Round(r.Cost), Profit: math.Round(r.Profit), ROI: math.Round(10*r.ROI()) / 10, Others: r.Others}
				if r.Unbacked {
					v.Caution = unbackedCaution
				}
				if r.Known {
					v.Distance = &r.Distance
				}
				out.Routes = append(out.Routes, v)
			}
			return out, nil
		})
}
