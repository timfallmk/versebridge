Versebridge can now search contracts. It is an unofficial MCP server that lets an AI assistant answer questions about Star Citizen.

**New in v0.2.0**
- **Contract search.** Ask for contracts by pay, star system, type, giver, reputation or risk, such as "Which hauling contracts in Stanton pay over 100,000 aUEC without fighting?" Open one to see its possible places, cargo, enemies, time limit and rewards.
- **A "Pick contracts" prompt** that shortlists contracts to suit you.
- **One more website.** Contracts come from the volunteer-run [Star Citizen Wiki API](https://api.star-citizen.wiki). Versebridge downloads the list at most once a day. When you open a contract, it asks the Wiki for that one. Nothing about you is sent.

**What to expect from contract search**
- It shows contracts the game can offer, not what is on your contract board now.
- More than half have no pay figure, including nearly all in Nyx. Versebridge says so and never guesses.
- It can leave out contracts the game files name as PvP, but it can't tell whether other players will turn up.

**To update:** download the new file below. In the Claude desktop app, drag the `.mcpb` file into the extension settings again, then check that your **Live telemetry** switch is still set how you want it. In other apps, replace the old program.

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
- It has been used with the real game and the Claude desktop app on Windows. The Mac and Linux files pass automated tests, but nobody has told us they've tried them with the game or an AI app.
- Live telemetry is off by default. Read [the warning in the README](https://github.com/timfallmk/versebridge#live-telemetry-off-by-default) before you turn it on.
- Versebridge never sends commands to the game.

This project is unofficial and independent. It is neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games.
