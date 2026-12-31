# Licensing

Versebridge's own code is under the [MIT License](LICENSE). Two parts are not:

| Path | What it is | Terms |
|---|---|---|
| `third_party/starcitizen-sdk/` | Unchanged telemetry schemas from the [Star Citizen SDK](https://github.com/cig-oss/starcitizen-sdk), release sc-5.0.5 | [Star Citizen Developer Terms and Licence](third_party/starcitizen-sdk/LICENSE) |
| `internal/scpb/` | Go code generated from those schemas | The same terms |

Those terms allow only free, non-commercial Star Citizen projects. In practice
that covers Versebridge as a whole: don't sell it, put it behind a paywall or
attach advertising to it.

Reference data is not included in this repository. The program downloads it from
[scunpacked-data](https://github.com/StarCitizenWiki/scunpacked-data), a
community extract of the game files. The underlying game content belongs to
Cloud Imperium Games.

Commodity prices are not included either. The program downloads them from
[UEX](https://uexcorp.space), whose API is free to use in any project, under
[UEX's terms](https://uexcorp.space/about/terms).

Refinery reports come from UEX in the same way.

Contracts and mining locations are not included either. The program downloads them from the
[Star Citizen Wiki API](https://api.star-citizen.wiki/developers), which welcomes
bulk downloads and local copies, asks for credit, and doesn't permit commercial
use.

This project is unofficial and independent. It is neither endorsed nor supported by Roberts Space Industries or Cloud Imperium Games.
