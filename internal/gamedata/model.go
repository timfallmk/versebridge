// Package gamedata provides Star Citizen reference data (ships, components,
// blueprints and locations) from the community's extract of the game files.
package gamedata

// Ship is a flyable or drivable vehicle. Speeds are m/s, turn rates deg/s,
// dimensions metres and cargo SCU.
type Ship struct {
	Class        string      `json:"class"`
	Name         string      `json:"name"`
	Manufacturer string      `json:"manufacturer,omitempty"`
	Kind         string      `json:"kind"`
	Career       string      `json:"career,omitempty"`
	Role         string      `json:"role,omitempty"`
	Description  string      `json:"description,omitempty"`
	Length       float64     `json:"length_m"`
	Width        float64     `json:"width_m"`
	Height       float64     `json:"height_m"`
	Mass         float64     `json:"mass_kg,omitempty"`
	Crew         int         `json:"crew,omitempty"`
	Beds         int         `json:"beds,omitempty"`
	Cargo        float64     `json:"cargo_scu"`
	CargoGrids   []CargoGrid `json:"cargo_grids,omitempty"`
	Hull         float64     `json:"hull_hp,omitempty"`
	Shield       float64     `json:"shield_hp,omitempty"`
	PilotDPS     float64     `json:"pilot_dps,omitempty"`
	TurretDPS    float64     `json:"turret_dps,omitempty"`
	MissileDmg   float64     `json:"missile_damage,omitempty"`
	ScmSpeed     float64     `json:"scm_speed,omitempty"`
	BoostSpeed   float64     `json:"boost_speed,omitempty"`
	MaxSpeed     float64     `json:"max_speed,omitempty"`
	Pitch        float64     `json:"pitch,omitempty"`
	Yaw          float64     `json:"yaw,omitempty"`
	Roll         float64     `json:"roll,omitempty"`
	QuantumRange float64     `json:"quantum_range_gm,omitempty"`
	QuantumSpeed float64     `json:"quantum_speed_mms,omitempty"`
	QuantumSpool float64     `json:"quantum_spool_s,omitempty"`
	ClaimMinutes float64     `json:"insurance_claim_min,omitempty"`
	Slots        []Slot      `json:"slots,omitempty"`
}

// CargoGrid is one cargo area in metres.
type CargoGrid struct {
	X   float64 `json:"x_m"`
	Y   float64 `json:"y_m"`
	Z   float64 `json:"z_m"`
	SCU float64 `json:"scu"`
}

// Slot is a group of identical hardpoints and what they hold by default.
type Slot struct {
	Type     string   `json:"type"`
	Location string   `json:"location,omitempty"`
	MinSize  int      `json:"min_size"`
	MaxSize  int      `json:"max_size"`
	Count    int      `json:"count"`
	Stock    string   `json:"stock"`
	Editable bool     `json:"editable"`
	SubTypes []string `json:"sub_types,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Required []string `json:"required_tags,omitempty"`
}

// Component is a ship weapon or system.
type Component struct {
	Class        string             `json:"class"`
	Name         string             `json:"name"`
	Type         string             `json:"type"`
	Size         int                `json:"size"`
	Grade        string             `json:"grade,omitempty"`
	Category     string             `json:"category,omitempty"`
	Manufacturer string             `json:"manufacturer,omitempty"`
	Description  string             `json:"description,omitempty"`
	Stats        map[string]float64 `json:"stats,omitempty"`
	SubType      string             `json:"sub_type,omitempty"`
	Tags         []string           `json:"tags,omitempty"`
	Required     []string           `json:"required_tags,omitempty"`
}

// Blueprint is a crafting recipe.
type Blueprint struct {
	Key          string       `json:"key"`
	Output       string       `json:"output"`
	OutputType   string       `json:"output_type,omitempty"`
	CraftSeconds float64      `json:"craft_seconds,omitempty"`
	Default      bool         `json:"known_by_default"`
	RewardPools  []string     `json:"reward_pools,omitempty"`
	Ingredients  []Ingredient `json:"ingredients"`
}

// Ingredient is one part of a recipe.
type Ingredient struct {
	Part       string  `json:"part,omitempty"`
	Name       string  `json:"name"`
	SCU        float64 `json:"scu,omitempty"`
	Quantity   float64 `json:"quantity,omitempty"`
	MinQuality float64 `json:"min_quality,omitempty"`
}

// Location is a place on the star map.
type Location struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Type         string   `json:"type,omitempty"`
	Parent       string   `json:"parent_id,omitempty"`
	Path         []string `json:"path,omitempty"`
	Description  string   `json:"description,omitempty"`
	Jurisdiction string   `json:"jurisdiction,omitempty"`
	Amenities    []string `json:"amenities,omitempty"`
}

// Data is one complete snapshot.
type Data struct {
	Format     int         `json:"format"`
	Version    string      `json:"game_version"`
	Commit     string      `json:"commit"`
	Ships      []Ship      `json:"ships"`
	Components []Component `json:"components"`
	Blueprints []Blueprint `json:"blueprints"`
	Locations  []Location  `json:"locations"`
}
