package server_test

import (
	"encoding/json"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/contracts/contractstest"
	"github.com/timfallmk/versebridge/internal/gamedata/gamedatatest"
	"github.com/timfallmk/versebridge/internal/mining/miningtest"
	"github.com/timfallmk/versebridge/internal/mockgame"
	"github.com/timfallmk/versebridge/internal/server"
	"github.com/timfallmk/versebridge/internal/telemetry"
	"github.com/timfallmk/versebridge/internal/trade/tradetest"
)

func connect(t *testing.T, live *telemetry.Client) *mcp.ClientSession {
	t.Helper()
	a, b := mcp.NewInMemoryTransports()
	s := server.New(server.Options{Version: "test", Data: gamedatatest.New(t).Store(t.TempDir()), Trade: tradetest.New(t).Store(t.TempDir()),
		Jobs: contractstest.New(t).Store(t.TempDir()), Mining: miningtest.New(t).Store(t.TempDir()), Live: live})
	if _, err := s.Connect(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func call(t *testing.T, c *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	r, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if r.IsError {
		return r.Content[0].(*mcp.TextContent).Text, false
	}
	b, _ := json.Marshal(r.StructuredContent)
	return string(b), true
}

func liveClient(t *testing.T) *telemetry.Client {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &mockgame.Game{Passphrase: "p", Interval: 5 * time.Millisecond, Frame: mockgame.Flight}
	go g.Serve(t.Context(), l)
	c := telemetry.New(l.Addr().String(), func() (string, error) { return "p", nil })
	go c.Run(t.Context())
	for range 400 {
		if c.Status().Fresh {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("mock game never connected")
	return nil
}

func TestEveryToolIsReadOnly(t *testing.T) {
	c := connect(t, liveClient(t))
	r, err := c.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Tools) != 26 {
		t.Errorf("%d tools", len(r.Tools))
	}
	for _, tool := range r.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Description == "" {
			t.Errorf("%s must be described and marked read-only", tool.Name)
		}
	}
}

func TestLiveToolsAreHiddenWhenOff(t *testing.T) {
	c := connect(t, nil)
	r, err := c.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var live []string
	for _, tool := range r.Tools {
		if strings.HasPrefix(tool.Name, "live_") {
			live = append(live, tool.Name)
		}
	}
	if !slices.Equal(live, []string{"live_status"}) {
		t.Errorf("live tools: %v", live)
	}
	if out, _ := call(t, c, "live_status", nil); !strings.Contains(out, `"enabled":false`) || !strings.Contains(out, "versebridge setup") {
		t.Error(out)
	}
}

func TestReferenceTools(t *testing.T) {
	c := connect(t, nil)
	for _, tc := range []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"find_ships", map[string]any{"min_cargo_scu": 10, "sort_by": "pilot_dps", "limit": 1}, []string{`"total_matches":2`, "Testworks Hauler", "5.0.0-LIVE.123"}},
		{"find_ships", map[string]any{"query": "no such ship"}, []string{`"ships":[]`}},
		{"get_ship", map[string]any{"name": "hauler"}, []string{`"stock":"Alpha Cannon"`, `"location":"crew turret"`}},
		{"compare_ships", map[string]any{"names": []string{"hauler", "rover"}}, []string{"TEST_Hauler", "TEST_Rover"}},
		{"find_components", map[string]any{"fits_ship": "hauler", "type": "gun", "sort_by": "dps", "limit": 1}, []string{`"total_matches":3`, "Beta Cannon"}},
		{"get_component", map[string]any{"name": "alpha cannon"}, []string{`"stock_on":["Testworks Hauler"]`}},
		{"vehicles_that_fit", map[string]any{"name": "hauler"}, []string{"TEST_Rover", "estimate"}},
		{"find_blueprints", map[string]any{"ingredient": "hadanite"}, []string{"Alpha Cannon", "POOL_1"}},
		{"find_locations", map[string]any{"within": "stanton", "amenity": "hospital"}, []string{`"total_matches":1`, "Area18"}},
		{"data_status", nil, []string{`"ships":3`, "contract offers"}},
		{"find_commodities", map[string]any{"query": "vice"}, []string{`"name":"Contraband"`, `"illegal":true`, "explosive", "UEX"}},
		{"get_commodity", map[string]any{"name": "testium"}, []string{`"buy_total":1`, `"sell_total":1`, `"left_out_as_old":1`, `"report_age_days":1`}},
		{"get_commodity", map[string]any{"name": "TEST", "max_age_days": 60, "within": "pyro"}, []string{`"buy_at":[]`, `"price":200`}},
		{"find_terminals", map[string]any{"query": "area18", "min_container_scu": 32}, []string{`"total_matches":1`, `"loading_dock":true`, `"goods_you_can_sell":3`}},
		{"get_terminal", map[string]any{"name": "area 18"}, []string{`"commodity":"Testium"`, `"scu":300`, `"scu":0`, `"terminal_inventory":"very low"`}},
		{"find_trade_routes", map[string]any{"cargo_scu": 96, "commodity": "testium"}, []string{`"load_scu":96`, `"profit_auec":4800`, `"distance_gm":25`}},
		{"find_trade_routes", map[string]any{"ship": "hauler", "budget_auec": 1000, "sort_by": "roi"}, []string{`"routes":[{`, `"load_limited_by":`}},
		{"find_contracts", map[string]any{"systems": []string{"stanton"}, "avoid_systems": []string{"pyro"}, "min_pay_auec": 1000}, []string{`"total_matches":1`, `"pay":{"currency":"aUEC","max":90000`, "not what is on the player's contract board", "Star Citizen Wiki"}},
		{"find_contracts", map[string]any{"type": "mining"}, []string{`"giver":"Testbin"`, `"fighting":"none listed"`}},
		{"get_contract", map[string]any{"name": "big haul"}, []string{`"id":"a2"`, `"other_versions":[{"id":"a1"`, "Area18", `"max_scu":96`}},
		{"get_contract", map[string]any{"name": "Haul_Stanton_Big"}, []string{`"id":"a1"`, "Only the summary is available"}},
		{"find_mining_spots", map[string]any{"avoid_systems": []string{"pyro"}}, []string{`"total_matches":2`, `"places":[{"name":"Aaron Halo"`, `"value_score":100`, `"typical_sell_price":150`, "Star Citizen Wiki", "UEX"}},
		{"find_mining_spots", map[string]any{"method": "hand"}, []string{`"total_matches":1`, `"ore":"Gemstone"`}},
		{"get_ore", map[string]any{"name": "testium"}, []string{`"name":"Testite (Ore)"`, `"sell_total":1`, `"found_total":3`, `"refineries":[{"bonus_percent":9`}},
		{"get_ore", map[string]any{"name": "gemstone"}, []string{`"refineries":[]`, `"method":"hand"`}},
		{"find_refineries", map[string]any{"ores": []string{"testite", "slush"}, "within": "stanton"}, []string{`"total_matches":1`, `"average_bonus_percent":1`, `"report_age_days":30`, `"cost":"low","method":"Careful"`}},
	} {
		out, ok := call(t, c, tc.tool, tc.args)
		for _, w := range tc.want {
			if !ok || !strings.Contains(out, w) {
				t.Errorf("%s %v: missing %q in %s", tc.tool, tc.args, w, out)
			}
		}
	}
}

func TestMistakesExplainThemselves(t *testing.T) {
	c := connect(t, nil)
	for _, tc := range []struct {
		tool, want string
		args       map[string]any
	}{
		{"get_ship", "more specific", map[string]any{"name": "testworks"}},
		{"find_ships", "sort_by must be", map[string]any{"sort_by": "coolness"}},
		{"find_components", "type must be", map[string]any{"type": "warp core"}},
		{"find_components", "shield_hp", map[string]any{"type": "shield", "sort_by": "dps"}},
		{"compare_ships", "2 to 6", map[string]any{"names": []string{"hauler"}}},
		{"find_trade_routes", "give a ship or cargo_scu", nil},
		{"find_trade_routes", "sort_by must be", map[string]any{"cargo_scu": 5, "sort_by": "vibes"}},
		{"find_trade_routes", "include_illegal", map[string]any{"cargo_scu": 5, "commodity": "contraband"}},
		{"find_contracts", "type must be one of: Bounty Hunter", map[string]any{"type": "golf"}},
		{"find_contracts", "system must be one of: Nyx, Pyro, Stanton", map[string]any{"systems": []string{"sol"}}},
		{"get_contract", "no contract matches", map[string]any{"name": "zzz"}},
		{"find_mining_spots", "method must be one of: ship, roc, hand", map[string]any{"method": "pickaxe"}},
		{"find_mining_spots", "system must be one of: Pyro, Stanton", map[string]any{"avoid_systems": []string{"piro"}}},
		{"find_refineries", "check the spelling", map[string]any{"avoid_systems": []string{"piro"}}},
		{"get_ore", "no ore matches", map[string]any{"name": "dilithium"}},
		{"get_terminal", "more specific", map[string]any{"name": "stanton"}},
	} {
		if out, ok := call(t, c, tc.tool, tc.args); ok || !strings.Contains(out, tc.want) {
			t.Errorf("%s: %s", tc.tool, out)
		}
	}
}

func TestLiveTools(t *testing.T) {
	c := connect(t, liveClient(t))
	for tool, want := range map[string]string{
		"live_status": `"fresh":true`, "live_ship": "Drake Cutlass Black", "live_weapons": `"type":"decoy"`,
		"live_player": `"heart_rate":72`, "live_location": "Mock Delivery", "live_events": "actor_enter_seat", "live_performance": "Debug Info",
	} {
		if out, ok := call(t, c, tool, nil); !ok || !strings.Contains(out, want) {
			t.Errorf("%s: missing %q in %s", tool, want, out)
		} else if strings.Contains(out, "MockCitizen") || strings.Contains(out, "1234567") {
			t.Errorf("%s exposed the handle or balance", tool)
		}
	}
	if out, _ := call(t, c, "live_player", map[string]any{"include_balance": true}); !strings.Contains(out, "1234567") || strings.Contains(out, "MockCitizen") {
		t.Error(out)
	}
}

func TestPrompts(t *testing.T) {
	c := connect(t, nil)
	r, err := c.GetPrompt(t.Context(), &mcp.GetPromptParams{Name: "plan_loadout", Arguments: map[string]string{"ship": "Hauler", "job": "bounties"}})
	if err != nil {
		t.Fatal(err)
	}
	if txt := r.Messages[0].Content.(*mcp.TextContent).Text; !strings.Contains(txt, "Hauler") || strings.Contains(txt, "{job}") {
		t.Error(txt)
	}
}
