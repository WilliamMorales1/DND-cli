package character

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"dnd/internal/fivetools"
)

type Spell struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
}

// SpellList is a fixed group of spells, e.g. domain spells.
type SpellList struct {
	Source string  `json:"source"`
	Spells []Spell `json:"spells"`
}

type Spellcasting struct {
	Class     string      `json:"class,omitempty"` // prepared spells must be on this class's list
	Ability   Ability     `json:"ability"`
	MaxLevel  int         `json:"max_level,omitzero"`
	PrepLimit int         `json:"prep_limit,omitzero"`
	Cantrips  []string    `json:"cantrips,omitempty"`
	Fixed     []SpellList `json:"fixed,omitempty"`
	Prepared  []Spell     `json:"prepared,omitempty"`
}

// noAbility marks a sheet that leaves the casting ability to the rules data.
const noAbility Ability = -1

// spellcastingJSON is Spellcasting with an optional ability.
type spellcastingJSON struct {
	Class     string      `json:"class,omitempty"`
	Ability   *Ability    `json:"ability,omitzero"`
	MaxLevel  int         `json:"max_level,omitzero"`
	PrepLimit int         `json:"prep_limit,omitzero"`
	Cantrips  []string    `json:"cantrips,omitempty"`
	Fixed     []SpellList `json:"fixed,omitempty"`
	Prepared  []Spell     `json:"prepared,omitempty"`
}

func (s *Spellcasting) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var j spellcastingJSON
	if err := json.UnmarshalDecode(dec, &j); err != nil {
		return err
	}
	a := noAbility
	if j.Ability != nil {
		a = *j.Ability
	}
	*s = Spellcasting{j.Class, a, j.MaxLevel, j.PrepLimit, j.Cantrips, j.Fixed, j.Prepared}
	return nil
}

func (s *Spellcasting) MarshalJSONTo(enc *jsontext.Encoder) error {
	j := spellcastingJSON{s.Class, nil, s.MaxLevel, s.PrepLimit, s.Cantrips, s.Fixed, s.Prepared}
	if s.Ability != noAbility {
		j.Ability = &s.Ability
	}
	return json.MarshalEncode(enc, &j)
}

// spellItem is a magic item whose "+N" boosts spellcasting while attuned.
type spellItem struct {
	name       string
	attackOnly bool // spell attacks only, not save DC
}

var spellItems = []spellItem{
	{"Fate Dealer's Deck", false},
	{"Rod of the Pact Keeper", false},
	{"Amulet of the Devout", false},
	{"Arcane Grimoire", false},
	{"All-Purpose Tool", false},
	{"Moon Sickle", false},
	{"Bloodwell Vial", false},
	{"Rhythm-Maker's Drum", false},
	{"Wand of the War Mage", true},
}

var plusN = regexp.MustCompile(`\+(\d+)`)

// SpellBonus is an attuned item adding to spell attacks and, unless AttackOnly, save DC.
type SpellBonus struct {
	Item       string
	N          int
	AttackOnly bool
}

// SpellBonuses reads attuned items, so attuning a different deck changes the numbers.
func (c *Character) SpellBonuses() []SpellBonus {
	var out []SpellBonus
	for _, item := range c.Attuned {
		i := slices.IndexFunc(spellItems, func(s spellItem) bool { return strings.Contains(squash(item), squash(s.name)) })
		m := plusN.FindStringSubmatch(item)
		if i < 0 || m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		out = append(out, SpellBonus{item, n, spellItems[i].attackOnly})
	}
	return out
}

func (c *Character) spellItemBonus(attack bool) int {
	total := 0
	for _, b := range c.SpellBonuses() {
		if attack || !b.AttackOnly {
			total += b.N
		}
	}
	return total
}

func (c *Character) SpellAttack() int {
	return c.Prof() + c.Mod(c.Spellcasting.Ability) + c.spellItemBonus(true)
}

func hasSpell(spells []Spell, name string) bool {
	return slices.ContainsFunc(spells, func(s Spell) bool { return strings.EqualFold(s.Name, name) })
}

func (sc *Spellcasting) isFixed(name string) bool {
	return slices.ContainsFunc(sc.Fixed, func(l SpellList) bool { return hasSpell(l.Spells, name) })
}

func (sc *Spellcasting) Prepare(spell *fivetools.Entry) error {
	switch {
	case spell.Level == 0:
		return fmt.Errorf("%s is a cantrip", spell.Name)
	case spell.Level > sc.MaxLevel:
		return fmt.Errorf("%s is %s level; highest slot is %s", spell.Name, fivetools.Ordinal(spell.Level), fivetools.Ordinal(sc.MaxLevel))
	case len(spell.Classes) > 0 && !slices.Contains(spell.Classes, sc.Class):
		return fmt.Errorf("%s is not on the %s spell list (%s)", spell.Name, sc.Class, strings.Join(spell.Classes, ", "))
	case sc.isFixed(spell.Name):
		return fmt.Errorf("%s is always prepared", spell.Name)
	case hasSpell(sc.Prepared, spell.Name):
		return fmt.Errorf("%s is already prepared", spell.Name)
	case len(sc.Prepared) >= sc.PrepLimit:
		return fmt.Errorf("already %d/%d prepared; unprepare one first", len(sc.Prepared), sc.PrepLimit)
	}
	sc.Prepared = append(sc.Prepared, Spell{Name: spell.Name, Level: spell.Level})
	slices.SortFunc(sc.Prepared, func(a, b Spell) int {
		return cmp.Or(cmp.Compare(a.Level, b.Level), strings.Compare(a.Name, b.Name))
	})
	return nil
}

// cantripNames lists known cantrips: chosen ones, then level-0 fixed spells.
func (sc *Spellcasting) cantripNames() []string {
	out := slices.Clone(sc.Cantrips)
	for _, l := range sc.Fixed {
		for _, sp := range l.Spells {
			if sp.Level == 0 && !slices.Contains(out, sp.Name) {
				out = append(out, sp.Name)
			}
		}
	}
	return out
}
