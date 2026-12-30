package trade

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

// UEX lets refinery data be cached for a day.
const refineriesEvery = 24 * time.Hour

// Bonus is how much more, or less, of an ore a refinery gives back, in percent.
type Bonus struct {
	Ore     string    `json:"ore"`
	Percent float64   `json:"percent"`
	At      time.Time `json:"at"`
}

// Refinery is a place that refines ore.
type Refinery struct {
	Name    string  `json:"name"`
	Place   string  `json:"place,omitempty"`
	Near    string  `json:"near,omitempty"`
	System  string  `json:"system"`
	Bonuses []Bonus `json:"bonuses"`
}

// Method is a way to refine. Ratings run from 1 (low, or slow) to 3 (high, or fast).
type Method struct {
	Name  string `json:"name"`
	Yield int    `json:"yield"`
	Cost  int    `json:"cost"`
	Speed int    `json:"speed"`
}

// Refining is one consistent copy of the refinery data.
type Refining struct {
	Format     int        `json:"format"`
	At         time.Time  `json:"at"`
	Refineries []Refinery `json:"refineries"`
	Methods    []Method   `json:"methods"`
}

func (s *Store) refiningFile() string { return filepath.Join(s.Dir, "refineries.json") }

// Refining returns refinery data and a warning when it may be out of date.
func (s *Store) Refining(ctx context.Context) (*Refining, string, error) {
	s.refiningMu.Lock()
	defer s.refiningMu.Unlock()
	if s.refining == nil {
		if b, err := os.ReadFile(s.refiningFile()); err == nil {
			var d Refining
			if json.Unmarshal(b, &d) == nil && d.Format == format && len(d.Refineries) > 0 {
				s.refining = &d
			}
		}
	}
	now := s.Now()
	if s.refining != nil && now.Sub(s.refining.At) < refineriesEvery {
		return s.refining, "", nil
	}
	if !now.Before(s.refiningRetry) {
		d, err := s.downloadRefining(ctx)
		if err == nil {
			d.At, s.refining = now, d
			// A failed save only costs a download next time.
			_ = gamedata.SaveJSON(s.refiningFile(), d)
			return d, "", nil
		}
		if s.refining == nil {
			return nil, "", fmt.Errorf("could not download refinery data from UEX: %w", err)
		}
		s.refiningRetry = now.Add(retryEvery)
	}
	return s.refining, "Could not reach UEX for newer refinery reports, so these are the saved ones.", nil
}

func (s *Store) downloadRefining(ctx context.Context) (*Refining, error) {
	var yields []struct {
		Terminal num    `json:"id_terminal"`
		Name     string `json:"terminal_name"`
		Station  string `json:"space_station_name"`
		City     string `json:"city_name"`
		Outpost  string `json:"outpost_name"`
		Orbit    string `json:"orbit_name"`
		System   string `json:"star_system_name"`
		Ore      string `json:"commodity_name"`
		Percent  num    `json:"value"`
		Modified num    `json:"date_modified"`
	}
	if err := s.get(ctx, "refineries_yields", &yields); err != nil {
		return nil, err
	}
	var methods []struct {
		Name  string `json:"name"`
		Yield num    `json:"rating_yield"`
		Cost  num    `json:"rating_cost"`
		Speed num    `json:"rating_speed"`
	}
	if err := s.get(ctx, "refineries_methods", &methods); err != nil {
		return nil, err
	}
	d := &Refining{Format: format}
	at := map[int]int{}
	for _, y := range yields {
		i, ok := at[int(y.Terminal)]
		if !ok {
			i = len(d.Refineries)
			at[int(y.Terminal)] = i
			d.Refineries = append(d.Refineries, Refinery{Name: y.Name, Place: cmp.Or(y.Station, y.City, y.Outpost), Near: y.Orbit, System: y.System})
		}
		r := &d.Refineries[i]
		r.Bonuses = append(r.Bonuses, Bonus{y.Ore, float64(y.Percent), time.Unix(int64(y.Modified), 0).UTC()})
	}
	if len(d.Refineries) == 0 {
		return nil, errors.New("UEX sent no refineries")
	}
	slices.SortFunc(d.Refineries, func(a, b Refinery) int { return strings.Compare(a.Name, b.Name) })
	for _, m := range methods {
		d.Methods = append(d.Methods, Method{m.Name, int(m.Yield), int(m.Cost), int(m.Speed)})
	}
	slices.SortStableFunc(d.Methods, func(a, b Method) int {
		return cmp.Or(cmp.Compare(b.Yield, a.Yield), cmp.Compare(a.Cost, b.Cost), cmp.Compare(b.Speed, a.Speed))
	})
	return d, nil
}

// In reports whether the refinery is in or at the place a player named. As with
// terminals, a system's name doesn't match a gateway elsewhere that leads to it.
func (d *Refining) In(r Refinery, place string) bool {
	if slices.ContainsFunc(d.Refineries, func(o Refinery) bool { return squash(o.System) == squash(place) }) {
		return squash(r.System) == squash(place)
	}
	text := []string{r.Name, r.Place, r.Near, r.System}
	return gamedata.Match(place, text...) || slices.ContainsFunc(text, func(s string) bool { return strings.Contains(squash(s), squash(place)) })
}
