// Package miningtest serves made-up Star Citizen Wiki ore answers for tests.
package miningtest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/mining"
)

// Now is the time in every test.
var Now = time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)

// Source is a fake Star Citizen Wiki API.
type Source struct {
	Down     atomic.Bool
	NoSlush  atomic.Bool // one ore can't be downloaded
	Moved    atomic.Bool // the API no longer knows the addresses
	Patched  atomic.Bool // a newer game version is live
	Changing atomic.Bool // the version is different every time it is asked for
	Requests atomic.Int32
	url      string
}

const list = `[
 {"name":"Testite (Ore)","slug":"testite-ore","methods":["Ship"]},
 {"name":"Raw Slush","slug":"raw-slush","methods":["Ship"]},
 {"name":"Gemstone","slug":"gemstone","methods":["FPS"]},
 {"name":"Test Fungus","slug":"test-fungus","methods":["Harvestable"]},
 {"name":"Unfound Ore","slug":"unfound-ore","methods":[]}]`

func location(name, parent, system string, resources ...string) string {
	return fmt.Sprintf(`{"name":%q,"parent_name":%q,"system":"%s System","resources":[%s]}`, name, parent, system, strings.Join(resources, ","))
}

func rock(label, group, provider, materials string) string {
	return fmt.Sprintf(`{"key":"Rock_%s","label":%[1]q,"group_name":%[2]q,"provider_names":[%[3]q],"materials":[%[4]s]}`, label, group, provider, materials)
}

func material(name string, low, high, share float64) string {
	return fmt.Sprintf(`{"name":%q,"min_percentage":%g,"max_percentage":%g,"relative_probability_percent":%g}`, name, low, high, share)
}

// The rich rock holds Testite twice, at two qualities, and a little Slush.
func rich(provider string, share float64) string {
	return rock("Rich", "SpaceShip_Mineables", provider, material("Testite (Ore)", 20, 60, share)+","+material("Testite (Ore)", 5, 15, share)+","+material("Raw Slush", 0, 10, share))
}

func icy(provider string, share float64) string {
	return rock("Icy", "SpaceShip_Mineables", provider, material("Raw Slush", 40, 60, share))
}

var ores = map[string]string{
	"testite-ore": fmt.Sprintf(`{"name":"Testite (Ore)","slug":"testite-ore","tier":"rare","instability":700,"resistance":0.5,"methods":["Ship"],"refined_version":{"name":"Testium"},"locations":[%s]}`, strings.Join([]string{
		location("Stanton", "", "Stanton", rich("HPP_AaronHalo", 40)),
		location("Mining Base #1", "Stanton", "Stanton", rich("HPP_AaronHalo", 40)),
		location("Moon A", "Planet", "Stanton", rich("HPP_MoonA", 10), rich("HPP_MoonA_Belt", 10)),
		location("Moon B", "Planet", "Stanton", rich("HPP_MoonB", 10)),
		location("Stanton Gateway Rocks", "Pyro", "Pyro", rich("HPP_Pyro", 100)),
	}, ",")),
	"raw-slush": fmt.Sprintf(`{"name":"Raw Slush","slug":"raw-slush","tier":"common","instability":null,"resistance":-0.5,"methods":["Ship"],"refined_version":{"name":"Slush"},"locations":[%s]}`, strings.Join([]string{
		location("Stanton", "", "Stanton", rich("HPP_AaronHalo", 40), icy("HPP_AaronHalo", 60)),
		location("Moon A", "Planet", "Stanton", icy("HPP_MoonA", 90), icy("HPP_MoonA_Belt", 90)),
		location("Moon B", "Planet", "Stanton", icy("HPP_MoonB", 90)),
	}, ",")),
	"gemstone": fmt.Sprintf(`{"name":"Gemstone","slug":"gemstone","instability":0,"resistance":0,"methods":["FPS"],"refined_version":null,"locations":[%s]}`,
		location("Cave", "Moon A", "Stanton", rock("Gem", "FPS_Mineables", "HPP_Cave", material("Gemstone", 50, 100, 100)))),
}

// New starts the source.
func New(t *testing.T) *Source {
	s := &Source{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := s.Requests.Add(1)
		slug := strings.TrimPrefix(r.URL.Path, "/commodities/")
		version := "5.0"
		if s.Patched.Load() {
			version = "5.1"
		}
		if s.Changing.Load() {
			version = fmt.Sprint(n)
		}
		switch {
		case s.Moved.Load():
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"not found"}`)
		case s.Down.Load(), slug == "raw-slush" && s.NoSlush.Load():
			http.Error(w, "404 page not found", http.StatusNotFound)
		case r.URL.Path == "/game-versions/default":
			fmt.Fprintf(w, `{"data":{"code":%q}}`, version)
		case r.URL.Path == "/commodities" && r.URL.Query().Get("filter[mineable]") == "true":
			fmt.Fprintf(w, `{"data":%s}`, list)
		case ores[slug] != "":
			fmt.Fprintf(w, `{"data":%s}`, ores[slug])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// Store returns a Store that reads from the source and caches in dir.
func (s *Source) Store(dir string) *mining.Store {
	st := mining.NewStore(dir)
	st.Base, st.Now = s.url, func() time.Time { return Now }
	return st
}
