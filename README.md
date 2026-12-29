# Versebridge

An MCP server that lets an AI assistant answer questions about Star Citizen,
using data from the game files and, if you choose, live telemetry from your own
running game. It is a single program with nothing else to install.

This project is unofficial and independent. It is neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games.

> **Status:** early. Live telemetry connects to the real game (Alpha 5.0, on
> Windows): player, ship, weapon and contract readings all arrive. Events and
> quantum destinations have only been tested against a simulated game so far.

## What you can ask

- "Which ships under 40 metres carry the most cargo with a crew of two?"
- "What are the best size 2 shields that fit a Cutlass Black?"
- "Will a ROC fit in my Cutlass?"
- "What do I need to craft an Omnisky III, and where does the blueprint come from?"
- "I have a Caterpillar and 500,000 aUEC at Area18. What should I haul?"
- With live telemetry on: "Do a preflight check" or "How long until I arrive?"

It does not cover item or ship prices, current contract offers, which ships you
own, or what is in your inventory. The game doesn't share the last two.

## Set up

1. Get the program and put it somewhere permanent. There is no release to
   download yet, so for now build it with Go 1.27 or newer:
   `go install github.com/timfallmk/versebridge/cmd/versebridge@latest`. That
   puts it in the `bin` folder of your Go path.
2. Add it to your AI app's MCP settings. For Claude Desktop, that is
   `claude_desktop_config.json`. (`scripts/build.sh` also makes a `.mcpb` file
   that you can drag into the Claude desktop app instead. Use one or the other.)

   ```json
   {
     "mcpServers": {
       "versebridge": {
         "command": "C:\\Tools\\versebridge.exe"
       }
     }
   }
   ```

3. Restart the app and ask a question. The first one takes a few seconds longer,
   while Versebridge downloads the game data.

## Live telemetry (off by default)

**Read this first.** Versebridge keeps your telemetry in memory on your PC, and
sends it only to the AI app that started it. If that app uses a cloud model, the
readings it asks for leave your PC. CIG's terms say to "keep telemetry on the
player's device and connected local peripherals unless the documentation
expressly permits a specific transfer and the player enables it", and we have
not found a CIG statement on whether an AI assistant is allowed. A model that
runs on your own PC avoids the question.

To turn it on:

1. In the game, open **Options > Comms, FOIP, VR & Head Tracking** and set
   **Game Telemetry** to **Yes**. Leave **Game Telemetry Actions** on **No** and
   **Local Services Access** on **Local Only**.
2. Click **Game Telemetry Passphrase** to copy the passphrase.
3. In a terminal, run `versebridge setup` and paste it. It is saved in your
   computer's credential store, never in a file.
4. Run `versebridge check` to test it. It prints which fields have data, never
   what they contain.
5. Add `"args": ["--telemetry"]` under `"command"` in the settings above, and
   restart the app. If you installed the `.mcpb` file, switch on **Live
   telemetry** in the extension's settings instead. Steps 3 and 4 still need the
   standalone program, because the bundle never asks for your passphrase.

`versebridge forget` deletes the saved passphrase.

## What it does with your data

- It never sends commands to the game. There is no code for it.
- It never gives your player handle to the AI, and gives your balance only when
  the AI asks for it specifically.
- It writes only downloaded game data to disk, never telemetry.
- It contacts only GitHub, to download game data, UEX, to download commodity
  prices, and your own game. UEX gets the same requests from everyone: your ship,
  budget and location are never sent.

Questions, problems and privacy concerns: open an issue in this repository.
Never post your passphrase.

## Tools

| Tool | What it does |
|---|---|
| `find_ships`, `get_ship`, `compare_ships` | Search, inspect and compare ships and stock loadouts |
| `find_components`, `get_component` | Search weapons and components, including what fits a ship |
| `vehicles_that_fit` | Estimate which vehicles fit on a ship's cargo floor |
| `find_blueprints` | Crafting recipes, materials and reward pools |
| `find_locations` | Star map locations and their services |
| `find_commodities`, `get_commodity` | What can be traded, and where to buy and sell it |
| `find_terminals`, `get_terminal` | Trade terminals and everything they buy and sell |
| `find_trade_routes` | Cargo runs ranked for your ship or cargo space and budget |
| `data_status` | Game version and coverage |
| `live_status` | Whether live telemetry is on and connected |
| `live_ship`, `live_weapons` | The ship you are flying |
| `live_player`, `live_location`, `live_events` | Your condition, place, tracked contract and recent events |
| `live_performance` | Frame rate, server and network statistics |

Prompts: `plan_loadout`, `choose_ship`, `plan_trade_run` and, with telemetry on, `preflight`.

## Trade prices

Prices come from [UEX](https://uexcorp.space), where players report what they see
at each terminal. You don't need a UEX account or key. Versebridge downloads
prices at most every 30 minutes and leaves out reports more than a week old
unless asked. If you find a wrong price, reporting it to UEX helps everyone.

## Development

Want to help? See [CONTRIBUTING.md](CONTRIBUTING.md). Needs Go 1.27 or newer.

```
go test ./...
go run ./cmd/versebridge mock      # a simulated game, passphrase "mock"
```

To update the telemetry schemas after a game patch, replace the files in
`third_party/starcitizen-sdk/`, then run `buf generate` with `protoc-gen-go` and
`protoc-gen-go-grpc` installed.

## License

MIT, except CIG's telemetry schemas. See [LICENSING.md](LICENSING.md).
