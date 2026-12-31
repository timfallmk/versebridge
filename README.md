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
- "Which hauling contracts in Stanton pay over 100,000 aUEC without fighting?"
- "Where should I take my Prospector if I want to stay out of Pyro, and where do I refine what I find?"
- With live telemetry on: "Do a preflight check" or "How long until I arrive?"

It does not cover item or ship prices, which contracts are on your board now,
which ships you own, or what is in your inventory. The game doesn't share the
last two.

## Set up

Get the file for your computer from the
[latest release](https://github.com/timfallmk/versebridge/releases/latest).
On Windows you almost certainly want `windows-amd64`. On a Mac, pick
`darwin-arm64` for Apple silicon or `darwin-amd64` for Intel.

The files are not signed yet, so your computer or AI app may warn you. The
release lists their checksums in `SHA256SUMS`.

**Claude desktop app:** drag the `.mcpb` file into the app's extension settings
and click Install.

**Other AI apps:** unzip the `.zip` file somewhere permanent, then add the
program to the app's MCP settings and restart the app:

```json
{
  "mcpServers": {
    "versebridge": {
      "command": "C:\\Tools\\versebridge.exe"
    }
  }
}
```

Or build it yourself with Go 1.27 or newer:
`go install github.com/timfallmk/versebridge/cmd/versebridge@latest`.

The first question takes a few seconds longer, while Versebridge downloads the
game data.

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
5. In the Claude desktop app, switch on **Live telemetry** in the extension's
   settings. In other apps, add `"args": ["--telemetry"]` under `"command"` and
   restart the app.

Steps 3 and 4 need the program from the `.zip` file, even if you installed the
`.mcpb` file, because the bundle never asks for your passphrase.

`versebridge forget` deletes the saved passphrase.

## What it does with your data

- It never sends commands to the game. There is no code for it.
- It never gives your player handle to the AI, and gives your balance only when
  the AI asks for it specifically.
- It writes only downloaded game data to disk, never telemetry.
- It contacts only GitHub, to download game data, UEX, to download commodity
  prices and refinery reports, the Star Citizen Wiki API, to download contracts and
  mining locations, and your own game.
  These sites get the same requests from everyone, with one exception: when you
  open one contract, the Wiki is asked for that contract. Your ship, budget and
  location are never sent.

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
| `find_contracts`, `get_contract` | Contracts the game can offer, by pay, place, type, rank and risk |
| `find_mining_spots` | Places to mine, ranked by the likely value of an average rock or by one ore |
| `get_ore` | Where an ore is found, how hard it is to crack, and where to refine and sell it |
| `find_refineries` | Refineries ranked by their bonus for your ores, and refining methods compared |
| `data_status` | Game version and coverage |
| `live_status` | Whether live telemetry is on and connected |
| `live_ship`, `live_weapons` | The ship you are flying |
| `live_player`, `live_location`, `live_events` | Your condition, place, tracked contract and recent events |
| `live_performance` | Frame rate, server and network statistics |

Prompts: `plan_loadout`, `choose_ship`, `plan_trade_run`, `pick_contracts`, `plan_mining_trip` and, with telemetry on, `preflight`.

## Trade prices

Prices come from [UEX](https://uexcorp.space), where players report what they see
at each terminal. You don't need a UEX account or key. Versebridge downloads
prices at most every 30 minutes and leaves out reports more than a week old
unless asked. If you find a wrong price, reporting it to UEX helps everyone.

## Contracts

Contracts come from the [Star Citizen Wiki API](https://api.star-citizen.wiki),
a community extract of the game files. You don't need an account. Versebridge
downloads the list at most once a day.

- These are contracts the game *can* offer. No source shows what is on your
  contract board now.
- More than half have no pay figure. Versebridge says so and never guesses.
- When the source lists no star system, Versebridge reads it from the contract's
  internal name if it can, and marks it as a guess.
- Only contracts whose internal name says PvP are known to involve other players.
  Nobody can tell you whether you'll meet pirates on the way.

## Mining

Where ores are found, and what the rocks hold, comes from the
[Star Citizen Wiki API](https://api.star-citizen.wiki). Versebridge asks it once
a day which game version is live, and downloads the ores again only when that
changes. Refinery bonuses are player reports from [UEX](https://uexcorp.space).

- Rankings multiply each ore's average share of the rock by its middle recent
  price. They are for comparing places, not for predicting earnings, and haven't
  been checked against real mining runs.
- They leave out rock size, travel, refining, and whether your laser can crack
  the rock. `get_ore` shows each ore's instability and resistance.
- No source measures how many other players, or pirates, are at a place.
- Refinery reports can be months old, so every one comes with its age. There are
  no figures for refining fees or times.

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
