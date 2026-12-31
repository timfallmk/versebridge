// Package server exposes Versebridge's data as MCP tools. Every tool is read-only.
package server

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/contracts"
	"github.com/timfallmk/versebridge/internal/gamedata"
	"github.com/timfallmk/versebridge/internal/mining"
	"github.com/timfallmk/versebridge/internal/telemetry"
	"github.com/timfallmk/versebridge/internal/trade"
)

// Disclaimer is the notice CIG's terms ask community tools to carry.
const Disclaimer = "Versebridge is unofficial and independent. It is neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games."

const instructions = `Versebridge answers questions about the game Star Citizen.

- Reference tools (find_*, get_*, compare_ships, vehicles_that_fit) use data extracted from the game files. Every answer carries game_version. Say so when it matters.
- Live tools (live_*) read the player's own running game. They exist only if the player turned them on. Nothing here can press a button or change anything in the game, so never claim to have done so.
- Live data is the player's own. Use it to answer them and do not send it to other tools or services unless they ask.
- Trade tools (find_commodities, get_commodity, find_terminals, get_terminal, find_trade_routes) use prices that players report to UEX. Credit UEX, and mention a report's age when it is more than a day old.
- Contract tools (find_contracts, get_contract) list contracts the game can offer, not what is on the player's contract board now. Credit the Star Citizen Wiki. Most contracts have no pay figure: say "pay not listed", never guess it.
- Mining tools (find_mining_spots, get_ore, find_refineries) use rock data from the Star Citizen Wiki and player reports from UEX. Credit both. Rankings are estimates from averages, not earnings: never turn them into pay per hour. No source measures how many other players, or pirates, are at a place.
- Item and ship prices, player markets and current contract offers are not covered.

` + Disclaimer

// Options configures the server.
type Options struct {
	Version string
	Data    *gamedata.Store
	Trade   *trade.Store
	Jobs    *contracts.Store
	Mining  *mining.Store
	Live    *telemetry.Client // nil when live telemetry is off
}

// New builds the MCP server.
func New(o Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "versebridge", Title: "Versebridge", Version: o.Version},
		&mcp.ServerOptions{Instructions: instructions, Capabilities: &mcp.ServerCapabilities{}})
	addReference(s, o.Data)
	addTrade(s, o.Trade, o.Data)
	addContracts(s, o.Jobs)
	addMining(s, o.Mining, o.Trade)
	addLive(s, o.Live)
	addPrompts(s, o.Live != nil)
	return s
}

func add[In, Out any](s *mcp.Server, name, title, desc string, h func(context.Context, In) (Out, error)) {
	no := false
	mcp.AddTool(s, &mcp.Tool{Name: name, Title: title, Description: desc,
		Annotations: &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: &no, OpenWorldHint: &no}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			out, err := h(ctx, in)
			return nil, out, err
		})
}
