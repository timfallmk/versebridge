package gamedata

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Kinds maps the game's item types to the names players use.
var kinds = map[string]string{
	"WeaponGun": "gun", "MissileLauncher": "missile rack", "Missile": "missile", "BombLauncher": "bomb rack", "Bomb": "bomb",
	"Shield": "shield", "PowerPlant": "power plant", "Cooler": "cooler", "QuantumDrive": "quantum drive", "JumpDrive": "jump drive",
	"Radar": "radar", "WeaponMining": "mining laser", "SalvageHead": "salvage head", "TractorBeam": "tractor beam",
	"EMP": "emp", "QuantumInterdictionGenerator": "quantum interdiction", "LifeSupportGenerator": "life support",
}

// ComponentTypes lists the component types in use, sorted.
func ComponentTypes() []string {
	var out []string
	for _, v := range kinds {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

var (
	skipShip = regexp.MustCompile(`(?i)_TEMP|Boarded|_Tier_|_Display|_TSG$|_FW_\d|^PowerSuit$|_AI_|_NPC|_Test|Dummy|Template`)
	skipItem = regexp.MustCompile(`(?i)_test|template|dummy|_AI_|_NPC|_Fake`)
)

func usable(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.Contains(name, "<=") && !strings.Contains(name, "PLACEHOLDER")
}

// The extract writes an empty object as [], which Go can't read as a struct.
// null leaves both empty structs and empty lists at their zero value.
var emptyList = regexp.MustCompile(`:\s*\[\s*\]`)

// each decodes a JSON array one element at a time, because ships.json alone is
// about 50 MB.
func each[T any](r io.Reader, fn func(T)) error {
	d := json.NewDecoder(r)
	if t, err := d.Token(); err != nil {
		return err
	} else if t != json.Delim('[') {
		return fmt.Errorf("expected a JSON array, got %v", t)
	}
	for d.More() {
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return err
		}
		var v T
		if err := json.Unmarshal(emptyList.ReplaceAll(raw, []byte(":null")), &v); err != nil {
			return err
		}
		fn(v)
	}
	_, err := d.Token()
	return err
}

type rawName struct{ Name string }

type rawPort struct {
	HardpointName   string
	ClassName       string
	Type            string
	MinSize         int
	MaxSize         int
	Editable        bool
	PortTags        []string
	RequiredTags    []string
	CompatibleTypes []struct {
		Type     string
		SubTypes []string
	}
	Loadout []rawPort
}

type rawTurret struct{ HardpointName string }

type rawShip struct {
	ClassName, Name, Career, Role, DescriptionText string
	Manufacturer                                   rawName
	Length, Width, Height                          float64
	Crew                                           int
	IsVehicle, IsGravlev, IsSpaceship, IsPowerSuit bool
	MassTotal, Cargo, Health, ShieldHp             float64
	Seating                                        struct{ TotalBeds int }
	Insurance                                      struct{ StandardClaimTime float64 }
	CargoGrids                                     []struct {
		X, Y, Z, SCU        float64
		IsExternalContainer bool
	}
	Agility               struct{ Pitch, Yaw, Roll float64 }
	FlightCharacteristics struct {
		IFCS struct{ ScmSpeed, BoostSpeedForward, MaxSpeed float64 }
	}
	Weaponry      struct{ PilotDps, TurretDps, TotalMissiles float64 }
	QuantumTravel struct{ Range, Speed, SpoolTime float64 }
	Loadout       []rawPort

	MannedTurrets, RemoteTurrets, PdcTurrets []rawTurret
}

func round(v float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(v*p) / p
}

func parseShips(r io.Reader) ([]Ship, error) {
	var out []Ship
	err := each(r, func(s rawShip) {
		if !usable(s.Name) || skipShip.MatchString(s.ClassName) {
			return
		}
		kind := "ship"
		switch {
		case s.IsPowerSuit:
			kind = "power suit"
		case s.IsGravlev:
			kind = "gravlev"
		case s.IsVehicle && !s.IsSpaceship:
			kind = "ground vehicle"
		}
		f := s.FlightCharacteristics.IFCS
		v := Ship{
			Class: s.ClassName, Name: strings.TrimSpace(s.Name), Manufacturer: s.Manufacturer.Name, Kind: kind,
			Career: s.Career, Role: s.Role, Description: strings.TrimSpace(s.DescriptionText),
			Length: s.Length, Width: s.Width, Height: s.Height, Mass: s.MassTotal, Crew: s.Crew, Beds: s.Seating.TotalBeds,
			Cargo: s.Cargo, Hull: round(s.Health, 0), Shield: round(s.ShieldHp, 0),
			PilotDPS: round(s.Weaponry.PilotDps, 0), TurretDPS: round(s.Weaponry.TurretDps, 0), MissileDmg: round(s.Weaponry.TotalMissiles, 0),
			ScmSpeed: f.ScmSpeed, BoostSpeed: f.BoostSpeedForward, MaxSpeed: f.MaxSpeed,
			Pitch: s.Agility.Pitch, Yaw: s.Agility.Yaw, Roll: s.Agility.Roll,
			QuantumRange: round(s.QuantumTravel.Range/1e9, 1), QuantumSpeed: round(s.QuantumTravel.Speed/1e6, 1), QuantumSpool: s.QuantumTravel.SpoolTime,
			ClaimMinutes: s.Insurance.StandardClaimTime,
		}
		for _, g := range s.CargoGrids {
			if !g.IsExternalContainer && g.X > 0 && g.Y > 0 {
				v.CargoGrids = append(v.CargoGrids, CargoGrid{g.X, g.Y, g.Z, g.SCU})
			}
		}
		v.Slots = slots(s)
		out = append(out, v)
	})
	// Prefer the shortest class name when variants share a name, so a plain
	// name finds the base model first.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return len(out[i].Class) < len(out[j].Class)
	})
	return out, err
}

func trimTags(in []string) []string {
	var out []string
	for _, t := range in {
		if t = strings.TrimPrefix(t, "$"); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func slots(s rawShip) []Slot {
	where := map[string]string{}
	for _, t := range s.MannedTurrets {
		where[t.HardpointName] = "crew turret"
	}
	for _, t := range s.RemoteTurrets {
		where[t.HardpointName] = "remote turret"
	}
	for _, t := range s.PdcTurrets {
		where[t.HardpointName] = "point defence"
	}
	var out []Slot
	var walk func([]rawPort, string)
	walk = func(ports []rawPort, loc string) {
		for _, p := range ports {
			loc := loc
			if w := where[p.HardpointName]; w != "" {
				loc = w
			}
			base, _, _ := strings.Cut(p.Type, ".")
			if kind := kinds[base]; kind != "" && p.ClassName != "" {
				n := Slot{Type: kind, Location: loc, MinSize: p.MinSize, MaxSize: p.MaxSize, Count: 1, Stock: p.ClassName,
					Editable: p.Editable, Tags: trimTags(p.PortTags), Required: trimTags(p.RequiredTags)}
				for _, c := range p.CompatibleTypes {
					if c.Type == base {
						n.SubTypes = c.SubTypes
					}
				}
				if i := slices.IndexFunc(out, func(o Slot) bool { return sameSlot(o, n) }); i >= 0 {
					out[i].Count++
				} else {
					out = append(out, n)
				}
			}
			walk(p.Loadout, loc)
		}
	}
	walk(s.Loadout, "")
	return out
}

func sameSlot(a, b Slot) bool {
	return a.Type == b.Type && a.Location == b.Location && a.MinSize == b.MinSize && a.MaxSize == b.MaxSize &&
		a.Stock == b.Stock && a.Editable == b.Editable && slices.Equal(a.SubTypes, b.SubTypes) &&
		slices.Equal(a.Tags, b.Tags) && slices.Equal(a.Required, b.Required)
}

type rawItem struct {
	ClassName string `json:"className"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	SubType   string `json:"subType"`
	Size      int    `json:"size"`
	Std       struct {
		Manufacturer       rawName
		DescriptionData    map[string]string
		DescriptionText    string
		Tags, RequiredTags []string
		Durability         struct{ Health float64 }
		Emission           struct{ Em struct{ Maximum float64 } }
		Weapon             struct {
			EffectiveRange float64
			Modes          []struct{ DamagePerSecond, Alpha float64 }
		}
		Ammunition      struct{ Speed float64 }
		Shield          struct{ MaxShieldHealth, MaxShieldRegen float64 }
		ResourceNetwork struct {
			Generation struct{ Power, Coolant float64 }
		}
		QuantumDrive struct {
			FuelRate     float64
			StandardJump struct{ DriveSpeed, SpoolUpTime, CooldownTime float64 }
		}
		Missile     struct{ DamageTotal, Distance float64 }
		Bomb        struct{ DamageTotal float64 }
		MissileRack struct{ MissileCount, MissileSize float64 }
		MiningLaser struct {
			PowerTransfer, OptimalRange, MaximumRange, ExtractionThroughput float64
			Modifiers                                                       struct{ Instability, Resistance, OptimalChargeWindow, OptimalChargeRate float64 }
		}
	} `json:"stdItem"`
}

func parseComponents(r io.Reader) ([]Component, error) {
	var out []Component
	err := each(r, func(x rawItem) {
		kind := kinds[x.Type]
		if kind == "" || !usable(x.Name) || skipItem.MatchString(x.ClassName) {
			return
		}
		d := x.Std
		st := map[string]float64{}
		put := func(k string, v float64, places int) {
			if v = round(v, places); v != 0 {
				st[k] = v
			}
		}
		put("health", d.Durability.Health, 0)
		put("em_max", d.Emission.Em.Maximum, 0)
		switch x.Type {
		case "WeaponGun":
			var dps, alpha float64
			for _, m := range d.Weapon.Modes {
				if m.DamagePerSecond > dps {
					dps, alpha = m.DamagePerSecond, m.Alpha
				}
			}
			put("dps", dps, 1)
			put("alpha_damage", alpha, 1)
			put("range_m", d.Weapon.EffectiveRange, 0)
			put("projectile_speed_ms", d.Ammunition.Speed, 0)
		case "Shield":
			put("shield_hp", d.Shield.MaxShieldHealth, 0)
			put("shield_regen_per_s", d.Shield.MaxShieldRegen, 0)
		case "PowerPlant":
			put("power_segments", d.ResourceNetwork.Generation.Power, 1)
		case "Cooler":
			put("cooling_segments", d.ResourceNetwork.Generation.Coolant, 1)
		case "QuantumDrive":
			j := d.QuantumDrive.StandardJump
			put("speed_mms", j.DriveSpeed/1e6, 1)
			put("spool_s", j.SpoolUpTime, 2)
			put("cooldown_s", j.CooldownTime, 1)
			put("fuel_per_gm", d.QuantumDrive.FuelRate*1e9, 3)
		case "Missile":
			put("damage", d.Missile.DamageTotal, 0)
			put("max_distance_m", d.Missile.Distance, 0)
		case "Bomb":
			put("damage", d.Bomb.DamageTotal, 0)
		case "MissileLauncher":
			put("missile_count", d.MissileRack.MissileCount, 0)
			put("missile_size", d.MissileRack.MissileSize, 0)
		case "WeaponMining":
			m := d.MiningLaser
			put("optimal_range_m", m.OptimalRange, 0)
			put("max_range_m", m.MaximumRange, 0)
			put("extraction_cscu_per_s", m.ExtractionThroughput, 1)
			put("instability_pct", m.Modifiers.Instability, 0)
			put("resistance_pct", m.Modifiers.Resistance, 0)
			put("charge_window_pct", m.Modifiers.OptimalChargeWindow, 0)
			put("charge_rate_pct", m.Modifiers.OptimalChargeRate, 0)
		}
		maker := d.Manufacturer.Name
		if maker == "" || strings.HasPrefix(maker, "Unknown") {
			maker = d.DescriptionData["Manufacturer"]
		}
		out = append(out, Component{Class: x.ClassName, Name: strings.TrimSpace(x.Name), Type: kind, Size: x.Size,
			Grade: d.DescriptionData["Grade"], Category: d.DescriptionData["Class"], Manufacturer: maker,
			Description: strings.TrimSpace(d.DescriptionText), Stats: st, SubType: x.SubType,
			Tags: trimTags(d.Tags), Required: trimTags(d.RequiredTags)})
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return len(out[i].Class) < len(out[j].Class)
	})
	return out, err
}

type rawReq struct {
	Kind, Name                        string
	QuantityScu, Quantity, MinQuality float64
	Children                          []rawReq
}

type rawBlueprint struct {
	Key          string
	Output       struct{ Name, Type, Class string }
	Availability struct {
		Default     bool
		RewardPools []struct{ Key string }
	}
	Tiers []struct {
		CraftTimeSeconds float64
		Requirements     rawReq
	}
}

func parseBlueprints(r io.Reader) ([]Blueprint, error) {
	var out []Blueprint
	err := each(r, func(b rawBlueprint) {
		if !usable(b.Output.Name) || len(b.Tiers) == 0 {
			return
		}
		v := Blueprint{Key: b.Key, Output: b.Output.Name, OutputType: b.Output.Type, CraftSeconds: b.Tiers[0].CraftTimeSeconds,
			Default: b.Availability.Default, Ingredients: []Ingredient{}}
		for _, p := range b.Availability.RewardPools {
			v.RewardPools = append(v.RewardPools, p.Key)
		}
		var walk func(rawReq, string)
		walk = func(q rawReq, part string) {
			if q.Kind == "group" {
				part = q.Name
			}
			if q.Kind == "resource" || q.Kind == "item" {
				v.Ingredients = append(v.Ingredients, Ingredient{part, q.Name, q.QuantityScu, q.Quantity, q.MinQuality})
			}
			for _, c := range q.Children {
				walk(c, part)
			}
		}
		walk(b.Tiers[0].Requirements, "")
		out = append(out, v)
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Output < out[j].Output })
	return out, err
}

type rawLocation struct {
	UUID, Name, Description, ParentUUID string
	HideInStarmap                       bool
	Type, Jurisdiction                  *rawName
	Amenities                           []struct{ Name, DisplayName string }
}

func parseLocations(r io.Reader) ([]Location, error) {
	var all []Location
	err := each(r, func(l rawLocation) {
		v := Location{ID: l.UUID, Name: strings.TrimSpace(l.Name), Parent: l.ParentUUID}
		if usable(l.Description) {
			v.Description = strings.TrimSpace(l.Description)
		}
		if l.Type != nil {
			v.Type = l.Type.Name
		}
		if l.Jurisdiction != nil {
			v.Jurisdiction = l.Jurisdiction.Name
		}
		for _, a := range l.Amenities {
			n := a.DisplayName
			if !usable(n) {
				n = a.Name
			}
			if usable(n) && !slices.Contains(v.Amenities, n) {
				v.Amenities = append(v.Amenities, n)
			}
		}
		all = append(all, v)
	})
	byID := map[string]Location{}
	for _, l := range all {
		byID[l.ID] = l
	}
	var out []Location
	for _, l := range all {
		if !usable(l.Name) {
			continue
		}
		seen := map[string]bool{l.ID: true}
		for p := l.Parent; p != "" && !seen[p]; p = byID[p].Parent {
			seen[p] = true
			if usable(byID[p].Name) {
				l.Path = append([]string{byID[p].Name}, l.Path...)
			}
		}
		out = append(out, l)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}
