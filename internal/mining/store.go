// Package mining reads where each ore is found, and what the rocks hold, from
// the Star Citizen Wiki API, a community extract of the game files.
package mining

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	// Rocks change only with the game, so once a day it is enough to ask which
	// version is live, and download again only when that changes.
	every      = 24 * time.Hour
	retryEvery = 5 * time.Minute
	maxOres    = 200
	// The site has short outages, and its cache can keep one ore's error for
	// about a day. That many ores can be missing before the download is no use.
	maxMissing = 3
)

// Source names where the data comes from. The API asks for this credit.
const Source = "Star Citizen Wiki API (api.star-citizen.wiki), from the game files"

// Ways to mine.
const (
	Ship = "ship"
	ROC  = "roc"
	Hand = "hand"
)

// Methods lists the ways to mine.
var Methods = []string{Ship, ROC, Hand}

var (
	byGroup  = map[string]string{"SpaceShip_Mineables": Ship, "GroundVehicle_Mineables": ROC, "FPS_Mineables": Hand}
	byMethod = map[string]string{"Ship": Ship, "Ground Vehicle": ROC, "FPS": Hand}
)

// Ore is something that can be mined.
type Ore struct {
	Name        string   `json:"name"`
	SoldAs      string   `json:"sold_as"` // its refined form, or itself for gems
	Refines     bool     `json:"refines,omitempty"`
	Tier        string   `json:"tier,omitempty"`
	Methods     []string `json:"methods"`
	Instability float64  `json:"instability"`
	Resistance  float64  `json:"resistance"`
}

// Place is somewhere a deposit is found.
type Place struct {
	Name string `json:"name"`
	Near string `json:"near,omitempty"`
}

// Content is how much of a rock is one ore, in percent.
type Content struct {
	Ore string  `json:"ore"`
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Rock is one kind of rock. Share is the percent of a deposit's rocks that are this kind.
type Rock struct {
	Name  string    `json:"name"`
	Share float64   `json:"share"`
	Ores  []Content `json:"ores"`
}

// Deposit is one mix of rocks. The game uses the same mix in many places.
type Deposit struct {
	ID     string  `json:"id"` // the internal name of the first place's mix
	System string  `json:"system"`
	Method string  `json:"method"`
	Places []Place `json:"places"`
	Rocks  []Rock  `json:"rocks"`
}

// Data is one consistent copy of the mining data.
type Data struct {
	Format   int       `json:"format"`
	Version  string    `json:"version"`
	At       time.Time `json:"at"`
	Checked  time.Time `json:"checked"`
	Missing  []string  `json:"missing,omitempty"` // ores that could not be downloaded
	Ores     []Ore     `json:"ores"`
	Deposits []Deposit `json:"deposits"`
}

// Store downloads the mining data on first use and keeps a copy on disk.
// Requests are the same for everyone: nothing about the player is sent.
type Store struct {
	Dir  string // cache folder
	Base string // overridden in tests
	HTTP *http.Client
	Now  func() time.Time

	mu    sync.Mutex
	data  *Data
	retry time.Time
}

// NewStore returns a Store that caches in dir.
func NewStore(dir string) *Store {
	return &Store{Dir: dir, Base: "https://api.star-citizen.wiki/api", HTTP: &http.Client{Timeout: 30 * time.Second}, Now: time.Now}
}

func (s *Store) file() string { return filepath.Join(s.Dir, "mining.json") }

// Get returns the data and a warning when it may be out of date.
func (s *Store) Get(ctx context.Context) (*Data, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		if b, err := os.ReadFile(s.file()); err == nil {
			var d Data
			if json.Unmarshal(b, &d) == nil && d.Format == format && len(d.Deposits) > 0 {
				s.data = &d
			}
		}
	}
	now := s.Now()
	if s.data != nil && now.Sub(s.data.Checked) < every {
		return s.data, "", nil
	}
	if !now.Before(s.retry) {
		d, err := s.refresh(ctx, now)
		if err == nil {
			s.data = d
			// A failed save only costs a download next time.
			_ = gamedata.SaveJSON(s.file(), d)
			return d, "", nil
		}
		if s.data == nil {
			return nil, "", fmt.Errorf("could not download mining data: %w", err)
		}
		s.retry = now.Add(retryEvery)
	}
	return s.data, "Could not reach the Star Citizen Wiki to check for newer mining data, so this is the saved copy.", nil
}

func (s *Store) refresh(ctx context.Context, now time.Time) (*Data, error) {
	version, err := s.version(ctx)
	if err != nil {
		return nil, err
	}
	if s.data != nil && s.data.Version == version && len(s.data.Missing) == 0 {
		d := *s.data
		d.Checked = now
		return &d, nil
	}
	d, err := s.download(ctx, version)
	if err != nil {
		return nil, err
	}
	// The ores are read one by one, so make sure they all came from one version.
	if after, err := s.version(ctx); err != nil {
		return nil, err
	} else if after != version {
		return nil, errors.New("the game version changed during the download; try again")
	}
	d.At, d.Checked = now, now
	return d, nil
}

func (s *Store) version(ctx context.Context) (string, error) {
	var live struct {
		Code string `json:"code"`
	}
	if err := s.get(ctx, "game-versions/default", nil, &live); err != nil {
		return "", err
	}
	if live.Code == "" {
		return "", errors.New("the Star Citizen Wiki did not name a game version")
	}
	return live.Code, nil
}

// download reads each ore in turn. The site is run by volunteers, so ores are
// never requested in parallel.
func (s *Store) download(ctx context.Context, version string) (*Data, error) {
	var list []rawOre
	if err := s.get(ctx, "commodities", url.Values{"filter[mineable]": {"true"}, "page[size]": {fmt.Sprint(maxOres)}}, &list); err != nil {
		return nil, err
	}
	if len(list) >= maxOres {
		return nil, errors.New("the ore list is far longer than expected")
	}
	d := &Data{Format: format, Version: version}
	b := builder{at: map[string]*Deposit{}}
	for _, item := range list {
		// The list also holds plants and ores that can't be found anywhere yet.
		if len(item.methods()) == 0 || item.Slug == "" {
			continue
		}
		var r rawOre
		if err := s.get(ctx, "commodities/"+url.PathEscape(item.Slug), nil, &r); err != nil {
			if d.Missing = append(d.Missing, item.Name); len(d.Missing) > maxMissing || ctx.Err() != nil {
				return nil, fmt.Errorf("%s: %w", strings.Join(d.Missing, ", "), err)
			}
			continue
		}
		o := Ore{Name: r.Name, SoldAs: r.Name, Tier: r.Tier, Methods: r.methods(), Instability: r.Instability, Resistance: r.Resistance}
		if r.Refined != nil && r.Refined.Name != "" {
			o.SoldAs, o.Refines = r.Refined.Name, true
		}
		d.Ores = append(d.Ores, o)
		b.add(r)
	}
	if d.Deposits = b.deposits(); len(d.Deposits) == 0 {
		return nil, errors.New("the Star Citizen Wiki sent no mining locations")
	}
	slices.SortFunc(d.Ores, func(a, b Ore) int { return strings.Compare(a.Name, b.Name) })
	return d, nil
}

func (s *Store) get(ctx context.Context, path string, q url.Values, out any) error {
	u := s.Base + "/" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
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
	case res.StatusCode == http.StatusNotFound && !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json"):
		// The API itself answers a wrong address in JSON. Plain text comes from
		// the server in front of it, and means an outage. That answer can stay in
		// the site's cache for about a day.
		return errors.New("the Star Citizen Wiki isn't answering for this right now, which can last about a day; try again later")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	body := struct {
		Data any `json:"data"`
	}{out}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return fmt.Errorf("%s sent something unexpected: %w", req.URL.Host, err)
	}
	return nil
}

type rawOre struct {
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Tier    string `json:"tier"`
	Refined *struct {
		Name string `json:"name"`
	} `json:"refined_version"`
	Instability float64       `json:"instability"`
	Resistance  float64       `json:"resistance"`
	Methods     []string      `json:"methods"`
	Locations   []rawLocation `json:"locations"`
}

func (r rawOre) methods() (out []string) {
	for _, m := range r.Methods {
		if v := byMethod[m]; v != "" {
			out = append(out, v)
		}
	}
	return out
}

type rawLocation struct {
	Name      string `json:"name"`
	System    string `json:"system"`
	Parent    string `json:"parent_name"`
	Resources []struct {
		Key       string   `json:"key"`
		Label     string   `json:"label"`
		Group     string   `json:"group_name"`
		Providers []string `json:"provider_names"`
		Materials []struct {
			Name  string  `json:"name"`
			Min   float64 `json:"min_percentage"`
			Max   float64 `json:"max_percentage"`
			Share float64 `json:"relative_probability_percent"`
		} `json:"materials"`
	} `json:"resources"`
}

// builder turns the source's ore-by-ore lists into deposits.
type builder struct {
	at   map[string]*Deposit
	seen map[string]bool
}

func (b *builder) add(r rawOre) {
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	for _, l := range r.Locations {
		system := strings.TrimSuffix(l.System, " System")
		for _, res := range l.Resources {
			method := byGroup[res.Group]
			if method == "" || len(res.Materials) == 0 {
				continue
			}
			for _, provider := range res.Providers {
				id := system + "/" + method + "/" + provider
				dep := b.at[id]
				if dep == nil {
					dep = &Deposit{ID: provider, System: system, Method: method}
					b.at[id] = dep
				}
				if p := place(l, system, provider); !slices.Contains(dep.Places, p) {
					dep.Places = append(dep.Places, p)
				}
				// Each rock is listed again under every ore it holds and every place.
				if b.seen[id+"/"+res.Key] {
					continue
				}
				b.seen[id+"/"+res.Key] = true
				rock := Rock{Name: res.Label, Share: res.Materials[0].Share}
				for _, m := range res.Materials {
					// An ore appears twice when part of the rock is of higher quality.
					i := slices.IndexFunc(rock.Ores, func(c Content) bool { return c.Ore == m.Name })
					if i < 0 {
						rock.Ores = append(rock.Ores, Content{Ore: m.Name})
						i = len(rock.Ores) - 1
					}
					rock.Ores[i].Min += m.Min
					rock.Ores[i].Max = min(rock.Ores[i].Max+m.Max, 100)
				}
				dep.Rocks = append(dep.Rocks, rock)
			}
		}
	}
}

// place names where a deposit is. The source files the Aaron Halo under the
// star and 50 mining bases, and a moon's ring under the moon.
func place(l rawLocation, system, provider string) Place {
	switch {
	case strings.HasSuffix(provider, "_AaronHalo"):
		return Place{"Aaron Halo", system}
	case strings.HasSuffix(provider, "_Belt"):
		return Place{l.Name + " asteroid belt", l.Name}
	}
	return Place{l.Name, l.Parent}
}

func (b *builder) deposits() []Deposit {
	var out []Deposit
	same := map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(b.at)) {
		d := b.at[id]
		slices.SortFunc(d.Rocks, func(a, b Rock) int {
			return cmp.Or(cmp.Compare(b.Share, a.Share), strings.Compare(a.Name, b.Name))
		})
		// Many places have a mix of their own that is the same as another's.
		mix := fmt.Sprint(d.System, d.Method, d.Rocks)
		if i, ok := same[mix]; ok {
			for _, p := range d.Places {
				if !slices.Contains(out[i].Places, p) {
					out[i].Places = append(out[i].Places, p)
				}
			}
			continue
		}
		same[mix] = len(out)
		out = append(out, *d)
	}
	for _, d := range out {
		slices.SortFunc(d.Places, func(a, b Place) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Near, b.Near))
		})
	}
	return out
}
