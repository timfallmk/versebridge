package server

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addPrompts(s *mcp.Server, live bool) {
	prompt := func(name, title, desc, text string, args ...*mcp.PromptArgument) {
		s.AddPrompt(&mcp.Prompt{Name: name, Title: title, Description: desc, Arguments: args},
			func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				t := text
				for _, a := range args {
					v := r.Params.Arguments[a.Name]
					if v == "" {
						v = "(not given, so ask me)"
					}
					t = strings.ReplaceAll(t, "{"+a.Name+"}", v)
				}
				return &mcp.GetPromptResult{Description: desc, Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: t}}}}, nil
			})
	}
	prompt("plan_loadout", "Plan a loadout", "Suggest component swaps for a ship and a job",
		"Suggest a loadout for my {ship} for this job: {job}. Use get_ship for the stock parts and find_components with fits_ship for real options. Compare each swap with the stock part using the stats, and list only swaps worth making.",
		&mcp.PromptArgument{Name: "ship", Description: "the ship to fit out", Required: true},
		&mcp.PromptArgument{Name: "job", Description: "what it is for, such as bounty hunting or hauling", Required: true})
	prompt("choose_ship", "Choose a ship", "Shortlist ships for a job",
		"Shortlist three ships for this job: {job}. Use find_ships, then compare_ships. Explain the trade-offs in plain words, and say which game version the stats are from.",
		&mcp.PromptArgument{Name: "job", Description: "the job, crew size and any limits", Required: true})
	prompt("plan_trade_run", "Plan a trade run", "Find a cargo run for a ship and budget",
		"Plan a trade run for my {ship} with {budget} aUEC to spend, starting from {start}. Use find_trade_routes, and look for a return load too. Give me the best two or three options with the load, cost, profit and distance, say how old the prices are, and warn me about anything illegal, hazardous, with unknown demand or with a caution.",
		&mcp.PromptArgument{Name: "ship", Description: "the ship to fly", Required: true},
		&mcp.PromptArgument{Name: "budget", Description: "how much aUEC to spend on cargo"},
		&mcp.PromptArgument{Name: "start", Description: "where you are now"})
	if live {
		prompt("preflight", "Preflight check", "Check the current ship before departure",
			"Run a preflight check on my current ship with live_ship, live_weapons and live_player. Report only what needs attention before I leave, most urgent first. If all is well, say so in one line.")
	}
}
