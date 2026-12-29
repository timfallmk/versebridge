package gamedata

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// words splits text into lower-case words of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Match reports whether every word of query appears in the text.
func Match(query string, text ...string) bool {
	hay := strings.Join(words(strings.Join(text, " ")), " ")
	for _, w := range words(query) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// Find resolves a name to one entry: an exact class or name first, then the
// single entry whose name contains every word. Otherwise it lists candidates.
func Find[T any](what, query string, all []T, class, name func(T) string) (T, error) {
	var zero T
	if len(words(query)) == 0 {
		return zero, fmt.Errorf("give a %s name", what)
	}
	q := strings.Join(words(query), " ")
	for _, v := range all {
		if strings.EqualFold(class(v), query) {
			return v, nil
		}
	}
	var hits []T
	var names []string
	for _, v := range all {
		n := strings.Join(words(name(v)), " ")
		if n == q {
			return v, nil
		}
		if Match(query, name(v)) && !slices.Contains(names, name(v)) {
			hits, names = append(hits, v), append(names, name(v))
		}
	}
	// "cutlass black" should find "Drake Cutlass Black" even when longer
	// special editions also contain those words.
	var suffix []T
	for _, v := range hits {
		if strings.HasSuffix(" "+strings.Join(words(name(v)), " "), " "+q) {
			suffix = append(suffix, v)
		}
	}
	switch {
	case len(hits) == 1:
		return hits[0], nil
	case len(suffix) == 1:
		return suffix[0], nil
	case len(hits) == 0:
		return zero, fmt.Errorf("no %s matches %q", what, query)
	}
	if len(names) > 12 {
		names = append(names[:12], "...")
	}
	return zero, fmt.Errorf("%q matches several %ss, so be more specific: %s", query, what, strings.Join(names, "; "))
}

// Ship finds one ship by name or class name.
func (d *Data) Ship(q string) (Ship, error) {
	return Find("ship", q, d.Ships, func(s Ship) string { return s.Class }, func(s Ship) string { return s.Name })
}

// Component finds one component by name or class name.
func (d *Data) Component(q string) (Component, error) {
	return Find("component", q, d.Components, func(c Component) string { return c.Class }, func(c Component) string { return c.Name })
}

// ComponentName returns the display name for a class name.
func (d *Data) ComponentName(class string) string {
	for _, c := range d.Components {
		if strings.EqualFold(c.Class, class) {
			return c.Name
		}
	}
	return class
}

// Fits reports whether a component can go in a slot, by type, size and the
// tags the game uses to restrict ship-specific parts.
func (s Slot) Fits(c Component) bool {
	if !s.Editable || c.Type != s.Type || c.Size < s.MinSize || c.Size > s.MaxSize {
		return false
	}
	if len(s.SubTypes) > 0 && c.SubType != "UNDEFINED" && c.SubType != "" && !slices.Contains(s.SubTypes, c.SubType) {
		return false
	}
	for _, t := range c.Required {
		if !slices.Contains(s.Tags, t) && !slices.Contains(s.Required, t) {
			return false
		}
	}
	if len(s.Required) == 0 {
		return true
	}
	return slices.ContainsFunc(s.Required, func(t string) bool { return slices.Contains(c.Tags, t) || slices.Contains(c.Required, t) })
}

// Carry is a vehicle that may fit in a ship's cargo area.
type Carry struct {
	Name   string  `json:"name"`
	Class  string  `json:"class"`
	Length float64 `json:"length_m"`
	Width  float64 `json:"width_m"`
	Height float64 `json:"height_m"`
	Spare  float64 `json:"spare_floor_m" jsonschema:"smallest gap left along the floor, in metres"`
}

// CanCarry estimates which vehicles fit on a ship's largest cargo floor. The
// extract has no ramp or ceiling sizes, so height is not checked.
func (d *Data) CanCarry(s Ship) []Carry {
	out := []Carry{}
	for _, v := range d.Ships {
		if v.Class == s.Class || v.Length == 0 || v.Width == 0 || strings.HasPrefix(s.Class, "MISC_Hull_") { // Hull-series cargo hangs outside
			continue
		}
		best := -1.0
		for _, g := range s.CargoGrids {
			long, short := max(g.X, g.Y), min(g.X, g.Y)
			best = max(best, min(long-max(v.Length, v.Width), short-min(v.Length, v.Width)))
		}
		if best >= 0 {
			out = append(out, Carry{v.Name, v.Class, v.Length, v.Width, v.Height, round(best, 1)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Length > out[j].Length })
	return out
}
