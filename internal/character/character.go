// Package character is a D&D character sheet: stats, gear, resources, spells, and the saved file.
package character

import (
	"time"

	"dnd/internal/dice"
	"dnd/internal/rules"
)

type Attack struct {
	Name    string    `json:"name"`
	Ability Ability   `json:"ability"`
	Damage  dice.Dice `json:"damage"`            // without the ability modifier
	Magic   int       `json:"magic,omitzero"`    // enhancement, added to to-hit and damage
	Extra   dice.Dice `json:"extra,omitzero"`    // extra dice rolled alongside, e.g. radiant; zero = none
	NoMod   bool      `json:"no_mod,omitzero"`   // don't add the ability modifier to damage (most leveled spells)
	Save    *Ability  `json:"save,omitzero"`     // if set, no attack roll: target saves vs DC 8 + prof + mod
	AutoHit bool      `json:"auto_hit,omitzero"` // no attack roll and no save, e.g. Magic Missile
	Uses    string    `json:"uses,omitempty"`    // resource spent once per use
	Count   int       `json:"count,omitzero"`    // rolls per use (e.g. Scorching Ray rays); 0 means 1
	// Derived attacks only.
	hit       int // extra to-hit, e.g. Archery
	weapon    bool
	untrained bool
	Tags      []string `json:"-"`
}

// Character is one sheet plus its play state, stored in one file per character.
type Character struct {
	Name         string            `json:"name"`
	Version      string            `json:"version,omitempty"` // "5e" or "5.5e" (default): picks embedded rules
	Class        string            `json:"class"`             // class name only; ranks 5etools search results
	Subclass     string            `json:"subclass,omitempty"`
	Species      string            `json:"species,omitempty"`
	Background   string            `json:"background,omitempty"`
	Archetype    string            `json:"archetype,omitempty"` // one-line personality for roleplay
	Level        int               `json:"level"`
	Abilities    Scores            `json:"abilities"`
	SaveProfs    Set[Ability]      `json:"save_profs,omitzero"`
	SaveBonus    int               `json:"save_bonus,omitzero"` // replaces derived save bonuses (Aura of Protection, Ring of Protection, ...)
	SkillProfs   Set[Skill]        `json:"skill_profs,omitzero"`
	AC           int               `json:"ac,omitzero"`       // overrides derived AC
	ACBonus      int               `json:"ac_bonus,omitzero"` // replaces derived AC bonuses (Defense, Ring of Protection, ...)
	CustomArmor  []rules.Armor     `json:"custom_armor,omitempty"`
	Speed        string            `json:"speed,omitempty"`
	InitProf     bool              `json:"init_prof,omitzero"` // add proficiency bonus to initiative, e.g. Alert
	MaxHP        int               `json:"max_hp,omitzero"`
	Attacks      []Attack          `json:"attacks,omitempty"`
	Resources    []*Resource       `json:"resources,omitempty"`
	Spellcasting *Spellcasting     `json:"spellcasting,omitzero"` // nil for non-casters
	Profs        Proficiencies     `json:"profs,omitzero"`
	Masteries    []string          `json:"masteries,omitempty"`
	Features     []string          `json:"features,omitempty"`
	Notes        map[string]string `json:"notes,omitempty"` // shown only by "note", keyed by item, spell, attack, or feature name
	HP           int               `json:"hp"`              // always written: absent means full on load
	Gold         int               `json:"gold,omitzero"`
	Attuned      []string          `json:"attuned,omitempty"`
	Equipped     []string          `json:"equipped,omitempty"`
	Inventory    []string          `json:"inventory,omitempty"`
	Thrown       []string          `json:"thrown,omitempty"` // thrown or used, not held: no attacks; lose drops them for good
	path         string
	modTime      time.Time
	base         *Character // sheet as written, before derive; saves go through it
}

type Proficiencies struct {
	Armor     []string `json:"armor,omitempty"`
	Weapons   []string `json:"weapons,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Languages []string `json:"languages,omitempty"`
}

func abilityMod(score int) int { return score/2 - 5 }

func (c *Character) Prof() int { return 2 + (max(c.Level, 1)-1)/4 }

func (c *Character) Mod(a Ability) int { return abilityMod(c.Abilities[a]) }

func (c *Character) Init() int {
	if c.InitProf {
		return c.CheckMod(DEX) + c.Prof()
	}
	return c.CheckMod(DEX)
}

func (c *Character) SpellDC(a Ability) int {
	dc := 8 + c.Prof() + c.Mod(a)
	if c.isCastingAbility(a) {
		dc += c.spellItemBonus(false)
	}
	return dc
}

// isCastingAbility stands in for "is a spell": sheets don't tag attacks as spells.
func (c *Character) isCastingAbility(a Ability) bool {
	return c.Spellcasting != nil && c.Spellcasting.Ability == a
}

func (c *Character) SaveMod(a Ability) int {
	m := c.Mod(a) + c.Kit().SaveBonuses().Total()
	if c.SaveProfs.Has(a) {
		m += c.Prof()
	}
	return m
}

func (c *Character) SkillMod(s Skill) int {
	m := c.CheckMod(s.Ability())
	if c.SkillProfs.Has(s) {
		m += c.Prof()
	}
	return m
}

func (c *Character) ToHit(atk Attack) int {
	hit := c.Mod(atk.Ability) + atk.Magic + atk.hit
	if !atk.untrained {
		hit += c.Prof()
	}
	if !atk.weapon && c.isCastingAbility(atk.Ability) {
		hit += c.spellItemBonus(true)
	}
	return hit
}

func (c *Character) DamageBonus(atk Attack) int {
	if atk.NoMod {
		return atk.Magic
	}
	return atk.Magic + c.Mod(atk.Ability)
}

func (c *Character) Damage(n int) {
	c.HP = max(c.HP-n, 0)
}

func (c *Character) Heal(n int) {
	c.HP = min(c.HP+n, c.MaxHP)
}
