package contracts

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/timfallmk/versebridge/internal/gamedata"
)

// Query filters contracts. Zero values don't filter.
type Query struct {
	Text          string
	Type          string
	Giver         string
	Systems       []string // any of these
	Avoid         []string // none of these
	MinPay        int
	MaxReputation *int
	Illegal       *bool
	NoFighting    bool
	NoPvP         bool
	Blueprints    bool
	Unreleased    bool
}

// Group is every matching version of one contract, best paid first.
type Group []Contract

// Result is the outcome of a search.
type Result struct {
	Groups []Group
	// Contracts that matched everything else but were left out because the
	// source doesn't say what they pay or where they are.
	UnknownPay, UnknownSystem int
}

// better puts released, better paid contracts first. Other currencies can't be
// compared with aUEC, so they come after it.
func better(a, b Contract) int {
	return cmp.Or(rank(a.Unreleased)-rank(b.Unreleased), rank(a.PayMax == 0)-rank(b.PayMax == 0), rank(a.Currency != "")-rank(b.Currency != ""),
		cmp.Compare(b.PayMax, a.PayMax), strings.Compare(a.Title, b.Title), strings.Compare(a.Internal, b.Internal))
}

func rank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Types lists the contract types in the data.
func (d *Data) Types() []string {
	return d.values(func(c Contract) []string { return []string{c.Type} })
}

// Systems lists the star systems in the data.
func (d *Data) Systems() []string { return d.values(func(c Contract) []string { return c.Systems }) }

func (d *Data) values(of func(Contract) []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range d.Contracts {
		for _, v := range of(c) {
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	slices.Sort(out)
	return out
}

// known replaces each value with its spelling in the data.
func known(what string, in, all []string) ([]string, error) {
	var out []string
	for _, v := range in {
		i := slices.IndexFunc(all, func(a string) bool { return strings.EqualFold(a, strings.TrimSpace(v)) })
		if i < 0 {
			return nil, fmt.Errorf("%s must be one of: %s", what, strings.Join(all, ", "))
		}
		out = append(out, all[i])
	}
	return out, nil
}

// Search finds contracts and groups the versions of each.
func (d *Data) Search(q Query) (Result, error) {
	var r Result
	var err error
	if q.Systems, err = known("system", q.Systems, d.Systems()); err != nil {
		return r, err
	}
	if q.Avoid, err = known("avoid_systems", q.Avoid, d.Systems()); err != nil {
		return r, err
	}
	if q.Type != "" {
		t, err := known("type", []string{q.Type}, d.Types())
		if err != nil {
			return r, err
		}
		q.Type = t[0]
	}
	in := func(c Contract, systems []string) bool {
		return slices.ContainsFunc(c.Systems, func(s string) bool { return slices.Contains(systems, s) })
	}
	at := map[string]int{}
	for _, c := range d.Contracts {
		switch {
		case c.Unreleased && !q.Unreleased,
			q.Type != "" && c.Type != q.Type,
			q.Giver != "" && !gamedata.Match(q.Giver, c.Giver),
			q.Illegal != nil && c.Illegal != *q.Illegal,
			q.NoFighting && c.Fighting != FightingNone,
			q.NoPvP && c.PvP,
			q.Blueprints && len(c.Blueprints) == 0,
			q.MaxReputation != nil && c.Reputation != nil && *c.Reputation > *q.MaxReputation,
			!gamedata.Match(q.Text, c.Title, c.Giver, c.Type, c.Internal, strings.Join(c.Cargo, " "), strings.Join(c.Blueprints, " ")),
			in(c, q.Avoid),
			q.MinPay > 0 && (c.Currency != "" || (c.PayMax > 0 && c.PayMax < q.MinPay)),
			len(q.Systems) > 0 && len(c.Systems) > 0 && !in(c, q.Systems):
			continue
		case len(c.Systems) == 0 && len(q.Systems)+len(q.Avoid) > 0:
			r.UnknownSystem++
			continue
		case q.MinPay > 0 && c.PayMax == 0:
			r.UnknownPay++
			continue
		}
		key := fmt.Sprint(c.Title, "\x00", c.Giver, "\x00", c.Type, "\x00", c.Illegal, "\x00", c.Currency)
		i, ok := at[key]
		if !ok {
			i = len(r.Groups)
			at[key] = i
			r.Groups = append(r.Groups, nil)
		}
		r.Groups[i] = append(r.Groups[i], c)
	}
	return r, nil
}

// Contract finds a contract by ID, internal name or title, with the other
// versions that share its title and giver.
func (d *Data) Contract(q string) (Contract, []Contract, error) {
	c, err := gamedata.Find("contract", q, d.Contracts, func(c Contract) string { return c.ID }, func(c Contract) string { return c.Internal })
	if err != nil || !(strings.EqualFold(c.ID, q) || strings.EqualFold(c.Internal, q)) {
		if c, err = gamedata.Find("contract", q, d.Contracts, func(c Contract) string { return c.ID }, func(c Contract) string { return c.Title }); err != nil {
			return c, nil, err
		}
	}
	var others []Contract
	for _, o := range d.Contracts {
		if o.ID != c.ID && o.Title == c.Title && o.Giver == c.Giver && (!o.Unreleased || c.Unreleased) {
			others = append(others, o)
		}
	}
	return c, others, nil
}
