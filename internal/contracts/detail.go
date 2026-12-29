package contracts

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Detail is what the source knows about one contract beyond the list.
type Detail struct {
	Description   string       `json:"description,omitempty"`
	Places        []string     `json:"possible_places,omitempty" jsonschema:"where it may send the player; the game picks when it offers the contract"`
	MorePlaces    int          `json:"more_places,omitempty"`
	TimeLimit     float64      `json:"time_limit_minutes,omitempty"`
	Cargo         []Cargo      `json:"cargo,omitempty"`
	Enemies       []Enemies    `json:"enemies,omitempty"`
	Blueprints    []Pool       `json:"blueprint_pools,omitempty"`
	Items         []string     `json:"reward_items,omitempty"`
	Gained        []Reputation `json:"reputation_gained,omitempty"`
	Lost          []Reputation `json:"reputation_lost_on_failure,omitempty"`
	After         []string     `json:"needs_one_of_these_first,omitempty" jsonschema:"contracts that must be finished before this one is offered"`
	MaxCrimeStat  *int         `json:"max_crime_stat,omitempty"`
	CriminalFails bool         `json:"fails_if_you_become_a_criminal,omitempty"`
	Page          string       `json:"page,omitempty" jsonschema:"web page to link to"`
}

// Cargo is something to deliver.
type Cargo struct {
	What         []string `json:"what" jsonschema:"one of these"`
	MinSCU       float64  `json:"min_scu,omitempty"`
	MaxSCU       float64  `json:"max_scu,omitempty"`
	MaxAmount    int      `json:"max_amount,omitempty"`
	MaxContainer float64  `json:"max_container_scu,omitempty"`
}

// Enemies is a wave or group of enemies.
type Enemies struct {
	Group string   `json:"group"`
	Min   int      `json:"min"`
	Max   int      `json:"max"`
	Ships []string `json:"ships,omitempty" jsonschema:"some of the ships it is drawn from"`
}

// Pool is a set of blueprints that one is awarded from.
type Pool struct {
	Chance float64  `json:"chance_percent"`
	Items  []string `json:"items"`
}

// Reputation is standing gained or lost with a faction.
type Reputation struct {
	With   string `json:"with"`
	For    string `json:"for,omitempty"`
	Amount int    `json:"amount"`
}

const (
	mostPlaces = 25
	mostShips  = 8
)

type rawDetail struct {
	Description string   `json:"description"`
	Variants    []string `json:"description_variants"`
	Tokens      tokens   `json:"mission_tokens"`
	Locations   []struct {
		Purpose   string  `json:"purpose"`
		Locations []named `json:"locations"`
	} `json:"starmap_locations"`
	Deadline *struct {
		Minutes float64 `json:"completion_time_minutes"`
	} `json:"deadline"`
	Cargo []struct {
		Name         string  `json:"name"`
		Items        []named `json:"items"`
		MinSCU       float64 `json:"min_scu"`
		MaxSCU       float64 `json:"max_scu"`
		MaxAmount    int     `json:"max_amount"`
		MaxContainer float64 `json:"max_container_size"`
	} `json:"hauling_orders"`
	Combat *struct {
		Summary struct {
			Groups []struct {
				Name string `json:"group_name"`
				Min  int    `json:"min"`
				Max  int    `json:"max"`
			} `json:"by_group"`
		} `json:"summary"`
		Spawns []struct {
			Group string  `json:"group_name"`
			Ships []named `json:"ships"`
		} `json:"aggregated_spawns"`
	} `json:"combat"`
	Blueprints []struct {
		Chance float64 `json:"drop_chance_percent"`
		Items  []named `json:"items"`
	} `json:"blueprints"`
	Items []struct {
		Name   string `json:"name"`
		Amount int    `json:"amount"`
	} `json:"reward_items"`
	Gained []rawReputation `json:"reputation_gained"`
	Lost   []rawReputation `json:"reputation_lost"`
	After  []struct {
		Missions []struct {
			Title string `json:"title"`
		} `json:"missions"`
	} `json:"prerequisite_groups"`
	MaxCrimeStat  *int   `json:"max_crime_stat"`
	CriminalFails bool   `json:"fail_if_became_criminal"`
	Page          string `json:"web_url"`
}

// tokens are the choices for each blank in a contract's text. The API sends an
// empty list instead of an empty object when there are none.
type tokens map[string][]string

func (t *tokens) UnmarshalJSON(b []byte) error {
	if string(b) == "[]" {
		return nil
	}
	return json.Unmarshal(b, (*map[string][]string)(t))
}

type rawReputation struct {
	Faction string `json:"faction"`
	Scope   string `json:"scope"`
	Amount  int    `json:"amount"`
}

// Detail asks the source for one contract. Answers are kept until Versebridge
// closes, because they change only with the game.
func (s *Store) Detail(ctx context.Context, id string) (Detail, error) {
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	if d, ok := s.details[id]; ok {
		return d, nil
	}
	var body struct {
		Data rawDetail `json:"data"`
	}
	if err := s.get(ctx, "missions/"+url.PathEscape(id), &body); err != nil {
		return Detail{}, err
	}
	d := body.Data.detail()
	if s.details == nil {
		s.details = map[string]Detail{}
	}
	s.details[id] = d
	return d, nil
}

func (r rawDetail) detail() Detail {
	d := Detail{Description: text(r.Description), Gained: reputation(r.Gained), Lost: reputation(r.Lost),
		MaxCrimeStat: r.MaxCrimeStat, CriminalFails: r.CriminalFails, Page: r.Page}
	if (d.Description == "" || strings.HasPrefix(d.Description, "[")) && len(r.Variants) > 0 {
		d.Description = text(r.Variants[0])
	}
	add := func(p string) {
		if p = clean(p); p != "" && !slices.Contains(d.Places, p) {
			d.Places = append(d.Places, p)
		}
	}
	var addresses []string
	for k := range r.Tokens {
		if strings.HasSuffix(k, "|Address") {
			addresses = append(addresses, k)
		}
	}
	slices.Sort(addresses)
	for _, k := range addresses {
		for _, p := range r.Tokens[k] {
			add(p)
		}
	}
	for _, g := range r.Locations {
		for _, p := range g.Locations {
			add(p.Name)
		}
	}
	d.MorePlaces = max(len(d.Places)-mostPlaces, 0)
	d.Places = d.Places[:len(d.Places)-d.MorePlaces]
	if r.Deadline != nil {
		d.TimeLimit = r.Deadline.Minutes
	}
	for _, c := range r.Cargo {
		d.Cargo = append(d.Cargo, Cargo{names(append([]named{{c.Name}}, c.Items...)), c.MinSCU, c.MaxSCU, c.MaxAmount, max(c.MaxContainer, 0)}) // -1 means no limit
	}
	if r.Combat != nil {
		for _, g := range r.Combat.Summary.Groups {
			e := Enemies{Group: g.Name, Min: g.Min, Max: g.Max}
			for _, sp := range r.Combat.Spawns {
				if sp.Group == g.Name {
					e.Ships = append(e.Ships, names(sp.Ships)...)
				}
			}
			e.Ships = e.Ships[:min(len(e.Ships), mostShips)]
			d.Enemies = append(d.Enemies, e)
		}
	}
	for _, p := range r.Blueprints {
		d.Blueprints = append(d.Blueprints, Pool{p.Chance, names(p.Items)})
	}
	for _, i := range r.Items {
		d.Items = append(d.Items, fmt.Sprintf("%d x %s", max(i.Amount, 1), i.Name))
	}
	for _, g := range r.After {
		for _, m := range g.Missions {
			if m.Title != "" && !slices.Contains(d.After, m.Title) {
				d.After = append(d.After, m.Title)
			}
		}
	}
	return d
}

func reputation(in []rawReputation) (out []Reputation) {
	for _, r := range in {
		if v := (Reputation{clean(r.Faction), r.Scope, r.Amount}); r.Amount != 0 && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

var (
	breaks = regexp.MustCompile(`(?i)<br\s*/?>`)
	tags   = regexp.MustCompile(`</?[A-Za-z][^>]*>`)
	blanks = regexp.MustCompile(`\n\s*\n\s*`)
)

// text turns the source's mix of HTML and game markup into plain text.
func text(s string) string {
	if placeholder(s) {
		return ""
	}
	s = html.UnescapeString(tags.ReplaceAllString(breaks.ReplaceAllString(s, "\n"), ""))
	return strings.TrimSpace(blanks.ReplaceAllString(s, "\n\n"))
}
