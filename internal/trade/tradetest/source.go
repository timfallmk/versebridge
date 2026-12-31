// Package tradetest serves made-up UEX answers for tests.
package tradetest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/trade"
)

// Now is the time in every test.
var Now = time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)

// Source is a fake UEX.
type Source struct {
	Down     atomic.Bool
	Limited  atomic.Bool
	Requests atomic.Int32
	url      string
}

const commodities = `[
 {"id":1,"name":"Testium","code":"TEST","kind":"Metal","is_illegal":0},
 {"id":2,"name":"Contraband","code":"CONT","kind":"Vice","is_illegal":1,"is_explosive":1},
 {"id":3,"name":"Boxed Goods","code":"BOXG","kind":"Food","is_illegal":0},
 {"id":4,"name":"Glut","code":"GLUT","kind":"Metal","is_illegal":0}]`

const terminals = `[
 {"id":1,"id_star_system":68,"id_orbit":10,"name":"TDD - Area 18","nickname":"TDD Area 18","code":"TDA18","displayname":"Area 18","star_system_name":"Stanton","planet_name":"ArcCorp","orbit_name":"ArcCorp","moon_name":null,"is_available_live":1,"is_visible":1,"max_container_size":32,"has_loading_dock":1},
 {"id":2,"id_star_system":68,"id_orbit":20,"name":"Mine","nickname":"Mine","code":"MINE","displayname":"Mine","star_system_name":"Stanton","planet_name":"Hurston","orbit_name":"Hurston","moon_name":"Aberdeen","is_available_live":1,"is_visible":1,"max_container_size":8},
 {"id":3,"id_star_system":64,"id_orbit":30,"name":"Outpost","nickname":"Outpost","code":"OUTP","displayname":"Outpost near Stanton Gateway","star_system_name":"Pyro","planet_name":"Bloom","orbit_name":"Bloom","is_available_live":1,"is_visible":1},
 {"id":4,"id_star_system":68,"id_orbit":20,"name":"Closed","nickname":"Closed","code":"CLSD","displayname":"Closed","star_system_name":"Stanton","is_available_live":0,"is_visible":1}]`

func prices() string {
	at := func(days int) int64 { return Now.AddDate(0, 0, -days).Unix() }
	return fmt.Sprintf(`[
 {"id_commodity":1,"id_terminal":2,"price_buy":100,"price_sell":0,"scu_buy":500,"status_buy":7,"container_sizes":"1,2,4,8","date_modified":%[1]d},
 {"id_commodity":1,"id_terminal":1,"price_buy":0,"price_sell":150,"scu_sell":420,"scu_sell_stock":120,"status_sell":2,"container_sizes":"1,2,4,8,16","date_modified":%[1]d},
 {"id_commodity":1,"id_terminal":3,"price_buy":0,"price_sell":"200","scu_sell":0,"status_sell":1,"container_sizes":"1,2","date_modified":%[2]d},
 {"id_commodity":1,"id_terminal":4,"price_buy":0,"price_sell":9999,"scu_sell":0,"container_sizes":"1","date_modified":%[1]d},
 {"id_commodity":2,"id_terminal":3,"price_buy":10,"price_sell":0,"scu_buy":50,"container_sizes":"1","date_modified":%[1]d},
 {"id_commodity":2,"id_terminal":1,"price_buy":0,"price_sell":1000,"scu_sell":0,"container_sizes":null,"date_modified":%[1]d},
 {"id_commodity":4,"id_terminal":2,"price_buy":10,"price_sell":0,"scu_buy":50,"container_sizes":"1","date_modified":%[1]d},
 {"id_commodity":4,"id_terminal":1,"price_buy":0,"price_sell":900,"scu_sell":70,"scu_sell_stock":70,"status_sell":7,"container_sizes":"1","date_modified":%[1]d},
 {"id_commodity":3,"id_terminal":1,"price_buy":10,"price_sell":0,"scu_buy":100,"container_sizes":"8,16","date_modified":%[1]d},
 {"id_commodity":3,"id_terminal":2,"price_buy":0,"price_sell":20,"scu_sell":0,"container_sizes":"1,2,4,8","date_modified":%[1]d},
 {"id_commodity":3,"id_terminal":3,"price_buy":0,"price_sell":30,"scu_sell":0,"container_sizes":"1,2","date_modified":%[1]d}]`, at(1), at(30))
}

// New starts the source.
func New(t *testing.T) *Source {
	s := &Source{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Requests.Add(1)
		var data string
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "commodities":
			data = commodities
		case "terminals":
			data = terminals
		case "commodities_prices_all":
			data = prices()
		case "refineries_yields":
			data = fmt.Sprintf(`[
 {"id_terminal":90,"terminal_name":"Refinery One","space_station_name":"ARC-L1","city_name":null,"orbit_name":"ArcCorp Lagrange Point 1","star_system_name":"Stanton","commodity_name":"Testite (Ore)","value":4,"date_modified":%[1]d},
 {"id_terminal":90,"terminal_name":"Refinery One","space_station_name":"ARC-L1","city_name":null,"orbit_name":"ArcCorp Lagrange Point 1","star_system_name":"Stanton","commodity_name":"Slush (Raw)","value":-2,"date_modified":%[2]d},
 {"id_terminal":91,"terminal_name":"Refinery Two","space_station_name":"Stanton Gateway","city_name":null,"orbit_name":"Stanton Gateway","star_system_name":"Pyro","commodity_name":"Testite (Ore)","value":"9","date_modified":%[2]d}]`, Now.AddDate(0, 0, -1).Unix(), Now.AddDate(0, 0, -30).Unix())
		case "refineries_methods":
			data = `[{"name":"Quick","rating_yield":1,"rating_cost":3,"rating_speed":3},{"name":"Careful","rating_yield":3,"rating_cost":1,"rating_speed":1}]`
		case "orbits_distances":
			data = `[{"id_orbit_origin":10,"id_orbit_destination":20,"distance":"25"},{"id_orbit_origin":20,"id_orbit_destination":20,"distance":null}]`
		}
		switch {
		case s.Down.Load():
			http.Error(w, "down", http.StatusBadGateway)
		case s.Limited.Load():
			fmt.Fprint(w, `{"status":"requests_limit_reached","data":null}`)
		case data == "":
			http.NotFound(w, r)
		default:
			fmt.Fprintf(w, `{"status":"ok","data":%s}`, data)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// Store returns a Store that reads from the source and caches in dir.
func (s *Source) Store(dir string) *trade.Store {
	st := trade.NewStore(dir)
	st.Base, st.Now = s.url, func() time.Time { return Now }
	return st
}
