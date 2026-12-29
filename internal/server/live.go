package server

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/scpb"
	"github.com/timfallmk/versebridge/internal/telemetry"
)

type liveStatusOut struct {
	Enabled bool              `json:"enabled"`
	Status  *telemetry.Status `json:"status,omitempty"`
	Help    string            `json:"help,omitempty"`
}

// Reading is one part of the newest telemetry frame.
type Reading struct {
	At    time.Time      `json:"read_at"`
	Data  map[string]any `json:"data,omitempty"`
	Notes []string       `json:"notes,omitempty"`
}

type playerIn struct {
	Balance bool `json:"include_balance,omitempty" jsonschema:"also return the aUEC balance; set it only when the player asks about money"`
}

type eventsIn struct {
	Limit int `json:"limit,omitempty" jsonschema:"1 to 200, default 20"`
}

type eventsOut struct {
	Events []telemetry.Event `json:"events"`
	Note   string            `json:"note"`
}

const enableHelp = "Live telemetry is off. To turn it on, the player sets Game Telemetry to Yes in the game (Options > Comms, FOIP, VR & Head Tracking), " +
	"runs `versebridge setup` in a terminal, and then either switches on Live telemetry in the extension's settings or adds --telemetry to this server's arguments. If the AI model runs in the cloud, the readings it asks for leave the player's PC."

func addLive(s *mcp.Server, c *telemetry.Client) {
	add(s, "live_status", "Live telemetry status", "Whether live telemetry is turned on and connected to the running game, and how to fix it if not. The game never sends inventory, equipped items, stored cargo or owned ships.",
		func(context.Context, struct{}) (liveStatusOut, error) {
			if c == nil {
				return liveStatusOut{Help: enableHelp}, nil
			}
			st := c.Status()
			return liveStatusOut{Enabled: true, Status: &st}, nil
		})
	if c == nil {
		return
	}

	// read adds a tool that returns one part of the frame.
	read := func(name, title, desc, missing string, pick func(*scpb.TelemetryStreamResponse) map[string]any, notes ...string) {
		add(s, name, title, desc, func(context.Context, struct{}) (Reading, error) {
			f, at, err := c.Frame()
			if err != nil {
				return Reading{}, err
			}
			d := pick(f)
			if d == nil {
				return Reading{At: at, Notes: []string{missing}}, nil
			}
			return Reading{at, d, notes}, nil
		})
	}

	read("live_ship", "Current ship", "The ship the player is controlling now: hull, shields, fuel, speed, altitude, landing gear, power, warning lights, flight settings and quantum travel.",
		"The player isn't controlling a vehicle.",
		func(f *scpb.TelemetryStreamResponse) map[string]any { return telemetry.View(f.GetVehicle().GetState()) },
		"Known game issues: hydrogen fuel can read 0 while the engines are off, and some ground vehicles send nothing.")

	read("live_weapons", "Current weapons", "The current ship's weapons, active weapon group and countermeasures.",
		"No weapon controls are available right now.",
		func(f *scpb.TelemetryStreamResponse) map[string]any { return telemetry.View(f.GetWeapons()) },
		"Known game issues: weapon names can be internal ids, and weapons can still read as powered after the ship is shut off.")

	add(s, "live_player", "Player condition", "The player's health, oxygen, hunger, thirst, temperature, surroundings and seat.",
		func(_ context.Context, in playerIn) (Reading, error) {
			f, at, err := c.Frame()
			if err != nil {
				return Reading{}, err
			}
			if f.GetActor() == nil {
				return Reading{At: at, Notes: []string{"The player isn't in the world yet."}}, nil
			}
			// The handle is never passed on; nothing here needs it.
			omit := []string{"player_name", "location", "tracked_contract"}
			if !in.Balance {
				omit = append(omit, "uec_balance")
			}
			return Reading{At: at, Data: telemetry.View(f.GetActor(), omit...), Notes: []string{
				"A gravity, pressure or radiation reading of 0 can also mean the game sent no value.",
			}}, nil
		})

	read("live_location", "Location and contract", "Where the player is, whose law applies, their CrimeStat, whether it is an armistice zone, and the contract they are tracking.",
		"The player isn't in the world yet.",
		func(f *scpb.TelemetryStreamResponse) map[string]any {
			st := f.GetActor().GetState()
			if st == nil {
				return nil
			}
			out := map[string]any{"crime_stat": st.GetCrimeStat()}
			if v := telemetry.View(st.GetLocation()); v != nil {
				out["location"] = v
			}
			if v := telemetry.View(st.GetTrackedContract().GetDetails()); v != nil {
				out["tracked_contract"] = v
			}
			return out
		},
		"Only the tracked contract is available, not every accepted one.")

	read("live_performance", "Game performance", "Frame rate, server frame rate, ping and video memory.",
		"The game isn't sending performance data. The player can set Game Telemetry Debug Info to Yes in the same options menu.",
		func(f *scpb.TelemetryStreamResponse) map[string]any { return telemetry.View(f.GetGame().GetDebug()) })

	add(s, "live_events", "Recent events", "Recent spawns, deaths, respawns, knockdowns and seat changes, newest first.",
		func(_ context.Context, in eventsIn) (eventsOut, error) {
			return eventsOut{c.Events(limit(in.Limit, 20, 200)), "Only events since this server started. They are kept in memory and never saved."}, nil
		})
}
