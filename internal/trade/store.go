// Package trade reads commodity prices from UEX, a community price database,
// and works out trade runs from them.
package trade

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

const (
	// format changes whenever the cached shape does, so an old cache is rebuilt.
	format = 1
	// UEX lets prices be cached for 30 minutes and terminals for 12 hours.
	pricesEvery = 30 * time.Minute
	placesEvery = 12 * time.Hour
	retryEvery  = 5 * time.Minute
)

// Source names where the prices come from, for attribution.
const Source = "UEX (uexcorp.space), prices reported by players"

// Commodity is something that can be traded.
type Commodity struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Kind    string   `json:"kind,omitempty"`
	Illegal bool     `json:"illegal,omitempty"`
	Hazards []string `json:"hazards,omitempty"`
}

// Terminal is a place that trades commodities.
type Terminal struct {
	ID          int    `json:"id"`
	Orbit       int    `json:"orbit"`
	Name        string `json:"name"`
	Short       string `json:"short"`
	Code        string `json:"code"`
	Place       string `json:"place,omitempty"`
	System      string `json:"system"`
	Planet      string `json:"planet,omitempty"`
	Moon        string `json:"moon,omitempty"`
	Near        string `json:"near,omitempty"`
	MaxBox      int    `json:"max_box,omitempty"`
	AutoLoad    bool   `json:"auto_load,omitempty"`
	LoadingDock bool   `json:"loading_dock,omitempty"`
	DockingPort bool   `json:"docking_port,omitempty"`
}

// Price is the newest report for one commodity at one terminal. Buy is what the
// player pays per SCU and Sell what the player gets; 0 means not traded.
type Price struct {
	Commodity int       `json:"commodity"`
	Terminal  int       `json:"terminal"`
	Buy       float64   `json:"buy,omitempty"`
	Sell      float64   `json:"sell,omitempty"`
	Stock     int       `json:"stock,omitempty"`
	Room      *int      `json:"room,omitempty"` // how much more the terminal takes; nil means not known
	BuyLevel  int       `json:"buy_level,omitempty"`
	SellLevel int       `json:"sell_level,omitempty"`
	Boxes     []int     `json:"boxes,omitempty"`
	At        time.Time `json:"at"`
}

// Data is one consistent copy of everything used from UEX.
type Data struct {
	Format      int                `json:"format"`
	PlacesAt    time.Time          `json:"places_at"`
	PricesAt    time.Time          `json:"prices_at"`
	Commodities []Commodity        `json:"commodities"`
	Terminals   []Terminal         `json:"terminals"`
	Distances   map[string]float64 `json:"distances"`
	Prices      []Price            `json:"prices"`
}

// Store downloads from UEX on first use and keeps a copy on disk. Requests are
// the same for everyone: nothing about the player or their question is sent.
type Store struct {
	Dir  string // cache folder
	Base string // overridden in tests
	HTTP *http.Client
	Now  func() time.Time

	mu    sync.Mutex
	data  *Data
	retry time.Time

	refiningMu    sync.Mutex
	refining      *Refining
	refiningRetry time.Time
}

// NewStore returns a Store that caches in dir.
func NewStore(dir string) *Store {
	return &Store{Dir: dir, Base: "https://api.uexcorp.uk/2.0", HTTP: &http.Client{Timeout: time.Minute}, Now: time.Now}
}

func (s *Store) file() string { return filepath.Join(s.Dir, "trade.json") }

// Get returns the data and a warning when it may be out of date.
func (s *Store) Get(ctx context.Context) (*Data, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		if b, err := os.ReadFile(s.file()); err == nil {
			var d Data
			if json.Unmarshal(b, &d) == nil && d.Format == format && len(d.Prices) > 0 {
				s.data = &d
			}
		}
	}
	now := s.Now()
	stale := s.data == nil || now.Sub(s.data.PricesAt) >= pricesEvery
	if stale && !now.Before(s.retry) {
		if err := s.refresh(ctx, now); err != nil {
			if s.data == nil {
				return nil, "", fmt.Errorf("could not download prices from UEX: %w", err)
			}
			s.retry = now.Add(retryEvery)
		} else {
			stale = false
		}
	}
	if stale {
		return s.data, "Could not reach UEX for newer prices, so these are the saved ones.", nil
	}
	return s.data, "", nil
}

func (s *Store) refresh(ctx context.Context, now time.Time) error {
	d := &Data{Format: format}
	if s.data != nil {
		*d = *s.data
	}
	if d.PlacesAt.IsZero() || now.Sub(d.PlacesAt) >= placesEvery {
		if err := s.places(ctx, d); err != nil {
			return err
		}
		d.PlacesAt = now
	}
	var raw []rawPrice
	if err := s.get(ctx, "commodities_prices_all", &raw); err != nil {
		return err
	}
	if d.Prices = prices(raw, d); len(d.Prices) == 0 {
		return errors.New("UEX sent no usable prices")
	}
	d.PricesAt = now
	s.data = d
	// A failed save only costs a download next time.
	_ = gamedata.SaveJSON(s.file(), d)
	return nil
}

func (s *Store) places(ctx context.Context, d *Data) error {
	var cs []rawCommodity
	var ts []rawTerminal
	var wg sync.WaitGroup
	var errC, errT error
	wg.Go(func() { errC = s.get(ctx, "commodities", &cs) })
	wg.Go(func() { errT = s.get(ctx, "terminals?type=commodity", &ts) })
	wg.Wait()
	if err := cmp.Or(errC, errT); err != nil {
		return err
	}
	d.Commodities, d.Terminals, d.Distances = nil, nil, map[string]float64{}
	for _, c := range cs {
		v := Commodity{ID: int(c.ID), Name: c.Name, Code: c.Code, Kind: c.Kind, Illegal: c.Illegal != 0}
		for _, h := range []struct {
			on   num
			text string
		}{{c.Explosive, "explosive"}, {c.VolatileQT, "unstable in quantum travel"}, {c.VolatileTime, "decays over time"}} {
			if h.on != 0 {
				v.Hazards = append(v.Hazards, h.text)
			}
		}
		d.Commodities = append(d.Commodities, v)
	}
	var systems []int
	for _, t := range ts {
		if t.Live == 0 || t.Visible == 0 {
			continue
		}
		d.Terminals = append(d.Terminals, Terminal{ID: int(t.ID), Orbit: int(t.Orbit), Name: t.Name, Short: t.Nickname, Code: t.Code, Place: t.Place,
			System: t.System, Planet: t.Planet, Moon: t.Moon, Near: t.OrbitName, MaxBox: int(t.MaxBox),
			AutoLoad: t.AutoLoad != 0, LoadingDock: t.LoadingDock != 0, DockingPort: t.DockingPort != 0})
		if !slices.Contains(systems, int(t.SystemID)) {
			systems = append(systems, int(t.SystemID))
		}
	}
	distances, errs := make([][]rawDistance, len(systems)), make([]error, len(systems))
	for i, id := range systems {
		wg.Go(func() { errs[i] = s.get(ctx, "orbits_distances?id_star_system="+strconv.Itoa(id), &distances[i]) })
	}
	wg.Wait()
	if err := cmp.Or(errs...); err != nil {
		return err
	}
	for _, ds := range distances {
		for _, r := range ds {
			if r.Distance > 0 {
				d.Distances[pair(int(r.From), int(r.To))] = float64(r.Distance)
			}
		}
	}
	return nil
}

func pair(a, b int) string { return fmt.Sprintf("%d-%d", a, b) }

func prices(raw []rawPrice, d *Data) []Price {
	commodities, terminals := map[int]bool{}, map[int]bool{}
	for _, c := range d.Commodities {
		commodities[c.ID] = true
	}
	for _, t := range d.Terminals {
		terminals[t.ID] = true
	}
	var out []Price
	for _, r := range raw {
		if !commodities[int(r.Commodity)] || !terminals[int(r.Terminal)] || (r.Buy <= 0 && r.Sell <= 0) {
			continue
		}
		p := Price{Commodity: int(r.Commodity), Terminal: int(r.Terminal), Buy: float64(r.Buy), Sell: float64(r.Sell), Stock: int(r.Stock),
			BuyLevel: int(r.BuyLevel), SellLevel: int(r.SellLevel), At: time.Unix(int64(r.Modified), 0).UTC()}
		// UEX calls scu_sell demand, but in its data it is always the reported
		// inventory divided by how full the terminal says it is, so it is the
		// terminal's capacity. What it still takes is the difference.
		if r.Capacity > 0 {
			n := max(int(r.Capacity-r.Held), 0)
			p.Room = &n
		}
		for b := range strings.SplitSeq(r.Boxes, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(b)); err == nil && n > 0 {
				p.Boxes = append(p.Boxes, n)
			}
		}
		slices.Sort(p.Boxes)
		out = append(out, p)
	}
	return out
}

// num reads a number that UEX may send as a number, a string or null.
type num float64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	*n = num(f)
	return err
}

type rawCommodity struct {
	ID           num    `json:"id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Kind         string `json:"kind"`
	Illegal      num    `json:"is_illegal"`
	Explosive    num    `json:"is_explosive"`
	VolatileQT   num    `json:"is_volatile_qt"`
	VolatileTime num    `json:"is_volatile_time"`
}

type rawTerminal struct {
	ID          num    `json:"id"`
	SystemID    num    `json:"id_star_system"`
	Orbit       num    `json:"id_orbit"`
	Name        string `json:"name"`
	Nickname    string `json:"nickname"`
	Code        string `json:"code"`
	Place       string `json:"displayname"`
	System      string `json:"star_system_name"`
	Planet      string `json:"planet_name"`
	Moon        string `json:"moon_name"`
	OrbitName   string `json:"orbit_name"`
	Live        num    `json:"is_available_live"`
	Visible     num    `json:"is_visible"`
	MaxBox      num    `json:"max_container_size"`
	AutoLoad    num    `json:"is_auto_load"`
	LoadingDock num    `json:"has_loading_dock"`
	DockingPort num    `json:"has_docking_port"`
}

type rawDistance struct {
	From     num `json:"id_orbit_origin"`
	To       num `json:"id_orbit_destination"`
	Distance num `json:"distance"`
}

type rawPrice struct {
	Commodity num    `json:"id_commodity"`
	Terminal  num    `json:"id_terminal"`
	Buy       num    `json:"price_buy"`
	Sell      num    `json:"price_sell"`
	Stock     num    `json:"scu_buy"`
	Capacity  num    `json:"scu_sell"`
	Held      num    `json:"scu_sell_stock"`
	BuyLevel  num    `json:"status_buy"`
	SellLevel num    `json:"status_sell"`
	Boxes     string `json:"container_sizes"`
	Modified  num    `json:"date_modified"`
}

func (s *Store) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+"/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "versebridge")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var body struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	err = json.NewDecoder(res.Body).Decode(&body)
	switch {
	case res.StatusCode == http.StatusTooManyRequests || body.Status == "requests_limit_reached":
		return errors.New("UEX is limiting requests; try again in a few minutes")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	case err != nil:
		return fmt.Errorf("%s: %w", path, err)
	case body.Status != "ok":
		return fmt.Errorf("UEX answered %q for %s", body.Status, path)
	}
	if err := json.Unmarshal(body.Data, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
