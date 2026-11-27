// Package rules holds embedded mechanics for official and wiki character options of both editions.
package rules

import (
	_ "embed"
	"encoding/json/v2"
	"regexp"
	"strings"
	"sync"
)

//go:generate go run ./gen -o data.json

// Edition names a ruleset: "5e" (2014) or "5.5e" (2024).
type Edition = string

const (
	E2014 Edition = "5e"
	E2024 Edition = "5.5e"
)

// Data is the whole embedded rules set.
type Data struct {
	Classes     []*Class      `json:"classes"`
	Subclasses  []*Subclass   `json:"subclasses"`
	Species     []*Species    `json:"species"`
	Backgrounds []*Background `json:"backgrounds"`
	Feats       []*Feat       `json:"feats"`
	Weapons     []*Weapon     `json:"weapons"`
	Cantrips    []*Cantrip    `json:"cantrips"`
}

// Common is shared by every option kind.
type Common struct {
	Name    string  `json:"name"`
	Edition Edition `json:"edition"`
	Source  string  `json:"source"`
	// Aliases are extra lookup names, e.g. "Fire Genasi" for "Genasi (Fire)".
	Aliases []string `json:"aliases,omitempty"`
}

// Grants are mechanics any option can give.
type Grants struct {
	Features   []Feature  `json:"features,omitempty"`
	Resources  []Resource `json:"resources,omitempty"`
	Spells     []Spell    `json:"spells,omitempty"`
	Cantrips   []Gained   `json:"cantrips,omitempty"`
	Skills     []string   `json:"skills,omitempty"`
	Armor      []string   `json:"armor,omitempty"`
	Weapons    []string   `json:"weapons,omitempty"`
	Tools      []string   `json:"tools,omitempty"`
	Languages  []string   `json:"languages,omitempty"`
	Feats      []string   `json:"feats,omitempty"`
	Darkvision int        `json:"darkvision,omitzero"`
	// DarkvisionBonus extends existing darkvision, or grants it when absent.
	DarkvisionBonus int  `json:"darkvision_bonus,omitzero"`
	HPPerLevel      int  `json:"hp_per_level,omitzero"`
	InitProf        bool `json:"init_prof,omitzero"`
}

// Feature is a named trait gained at a level.
type Feature struct {
	Name  string `json:"name"`
	Level int    `json:"level,omitzero"`
}

// Gained is a name gained at a level.
type Gained = Feature

// Spell is an always-prepared or innate spell gained at a character or class level.
type Spell struct {
	Name       string `json:"name"`
	SpellLevel int    `json:"spell_level"`
	Level      int    `json:"level,omitzero"`
	// Daily marks innate casts that need their own once-per-rest resource.
	Daily bool `json:"daily,omitzero"`
}

// Resource is a limited-use pool. Max is per level (index 0 = level 1) or Uses.
type Resource struct {
	Name  string `json:"name"`
	Level int    `json:"level,omitzero"`
	Max   []int  `json:"max,omitempty"`
	// Uses is "prof", an ability ("WIS"), "level", or "N*level" when Max is empty.
	Uses  string   `json:"uses,omitempty"`
	Reset string   `json:"reset"`
	Dice  []string `json:"dice,omitempty"` // per level, like Max
	// ShortAt is the level from which a long-rest resource also resets on a short rest.
	ShortAt int `json:"short_at,omitzero"`
}

// Class is a base class.
type Class struct {
	Common
	Grants
	HitDie  int      `json:"hd"`
	Saves   []string `json:"saves"`
	Caster  string   `json:"caster,omitempty"` // full, half, artificer, third, pact
	Ability string   `json:"ability,omitempty"`
	// Slots is spell slots per level then slot level; pact casters use one entry per level.
	Slots    [][]int `json:"slots,omitempty"`
	Cantrips []int   `json:"cantrips_known,omitempty"`
	Prepared []int   `json:"prepared,omitempty"`
	// PrepDiv is the divisor in "ability mod + level / PrepDiv" prep formulas; 0 uses Prepared.
	PrepDiv       int `json:"prep_div,omitzero"`
	SubclassLevel int `json:"subclass_level,omitzero"`
}

// Subclass belongs to one class.
type Subclass struct {
	Common
	Grants
	Short    string  `json:"short,omitempty"`
	Class    string  `json:"class"`
	Caster   string  `json:"caster,omitempty"`
	Ability  string  `json:"ability,omitempty"`
	Slots    [][]int `json:"slots,omitempty"`
	Cantrips []int   `json:"cantrips_known,omitempty"`
	Prepared []int   `json:"prepared,omitempty"`
}

// Species is a species, race, subrace, or lineage.
type Species struct {
	Common
	Grants
	Speed string `json:"speed,omitempty"`
	Size  string `json:"size,omitempty"`
}

// Background is a character background.
type Background struct {
	Common
	Grants
}

// Feat is a feat.
type Feat struct {
	Common
	Grants
	Category string `json:"category,omitempty"`
}

//go:embed data.json
var raw []byte

var load = sync.OnceValue(func() *Data {
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		panic("rules: bad embedded data: " + err.Error())
	}
	return &d
})

// All returns the embedded rules.
func All() *Data { return load() }

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// Key folds a name for lookup: case, punctuation, and word order of "X (Y)" vs "Y X".
func Key(s string) string {
	return strings.Trim(nonWord.ReplaceAllString(strings.ToLower(s), " "), " ")
}

func names(c *Common) []string {
	out := append([]string{c.Name}, c.Aliases...)
	// "Genasi (Fire)" also answers to "Fire Genasi".
	if i := strings.Index(c.Name, " ("); i > 0 && strings.HasSuffix(c.Name, ")") {
		out = append(out, c.Name[i+2:len(c.Name)-1]+" "+c.Name[:i])
	}
	return out
}

func find[T interface{ common() *Common }](list []T, ed Edition, name string, ok func(T) bool) (T, bool) {
	var zero T
	try := func(n string) (T, bool) {
		k := Key(n)
		var other T
		found := false
		for _, it := range list {
			if ok != nil && !ok(it) {
				continue
			}
			for _, alias := range names(it.common()) {
				if Key(alias) != k {
					continue
				}
				if it.common().Edition == ed {
					return it, true
				}
				if !found {
					other, found = it, true
				}
			}
		}
		return other, found
	}
	if it, ok := try(name); ok {
		return it, true
	}
	// "Draconic Bloodline (Brass)" is the subclass plus a choice.
	if i := strings.Index(name, " ("); i > 0 {
		return try(name[:i])
	}
	return zero, false
}

func (c *Common) common() *Common { return c }

// FindClass returns the class named name, preferring edition ed.
func FindClass(ed Edition, name string) (*Class, bool) {
	return find(All().Classes, ed, name, nil)
}

// FindSubclass returns class's subclass named name, preferring edition ed.
func FindSubclass(ed Edition, class, name string) (*Subclass, bool) {
	return find(All().Subclasses, ed, name, func(s *Subclass) bool { return Key(s.Class) == Key(class) })
}

// FindSpecies returns the species named name, preferring edition ed.
func FindSpecies(ed Edition, name string) (*Species, bool) {
	return find(All().Species, ed, name, nil)
}

// FindBackground returns the background named name, preferring edition ed.
func FindBackground(ed Edition, name string) (*Background, bool) {
	return find(All().Backgrounds, ed, name, nil)
}

// FindFeat returns the feat named name, preferring edition ed.
func FindFeat(ed Edition, name string) (*Feat, bool) {
	return find(All().Feats, ed, name, nil)
}
