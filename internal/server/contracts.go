package server

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/timfallmk/versebridge/internal/contracts"
)

const contractCaution = "These are contracts the game can offer, not what is on the player's contract board now. Offers depend on place, standing and server."

// AboutContracts says where contracts came from.
type AboutContracts struct {
	Version string    `json:"game_version"`
	Source  string    `json:"source"`
	Checked time.Time `json:"downloaded_at"`
	Caution string    `json:"caution"`
	Missing int       `json:"contracts_missing_from_download,omitempty"`
	Warning string    `json:"warning,omitempty"`
}

type findContractsIn struct {
	Query         string   `json:"query,omitempty" jsonschema:"words from the title, giver, cargo, blueprint reward or internal name, such as 'large haul' or 'Levski'"`
	Type          string   `json:"type,omitempty" jsonschema:"Hauling, Mining, Salvage, Bounty Hunter, Assassination, Security, Investigation, Recovery or Other"`
	Giver         string   `json:"giver,omitempty" jsonschema:"who offers it, such as Covalex"`
	Systems       []string `json:"systems,omitempty" jsonschema:"only contracts in any of these star systems: Stanton, Pyro or Nyx"`
	AvoidSystems  []string `json:"avoid_systems,omitempty" jsonschema:"leave out contracts that touch any of these star systems, such as Pyro"`
	MinPay        int      `json:"min_pay_auec,omitempty" jsonschema:"leaves out contracts with no pay figure, which is most of them"`
	MaxReputation *int     `json:"max_reputation,omitempty" jsonschema:"only contracts needing at most this much reputation with the giver; 0 for a newcomer. Contracts with no listed requirement stay in"`
	Illegal       *bool    `json:"illegal,omitempty" jsonschema:"true for only illegal contracts, false for only legal ones"`
	NoFighting    bool     `json:"avoid_fighting,omitempty" jsonschema:"leave out contracts that involve or probably involve fighting"`
	NoPvP         bool     `json:"avoid_pvp,omitempty" jsonschema:"leave out contracts the game files name as PvP. Can't tell whether other players will turn up"`
	Blueprints    bool     `json:"rewards_blueprint,omitempty" jsonschema:"only contracts that can award a blueprint"`
	Unreleased    bool     `json:"include_unreleased,omitempty" jsonschema:"also show contracts marked unreleased or unfinished, default false"`
	Limit         int      `json:"limit,omitempty" jsonschema:"1 to 100, default 15"`
}

// Pay is what a contract pays. A nil Pay means the source has no figure.
type Pay struct {
	Min      int    `json:"min"`
	Max      int    `json:"max"`
	Currency string `json:"currency"`
}

func pay(c contracts.Contract) *Pay {
	if c.PayMax == 0 {
		return nil
	}
	if c.Currency != "" {
		return &Pay{c.PayMin, c.PayMax, c.Currency}
	}
	return &Pay{c.PayMin, c.PayMax, "aUEC"}
}

// ContractVersion is one version of a contract.
type ContractVersion struct {
	ID         string   `json:"id" jsonschema:"pass to get_contract"`
	Internal   string   `json:"internal_name" jsonschema:"often hints at the place, size or difficulty"`
	Systems    []string `json:"systems,omitempty" jsonschema:"missing means not listed"`
	Guessed    bool     `json:"systems_guessed_from_name,omitempty"`
	Pay        *Pay     `json:"pay,omitempty" jsonschema:"missing means the source has no figure, not that it pays nothing"`
	Rank       string   `json:"rank_needed,omitempty"`
	Reputation *int     `json:"reputation_needed,omitempty" jsonschema:"missing means none is listed; the title may still name a rank"`
	Unreleased bool     `json:"unreleased,omitempty"`
}

func contractVersion(c contracts.Contract) ContractVersion {
	return ContractVersion{c.ID, c.Internal, c.Systems, c.Guessed, pay(c), c.Rank, c.Reputation, c.Unreleased}
}

// ContractRow is a contract, described by its best paid matching version.
type ContractRow struct {
	Title string `json:"title" jsonschema:"text in square brackets is filled in by the game"`
	Giver string `json:"giver,omitempty"`
	Type  string `json:"type"`
	ContractVersion
	Illegal    bool     `json:"illegal,omitempty"`
	Fighting   string   `json:"fighting" jsonschema:"yes, likely or none listed"`
	EnemiesMax int      `json:"enemies_max,omitempty"`
	PvP        bool     `json:"pvp,omitempty"`
	Cost       int      `json:"cost_auec,omitempty" jsonschema:"what the player pays to accept it"`
	Once       bool     `json:"once_only,omitempty"`
	Shareable  bool     `json:"shareable,omitempty"`
	Cargo      []string `json:"cargo,omitempty"`
	Blueprints []string `json:"can_award_blueprints,omitempty"`
	Versions   int      `json:"versions" jsonschema:"how many versions match; pay, place and rank can differ between them"`
}

const mostNames = 6

func contractRow(c contracts.Contract, versions int) ContractRow {
	return ContractRow{c.Title, c.Giver, c.Type, contractVersion(c), c.Illegal, c.Fighting, c.EnemiesMax, c.PvP, c.Cost, c.Once, c.Shareable,
		c.Cargo[:min(len(c.Cargo), mostNames)], c.Blueprints[:min(len(c.Blueprints), mostNames)], versions}
}

type findContractsOut struct {
	About         AboutContracts `json:"about"`
	Total         int            `json:"total_matches" jsonschema:"contracts, counting all versions of one as one"`
	Contracts     []ContractRow  `json:"contracts" jsonschema:"best paid first; contracts with no pay figure come last"`
	UnknownPay    int            `json:"left_out_pay_not_listed,omitempty" jsonschema:"versions that matched everything else"`
	UnknownSystem int            `json:"left_out_system_not_listed,omitempty" jsonschema:"versions that matched everything else"`
}

type getContractOut struct {
	About    AboutContracts    `json:"about"`
	Contract ContractRow       `json:"contract"`
	Detail   *contracts.Detail `json:"details,omitempty"`
	Warning  string            `json:"warning,omitempty"`
	Others   []ContractVersion `json:"other_versions,omitempty" jsonschema:"same title and giver, best paid first"`
	More     int               `json:"more_versions,omitempty"`
}

const mostVersions = 12

func addContracts(s *mcp.Server, store *contracts.Store) {
	load := func(ctx context.Context) (*contracts.Data, AboutContracts, error) {
		d, warn, err := store.Get(ctx)
		if err != nil {
			return nil, AboutContracts{}, err
		}
		return d, AboutContracts{d.Version, contracts.Source, d.At, contractCaution, d.Missing, warn}, nil
	}

	add(s, "find_contracts", "Find contracts", "Search the contracts (missions) the game can offer, by pay, star system, type, giver, standing and risk. Best paid first. It can't see the player's current contract board.",
		func(ctx context.Context, in findContractsIn) (out findContractsOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			r, err := d.Search(contracts.Query{Text: in.Query, Type: in.Type, Giver: in.Giver, Systems: in.Systems, Avoid: in.AvoidSystems, MinPay: in.MinPay,
				MaxReputation: in.MaxReputation, Illegal: in.Illegal, NoFighting: in.NoFighting, NoPvP: in.NoPvP, Blueprints: in.Blueprints, Unreleased: in.Unreleased})
			if err != nil {
				return out, err
			}
			out = findContractsOut{About: about, Total: len(r.Groups), Contracts: []ContractRow{}, UnknownPay: r.UnknownPay, UnknownSystem: r.UnknownSystem}
			for _, g := range r.Groups[:min(len(r.Groups), limit(in.Limit, 15, 100))] {
				out.Contracts = append(out.Contracts, contractRow(g[0], len(g)))
			}
			return out, nil
		})

	add(s, "get_contract", "Contract details", "One contract's pay, possible places, cargo, enemies, rewards, time limit and requirements, and its other versions. Give a title, internal name or ID.",
		func(ctx context.Context, in nameIn) (out getContractOut, err error) {
			d, about, err := load(ctx)
			if err != nil {
				return out, err
			}
			c, others, err := d.Contract(in.Name)
			if err != nil {
				return out, err
			}
			out = getContractOut{About: about, Contract: contractRow(c, len(others)+1)}
			if v, err := store.Detail(ctx, c.ID); err != nil {
				out.Warning = "Only the summary is available, because the details could not be downloaded: " + err.Error()
			} else {
				out.Detail = &v
			}
			for _, o := range others[:min(len(others), mostVersions)] {
				out.Others = append(out.Others, contractVersion(o))
			}
			out.More = len(others) - len(out.Others)
			return out, nil
		})
}
