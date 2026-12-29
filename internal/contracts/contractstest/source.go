// Package contractstest serves made-up Star Citizen Wiki answers for tests.
package contractstest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/contracts"
)

// Now is the time in every test.
var Now = time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)

// Source is a fake Star Citizen Wiki API.
type Source struct {
	Down     atomic.Bool
	Limited  atomic.Bool
	Short    atomic.Bool // leaves out most of the list
	Requests atomic.Int32
	url      string
}

// The second page repeats a contract from the first, as the real API can.
var pages = []string{`
 {"uuid":"a1","title":"Big Haul","debug_name":"Haul_Stanton_Big","mission_giver":"Testalex","reward_scope":"Hauling","star_systems":["Stanton"],"released":true,"has_combat":false,"reward_min":90000,"reward_max":0,"reward_currency":"UEC","min_standing":{"name":"Senior","min_reputation":500},"hauling_summary":[{"name":"Testium"}],"version":"5.0"},
 {"uuid":"a2","title":"Big Haul","debug_name":"Haul_Interstellar","mission_giver":"Testalex","reward_scope":"Hauling","star_systems":["Pyro","Stanton"],"released":true,"has_combat":false,"reward_min":120000,"reward_max":0,"reward_currency":"UEC","min_standing":null,"version":"5.0"},
 {"uuid":"a3","title":"Mine Ore","debug_name":"Mine_Nyx_Small","mission_giver":"<= UNINITIALIZED =>","faction":{"name":"Testbin"},"reward_scope":"Mining","star_systems":["Nyx"],"released":true,"has_combat":false,"reward_min":null,"reward_max":null,"reward_currency":null,"min_standing":{"name":"<= PLACEHOLDER =>","min_reputation":0},"blueprints":[{"name":"Test Laser"}],"version":"5.0"}`, `
 {"uuid":"a3","title":"Mine Ore","debug_name":"Mine_Nyx_Small","reward_scope":"Mining","star_systems":["Nyx"],"released":true,"version":"5.0"},
 {"uuid":"a4","title":"[Contractor|BountyTitle]","debug_name":"PU_PvP_Bounty_Pyro","mission_giver":"~mission(Owner)","reward_scope":"Bounty Hunter","star_systems":[],"released":true,"has_combat":false,"reward_min":0,"reward_max":30000,"reward_currency":"UEC","version":"5.0"},
 {"uuid":"a5","title":"Steal It","debug_name":"Data_Heist","mission_giver":"Bad Co","reward_scope":"Other","star_systems":[],"illegal":true,"released":true,"has_combat":false,"reward_min":0,"reward_max":0,"reward_currency":"UEC","version":"5.0"},
 {"uuid":"a6","title":"Prison Work","debug_name":"Prison","mission_giver":"Jail","reward_scope":"Other","star_systems":["Stanton"],"released":true,"reward_min":700,"reward_max":0,"reward_currency":"MER","version":"5.0"},
 {"uuid":"a7","title":"Secret","debug_name":"Secret_Nyx","mission_giver":"Testalex","reward_scope":"Other","star_systems":["Nyx"],"released":false,"reward_min":999999,"reward_currency":"UEC","version":"5.0"}`}

const total = 8 // one more than is ever sent

var details = map[string]string{
	"a2": `{"description":"[Contractor|Haul]","description_variants":["Hello,<br />\nTake <span class=\"x\">[Item]</span> &amp; go."],"mission_tokens":{"Location|Address":["Area18","<= PLACEHOLDER =>"],"Contractor":["Testalex"]},
	 "starmap_locations":[{"purpose":"availability","locations":[{"name":"Stanton"}]}],"deadline":{"completion_time_minutes":60},
	 "hauling_orders":[{"name":"Testium","items":[],"min_scu":10,"max_scu":96,"max_container_size":32}],"blueprints":null,"combat":null,
	 "reputation_gained":[{"faction":"Testalex","scope":"Hauling","amount":50},{"faction":"Testalex","scope":"Hauling","amount":0}],
	 "prerequisite_groups":[{"missions":[{"title":"Intro Haul"}]}],"max_crime_stat":2,"web_url":"https://example.test/big-haul"}`,
	"a4": `{"description":"Fight.","mission_tokens":[],"combat":{"summary":{"by_group":[{"group_name":"Wave1","min":1,"max":3}]},"aggregated_spawns":[{"group_name":"Wave1","ships":[{"name":"Testworks Rover"}]}]},
	 "blueprints":[{"drop_chance_percent":50,"items":[{"name":"Test Laser"}]}],"reward_items":[{"name":"Scrip","amount":2}]}`,
}

// New starts the source.
func New(t *testing.T) *Source {
	s := &Source{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Requests.Add(1)
		id, one := strings.CutPrefix(r.URL.Path, "/missions/")
		switch {
		case s.Down.Load():
			http.Error(w, "404 page not found", http.StatusNotFound)
		case s.Limited.Load():
			http.Error(w, "slow down", http.StatusTooManyRequests)
		case one && details[id] != "":
			fmt.Fprintf(w, `{"data":%s}`, details[id])
		case r.URL.Path == "/missions" && r.URL.Query().Get("filter[grouped]") == "false":
			page, last, count := pages[0], len(pages), total
			if r.URL.Query().Get("page[number]") == "2" {
				page = pages[1]
			}
			if s.Short.Load() {
				count = 1000
			}
			fmt.Fprintf(w, `{"data":[%s],"meta":{"last_page":%d,"total":%d}}`, page, last, count)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// Store returns a Store that reads from the source and caches in dir.
func (s *Source) Store(dir string) *contracts.Store {
	st := contracts.NewStore(dir)
	st.Base, st.Now = s.url, func() time.Time { return Now }
	return st
}
