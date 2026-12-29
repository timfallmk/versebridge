package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

// About says where an answer came from.
type About struct {
	Version string `json:"game_version"`
	Source  string `json:"source"`
	Warning string `json:"warning,omitempty"`
}

func limit(n, def, most int) int {
	if n <= 0 {
		return def
	}
	return min(n, most)
}

// ShipRow is a ship summary.
type ShipRow struct {
	Name       string  `json:"name"`
	Class      string  `json:"class"`
	Maker      string  `json:"manufacturer,omitempty"`
	Kind       string  `json:"kind"`
	Role       string  `json:"role,omitempty"`
	Crew       int     `json:"crew,omitempty"`
	Cargo      float64 `json:"cargo_scu"`
	Length     float64 `json:"length_m"`
	Hull       float64 `json:"hull_hp,omitempty"`
	Shield     float64 `json:"shield_hp,omitempty"`
	PilotDPS   float64 `json:"pilot_dps,omitempty"`
	TurretDPS  float64 `json:"turret_dps,omitempty"`
	MissileDmg float64 `json:"missile_damage,omitempty"`
	Scm        float64 `json:"scm_speed,omitempty"`
	Max        float64 `json:"max_speed,omitempty"`
	QtRange    float64 `json:"quantum_range_gm,omitempty"`
}

func row(s gamedata.Ship) ShipRow {
	return ShipRow{s.Name, s.Class, s.Manufacturer, s.Kind, s.Role, s.Crew, s.Cargo, s.Length, s.Hull, s.Shield,
		s.PilotDPS, s.TurretDPS, s.MissileDmg, s.ScmSpeed, s.MaxSpeed, s.QuantumRange}
}

var shipSort = map[string]func(gamedata.Ship) float64{
	"cargo": func(s gamedata.Ship) float64 { return s.Cargo }, "crew": func(s gamedata.Ship) float64 { return float64(s.Crew) },
	"length": func(s gamedata.Ship) float64 { return s.Length }, "hull": func(s gamedata.Ship) float64 { return s.Hull },
	"shield": func(s gamedata.Ship) float64 { return s.Shield }, "pilot_dps": func(s gamedata.Ship) float64 { return s.PilotDPS },
	"scm_speed": func(s gamedata.Ship) float64 { return s.ScmSpeed }, "max_speed": func(s gamedata.Ship) float64 { return s.MaxSpeed },
	"quantum_range": func(s gamedata.Ship) float64 { return s.QuantumRange },
}

func keys[V any](m map[string]V) string {
	var k []string
	for n := range m {
		k = append(k, n)
	}
	slices.Sort(k)
	return strings.Join(k, ", ")
}

type findShipsIn struct {
	Query     string  `json:"query,omitempty" jsonschema:"words from the name, manufacturer, career or role, such as 'drake' or 'medium fighter'"`
	Kind      string  `json:"kind,omitempty" jsonschema:"ship, ground vehicle, gravlev or power suit"`
	MinCargo  float64 `json:"min_cargo_scu,omitempty"`
	MaxCrew   int     `json:"max_crew,omitempty"`
	MaxLength float64 `json:"max_length_m,omitempty"`
	SortBy    string  `json:"sort_by,omitempty" jsonschema:"largest first: cargo, crew, length, hull, shield, pilot_dps, scm_speed, max_speed or quantum_range. Left out, by name"`
	Limit     int     `json:"limit,omitempty" jsonschema:"1 to 100, default 20"`
}

type findShipsOut struct {
	About About     `json:"about"`
	Total int       `json:"total_matches"`
	Ships []ShipRow `json:"ships"`
}

// SlotView is a slot with the stock part's display name.
type SlotView struct {
	Type      string `json:"type"`
	Location  string `json:"location,omitempty"`
	Size      string `json:"size"`
	Count     int    `json:"count"`
	Stock     string `json:"stock"`
	Swappable bool   `json:"swappable"`
}

type nameIn struct {
	Name string `json:"name" jsonschema:"display name or class name"`
}

type getShipOut struct {
	About About         `json:"about"`
	Ship  gamedata.Ship `json:"ship"`
	Slots []SlotView    `json:"loadout"`
}

type compareIn struct {
	Names []string `json:"names" jsonschema:"2 to 6 ship names"`
}

type compareOut struct {
	About About           `json:"about"`
	Ships []gamedata.Ship `json:"ships"`
}

type findPartsIn struct {
	Query    string `json:"query,omitempty" jsonschema:"words from the name or manufacturer"`
	Type     string `json:"type,omitempty" jsonschema:"such as gun, shield, power plant, cooler, quantum drive, radar, missile, missile rack or mining laser"`
	Size     *int   `json:"size,omitempty"`
	Grade    string `json:"grade,omitempty" jsonschema:"A, B, C or D"`
	Category string `json:"category,omitempty" jsonschema:"Military, Civilian, Industrial, Stealth or Competition"`
	FitsShip string `json:"fits_ship,omitempty" jsonschema:"only parts that can replace something on this ship"`
	SortBy   string `json:"sort_by,omitempty" jsonschema:"a stat such as dps, shield_hp, power_segments, cooling_segments, speed_mms or damage, largest first"`
	Limit    int    `json:"limit,omitempty" jsonschema:"1 to 100, default 20"`
}

// Part is a component without its internal tags.
type Part struct {
	Name        string             `json:"name"`
	Class       string             `json:"class"`
	Type        string             `json:"type"`
	Size        int                `json:"size"`
	Grade       string             `json:"grade,omitempty"`
	Category    string             `json:"category,omitempty"`
	Maker       string             `json:"manufacturer,omitempty"`
	Description string             `json:"description,omitempty"`
	Stats       map[string]float64 `json:"stats,omitempty"`
}

func part(c gamedata.Component) Part {
	return Part{c.Name, c.Class, c.Type, c.Size, c.Grade, c.Category, c.Manufacturer, c.Description, c.Stats}
}

type findPartsOut struct {
	About About  `json:"about"`
	Total int    `json:"total_matches"`
	Parts []Part `json:"components"`
}

type getPartOut struct {
	About   About    `json:"about"`
	Part    Part     `json:"component"`
	StockOn []string `json:"stock_on,omitempty" jsonschema:"ships that come with it"`
}

type carryOut struct {
	About    About            `json:"about"`
	Ship     string           `json:"ship"`
	Vehicles []gamedata.Carry `json:"vehicles"`
	Caution  string           `json:"caution"`
}

type findBlueprintsIn struct {
	Query      string `json:"query,omitempty" jsonschema:"words from the item it makes"`
	Ingredient string `json:"ingredient,omitempty" jsonschema:"only recipes that use this material"`
	Limit      int    `json:"limit,omitempty" jsonschema:"1 to 50, default 15"`
}

type findBlueprintsOut struct {
	About      About                `json:"about"`
	Total      int                  `json:"total_matches"`
	Blueprints []gamedata.Blueprint `json:"blueprints"`
}

type findLocationsIn struct {
	Query   string `json:"query,omitempty" jsonschema:"words from the name"`
	Within  string `json:"within,omitempty" jsonschema:"a system, planet or moon it belongs to, such as Pyro or Hurston"`
	Type    string `json:"type,omitempty" jsonschema:"such as Planet, Moon, LandingZone, Outpost or Manmade"`
	Amenity string `json:"amenity,omitempty" jsonschema:"a service it offers, such as Hospital or Refinery"`
	Limit   int    `json:"limit,omitempty" jsonschema:"1 to 100, default 20"`
}

type findLocationsOut struct {
	About     About               `json:"about"`
	Total     int                 `json:"total_matches"`
	Locations []gamedata.Location `json:"locations"`
}

type dataStatusOut struct {
	About      About    `json:"about"`
	Ships      int      `json:"ships"`
	Components int      `json:"components"`
	Blueprints int      `json:"blueprints"`
	Locations  int      `json:"locations"`
	Types      []string `json:"component_types"`
	NotCovered []string `json:"not_covered"`
}

func addReference(s *mcp.Server, store *gamedata.Store) {
	load := func(ctx context.Context) (*gamedata.Data, About, error) {
		d, warn, err := store.Get(ctx)
		if err != nil {
			return nil, About{}, err
		}
		return d, About{d.Version, gamedata.Source, warn}, nil
	}

	add(s, "find_ships", "Find ships", "Search and rank Star Citizen ships and vehicles by role, size, crew, cargo or combat stats. The files can include ships that are not flyable yet.",
		func(ctx context.Context, in findShipsIn) (out findShipsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			var hits []gamedata.Ship
			for _, v := range d.Ships {
				if gamedata.Match(in.Query, v.Name, v.Manufacturer, v.Career, v.Role) && (in.Kind == "" || strings.EqualFold(in.Kind, v.Kind)) &&
					v.Cargo >= in.MinCargo && (in.MaxCrew == 0 || v.Crew <= in.MaxCrew) && (in.MaxLength == 0 || v.Length <= in.MaxLength) {
					hits = append(hits, v)
				}
			}
			if in.SortBy != "" {
				key := shipSort[in.SortBy]
				if key == nil {
					return out, fmt.Errorf("sort_by must be one of: %s", keys(shipSort))
				}
				slices.SortStableFunc(hits, func(a, b gamedata.Ship) int { return cmp.Compare(key(b), key(a)) })
			}
			out = findShipsOut{About: about, Total: len(hits), Ships: []ShipRow{}}
			for _, v := range hits[:min(len(hits), limit(in.Limit, 20, 100))] {
				out.Ships = append(out.Ships, row(v))
			}
			return out, nil
		})

	add(s, "get_ship", "Ship details", "Full stats and stock loadout for one ship: size, cargo grids, hull, shields, weapons, speeds, quantum drive and every weapon and component slot.",
		func(ctx context.Context, in nameIn) (out getShipOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			v, err := d.Ship(in.Name)
			if err != nil {
				return out, err
			}
			out = getShipOut{About: about, Slots: []SlotView{}}
			for _, sl := range v.Slots {
				size := fmt.Sprintf("S%d", sl.MaxSize)
				if sl.MinSize != sl.MaxSize {
					size = fmt.Sprintf("S%d-S%d", sl.MinSize, sl.MaxSize)
				}
				out.Slots = append(out.Slots, SlotView{sl.Type, sl.Location, size, sl.Count, d.ComponentName(sl.Stock), sl.Editable})
			}
			v.Slots = nil
			out.Ship = v
			return out, nil
		})

	add(s, "compare_ships", "Compare ships", "Put 2 to 6 ships side by side with the same stats for each.",
		func(ctx context.Context, in compareIn) (out compareOut, err error) {
			if len(in.Names) < 2 || len(in.Names) > 6 {
				return out, errors.New("give 2 to 6 ship names")
			}
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			out.About = about
			for _, n := range in.Names {
				v, err := d.Ship(n)
				if err != nil {
					return compareOut{}, err
				}
				v.Slots, v.Description, v.CargoGrids = nil, "", nil
				out.Ships = append(out.Ships, v)
			}
			return out, nil
		})

	add(s, "find_components", "Find components", "Search ship weapons and components by type, size, grade or stat. Set fits_ship to list only parts that can replace something on that ship.",
		func(ctx context.Context, in findPartsIn) (out findPartsOut, err error) {
			if t := strings.ToLower(in.Type); t != "" && !slices.Contains(gamedata.ComponentTypes(), t) {
				return out, fmt.Errorf("type must be one of: %s", strings.Join(gamedata.ComponentTypes(), ", "))
			}
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			var ship gamedata.Ship
			if in.FitsShip != "" {
				if ship, err = d.Ship(in.FitsShip); err != nil {
					return out, err
				}
			}
			var hits []gamedata.Component
			for _, c := range d.Components {
				if gamedata.Match(in.Query, c.Name, c.Manufacturer) && (in.Type == "" || strings.EqualFold(in.Type, c.Type)) &&
					(in.Size == nil || *in.Size == c.Size) && (in.Grade == "" || strings.EqualFold(in.Grade, c.Grade)) &&
					(in.Category == "" || strings.EqualFold(in.Category, c.Category)) &&
					(in.FitsShip == "" || slices.ContainsFunc(ship.Slots, func(sl gamedata.Slot) bool { return sl.Fits(c) })) {
					hits = append(hits, c)
				}
			}
			if in.SortBy != "" {
				if len(hits) > 0 && !slices.ContainsFunc(hits, func(c gamedata.Component) bool { _, ok := c.Stats[in.SortBy]; return ok }) {
					return out, fmt.Errorf("none of the matches has a stat called %q; the first one has: %s", in.SortBy, keys(hits[0].Stats))
				}
				slices.SortStableFunc(hits, func(a, b gamedata.Component) int { return cmp.Compare(b.Stats[in.SortBy], a.Stats[in.SortBy]) })
			}
			out = findPartsOut{About: about, Total: len(hits), Parts: []Part{}}
			for _, c := range hits[:min(len(hits), limit(in.Limit, 20, 100))] {
				c.Description = ""
				out.Parts = append(out.Parts, part(c))
			}
			return out, nil
		})

	add(s, "get_component", "Component details", "Stats for one ship weapon or component, and which ships come with it.",
		func(ctx context.Context, in nameIn) (out getPartOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			c, err := d.Component(in.Name)
			if err != nil {
				return out, err
			}
			out = getPartOut{About: about, Part: part(c)}
			for _, v := range d.Ships {
				if slices.ContainsFunc(v.Slots, func(sl gamedata.Slot) bool { return strings.EqualFold(sl.Stock, c.Class) }) && !slices.Contains(out.StockOn, v.Name) {
					out.StockOn = append(out.StockOn, v.Name)
				}
			}
			return out, nil
		})

	add(s, "vehicles_that_fit", "Vehicles that fit inside", "Estimate which vehicles and small ships fit on a ship's cargo floor.",
		func(ctx context.Context, in nameIn) (out carryOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			v, err := d.Ship(in.Name)
			if err != nil {
				return out, err
			}
			return carryOut{about, v.Name, d.CanCarry(v),
				"An estimate from floor length and width only. The game files used here have no ramp or ceiling heights, and separate vehicle bays and hangars are not included."}, nil
		})

	add(s, "find_blueprints", "Find blueprints", "Search crafting recipes by the item they make or a material they use, with ingredients, craft time and the reward pools that grant them.",
		func(ctx context.Context, in findBlueprintsIn) (out findBlueprintsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			out = findBlueprintsOut{About: about, Blueprints: []gamedata.Blueprint{}}
			n := limit(in.Limit, 15, 50)
			for _, b := range d.Blueprints {
				if !gamedata.Match(in.Query, b.Output) || (in.Ingredient != "" &&
					!slices.ContainsFunc(b.Ingredients, func(i gamedata.Ingredient) bool { return gamedata.Match(in.Ingredient, i.Name) })) {
					continue
				}
				if out.Total++; len(out.Blueprints) < n {
					out.Blueprints = append(out.Blueprints, b)
				}
			}
			return out, nil
		})

	add(s, "find_locations", "Find locations", "Search star map locations by name, parent body, type or the services they offer.",
		func(ctx context.Context, in findLocationsIn) (out findLocationsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			out = findLocationsOut{About: about, Locations: []gamedata.Location{}}
			n := limit(in.Limit, 20, 100)
			for _, l := range d.Locations {
				if !gamedata.Match(in.Query, l.Name) || (in.Type != "" && !strings.EqualFold(in.Type, l.Type)) ||
					(in.Within != "" && !slices.ContainsFunc(l.Path, func(p string) bool { return gamedata.Match(in.Within, p) })) ||
					(in.Amenity != "" && !slices.ContainsFunc(l.Amenities, func(a string) bool { return gamedata.Match(in.Amenity, a) })) {
					continue
				}
				if out.Total++; len(out.Locations) < n {
					out.Locations = append(out.Locations, l)
				}
			}
			return out, nil
		})

	add(s, "data_status", "Data status", "Which game version the reference data is from, how much there is, and what is not covered.",
		func(ctx context.Context, _ struct{}) (out dataStatusOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			return dataStatusOut{about, len(d.Ships), len(d.Components), len(d.Blueprints), len(d.Locations), gamedata.ComponentTypes(),
				[]string{"commodity and item prices", "trade routes", "contract offers", "which ships a player owns"}}, nil
		})
}
