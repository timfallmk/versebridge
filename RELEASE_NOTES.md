The first release of Versebridge, an unofficial MCP server that lets an AI assistant answer questions about Star Citizen.

**What it does**
- Searches and compares ships, components, crafting blueprints and locations, using data from the game files.
- Finds commodity prices and trade routes, using prices players report to [UEX](https://uexcorp.space). It cautions you when a profit rests on one unusual price.
- Optionally reads live telemetry from your own running game. This is off by default. Read [the warning in the README](https://github.com/timfallmk/versebridge#live-telemetry-off-by-default) before you turn it on.
- Never sends commands to the game.

**Which file to download**

| Computer | Claude desktop app | Other AI apps |
|---|---|---|
| Windows | `windows-amd64.mcpb` | `windows-amd64.zip` |
| Mac with Apple silicon | `darwin-arm64.mcpb` | `darwin-arm64.zip` |
| Mac with Intel | `darwin-amd64.mcpb` | `darwin-amd64.zip` |
| Linux | | `linux-amd64.zip` or `linux-arm64.zip` |

Setup steps are in the [README](https://github.com/timfallmk/versebridge#set-up).

**Good to know**
- The files are not signed, so your computer or AI app may warn you.
- It has been used with the real game and the Claude desktop app on Windows. The Mac and Linux files pass automated tests, but nobody has tried them with the game or an AI app yet.
- Trade runs don't account for travel time, fuel or pirates.

This project is unofficial and independent. It is neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games.
