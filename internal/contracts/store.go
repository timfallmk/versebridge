// Package contracts reads the game's contracts from the Star Citizen Wiki API,
// a community extract of the game files.
package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

const (
	// format changes whenever the cached shape does, so an old cache is rebuilt.
	format = 1
	// The API caches its own answers for up to a day.
	every      = 24 * time.Hour
	retryEvery = 5 * time.Minute
	pageSize   = 200 // the most the API allows
	maxPages   = 200
)

// Source names where contracts come from. The API asks for this credit.
const Source = "Star Citizen Wiki API (api.star-citizen.wiki), from the game files"

// Contract is one version of a contract. The game files often hold many
// versions under one title, with different pay, places and ranks.
type Contract struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Internal string   `json:"internal"`
	Giver    string   `json:"giver,omitempty"`
	Type     string   `json:"type"`
	Systems  []string `json:"systems,omitempty"`
	// Guessed means the source listed no system, so it was read from the internal name.
	Guessed    bool     `json:"guessed,omitempty"`
	Illegal    bool     `json:"illegal,omitempty"`
	Unreleased bool     `json:"unreleased,omitempty"`
	PvP        bool     `json:"pvp,omitempty"`
	Fighting   string   `json:"fighting"`
	EnemiesMin int      `json:"enemies_min,omitempty"`
	EnemiesMax int      `json:"enemies_max,omitempty"`
	PayMin     int      `json:"pay_min,omitempty"` // 0 means the source has no figure
	PayMax     int      `json:"pay_max,omitempty"`
	Currency   string   `json:"currency,omitempty"` // empty means aUEC
	Cost       int      `json:"cost,omitempty"`
	Rank       string   `json:"rank,omitempty"`
	Reputation *int     `json:"reputation,omitempty"` // nil means none listed
	Once       bool     `json:"once,omitempty"`
	Shareable  bool     `json:"shareable,omitempty"`
	Blueprints []string `json:"blueprints,omitempty"`
	Cargo      []string `json:"cargo,omitempty"`
}

// How likely a contract is to involve fighting.
const (
	FightingYes    = "yes"
	FightingLikely = "likely"
	FightingNone   = "none listed"
)

// Data is one consistent copy of the contract list.
type Data struct {
	Format    int        `json:"format"`
	At        time.Time  `json:"at"`
	Version   string     `json:"version"`
	Missing   int        `json:"missing,omitempty"` // contracts the API counted but didn't send
	Contracts []Contract `json:"contracts"`
}

// Store downloads the contract list on first use and keeps a copy on disk. The
// list request is the same for everyone. Detail asks for one contract by its ID.
type Store struct {
	Dir  string // cache folder
	Base string // overridden in tests
	HTTP *http.Client
	Now  func() time.Time

	mu    sync.Mutex
	data  *Data
	retry time.Time

	detailMu sync.Mutex
	details  map[string]Detail
}

// NewStore returns a Store that caches in dir.
func NewStore(dir string) *Store {
	return &Store{Dir: dir, Base: "https://api.star-citizen.wiki/api", HTTP: &http.Client{Timeout: 30 * time.Second}, Now: time.Now}
}

func (s *Store) file() string { return filepath.Join(s.Dir, "contracts.json") }

// Get returns the data and a warning when it may be out of date.
func (s *Store) Get(ctx context.Context) (*Data, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		if b, err := os.ReadFile(s.file()); err == nil {
			var d Data
			if json.Unmarshal(b, &d) == nil && d.Format == format && len(d.Contracts) > 0 {
				s.data = &d
			}
		}
	}
	now := s.Now()
	if s.data != nil && now.Sub(s.data.At) < every {
		return s.data, "", nil
	}
	if !now.Before(s.retry) {
		d, err := s.download(ctx)
		if err == nil {
			d.At, s.data = now, d
			// A failed save only costs a download next time.
			_ = gamedata.SaveJSON(s.file(), d)
			return d, "", nil
		}
		if s.data == nil {
			return nil, "", fmt.Errorf("could not download contracts: %w", err)
		}
		s.retry = now.Add(retryEvery)
	}
	return s.data, "Could not reach the Star Citizen Wiki for newer contracts, so these are the saved ones.", nil
}

// download reads every page in turn. The site is run by volunteers, so pages
// are never requested in parallel.
func (s *Store) download(ctx context.Context) (*Data, error) {
	d := &Data{Format: format}
	seen, total := map[string]bool{}, 0
	for page, last := 1, 1; page <= last; page++ {
		q := url.Values{"page[size]": {fmt.Sprint(pageSize)}, "page[number]": {fmt.Sprint(page)},
			// Left grouped, the API shows one version of each contract and hides
			// the pay and places of the others.
			"filter[grouped]": {"false"}}
		var body struct {
			Data []rawContract `json:"data"`
			Meta struct {
				Last  int `json:"last_page"`
				Total int `json:"total"`
			} `json:"meta"`
		}
		if err := s.get(ctx, "missions?"+q.Encode(), &body); err != nil {
			return nil, err
		}
		if last, total = body.Meta.Last, body.Meta.Total; last > maxPages {
			return nil, fmt.Errorf("the contract list has %d pages, far more than expected", last)
		}
		for _, r := range body.Data {
			if d.Version == "" {
				d.Version = r.Version
			}
			if r.Version != d.Version {
				return nil, errors.New("the game version changed during the download; try again")
			}
			// The API's order isn't stable, so pages can overlap.
			if r.ID != "" && !seen[r.ID] {
				seen[r.ID] = true
				d.Contracts = append(d.Contracts, r.contract())
			}
		}
	}
	if len(d.Contracts) == 0 {
		return nil, errors.New("the Star Citizen Wiki sent no contracts")
	}
	if d.Missing = max(total-len(d.Contracts), 0); d.Missing > max(total/20, 1) {
		return nil, fmt.Errorf("the Star Citizen Wiki sent only %d of %d contracts", len(d.Contracts), total)
	}
	slices.SortStableFunc(d.Contracts, better)
	return d, nil
}

func (s *Store) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+"/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "versebridge")
	req.Header.Set("Accept", "application/json")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		return errors.New("the Star Citizen Wiki is limiting requests; try again in a few minutes")
	case res.StatusCode == http.StatusNotFound && strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain"):
		// The API answers a wrong address in JSON. Plain text means it is down,
		// and that answer can stay in the site's cache for 12 hours.
		return errors.New("the Star Citizen Wiki isn't answering for this right now, which can last up to 12 hours; try again later")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("%s sent something unexpected: %w", req.URL.Host, err)
	}
	return nil
}

type rawContract struct {
	ID         string   `json:"uuid"`
	Title      string   `json:"title"`
	Internal   string   `json:"debug_name"`
	Giver      string   `json:"mission_giver"`
	Faction    *named   `json:"faction"`
	Type       string   `json:"reward_scope"`
	Systems    []string `json:"star_systems"`
	Illegal    bool     `json:"illegal"`
	Released   bool     `json:"released"`
	Combat     bool     `json:"has_combat"`
	EnemiesMin int      `json:"enemy_count_min"`
	EnemiesMax int      `json:"enemy_count_max"`
	PayMin     int      `json:"reward_min"`
	PayMax     int      `json:"reward_max"`
	Currency   string   `json:"reward_currency"`
	Cost       int      `json:"cost"`
	Standing   *struct {
		Name       string `json:"name"`
		Reputation *int   `json:"min_reputation"`
	} `json:"min_standing"`
	Once       bool    `json:"once_only"`
	Shareable  bool    `json:"shareable"`
	Blueprints []named `json:"blueprints"`
	Cargo      []named `json:"hauling_summary"`
	Version    string  `json:"version"`
}

type named struct {
	Name string `json:"name"`
}

func (r rawContract) contract() Contract {
	c := Contract{ID: r.ID, Title: title(r.Title, r.Internal), Internal: r.Internal, Giver: clean(r.Giver), Type: r.Type, Systems: r.Systems,
		Illegal: r.Illegal, Unreleased: !r.Released || placeholder(r.Title), PvP: strings.Contains(strings.ToLower(r.Internal), "pvp"),
		EnemiesMin: r.EnemiesMin, EnemiesMax: r.EnemiesMax, Cost: r.Cost, Once: r.Once, Shareable: r.Shareable,
		Blueprints: names(r.Blueprints), Cargo: names(r.Cargo)}
	if c.Giver == "" && r.Faction != nil {
		c.Giver = clean(r.Faction.Name)
	}
	if len(c.Systems) == 0 {
		c.Systems = systemsIn(r.Internal)
		c.Guessed = len(c.Systems) > 0
	}
	// A single figure arrives as either end, with 0 for the other.
	if top := max(r.PayMin, r.PayMax); top > 0 {
		c.PayMin, c.PayMax = r.PayMin, top
		if c.PayMin <= 0 {
			c.PayMin = top
		}
		if r.Currency != "UEC" {
			c.Currency = r.Currency
		}
	}
	if r.Standing != nil {
		c.Rank, c.Reputation = clean(r.Standing.Name), r.Standing.Reputation
	}
	c.Fighting = fighting(r)
	return c
}

// fighting reads more than has_combat, because the source leaves that false for
// many contracts that are plainly about killing something.
func fighting(r rawContract) string {
	if r.Combat || r.EnemiesMax > 0 {
		return FightingYes
	}
	if slices.Contains([]string{"Assassination", "Bounty Hunter", "Security"}, r.Type) {
		return FightingLikely
	}
	n := strings.ToLower(r.Internal)
	for _, w := range []string{"pvp", "eliminate", "elimall", "kill", "bounty", "assassin", "ambush", "attack", "hostile", "combatassist", "defend", "destroy", "heist", "escort"} {
		if strings.Contains(n, w) {
			return FightingLikely
		}
	}
	return FightingNone
}

func systemsIn(internal string) []string {
	n := strings.ToLower(internal)
	var out []string
	for _, s := range []struct {
		name  string
		words []string
	}{{"Nyx", []string{"nyx", "delamar", "levski"}}, {"Pyro", []string{"pyro"}}, {"Stanton", []string{"stanton"}}} {
		if slices.ContainsFunc(s.words, func(w string) bool { return strings.Contains(n, w) }) {
			out = append(out, s.name)
		}
	}
	return out
}

// placeholder reports text that CIG hasn't filled in.
func placeholder(s string) bool { return strings.Contains(s, "<=") || strings.Contains(s, "[PH]") }

// clean drops names that are really unfilled placeholders.
func clean(s string) string {
	s = strings.TrimSpace(s)
	if placeholder(s) || strings.HasPrefix(s, "~") || s == "N/A" || s == "SENDER NOT FOUND" {
		return ""
	}
	return s
}

func names(in []named) (out []string) {
	for _, n := range in {
		if v := clean(n.Name); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// title falls back to the internal name when the game fills in the whole title
// later, as in "[Contractor|BountyTitle]".
func title(t, internal string) string {
	t = strings.TrimSpace(t)
	if placeholder(t) || t == "" || (strings.HasPrefix(t, "[") && strings.Index(t, "]") == len(t)-1) {
		return "Untitled (" + internal + ")"
	}
	return t
}
