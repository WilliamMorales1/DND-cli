package main

import (
	"path/filepath"
	"slices"
	"strings"

	"dnd/internal/rules"
)

var weaponProps = map[string]string{
	"2H": "two-handed", "A": "ammunition", "F": "finesse", "H": "heavy", "L": "light",
	"LD": "loading", "R": "reach", "S": "special", "T": "thrown", "V": "versatile",
	"BF": "burst fire", "RLD": "reload",
}

var damageTypes = map[string]string{
	"B": "bludgeoning", "P": "piercing", "S": "slashing", "N": "necrotic", "R": "radiant",
	"F": "fire", "C": "cold", "L": "lightning", "O": "force", "I": "poison", "Y": "psychic", "T": "thunder", "A": "acid",
}

func beforePipe(v any) string {
	if o, ok := v.(obj); ok {
		v = o["uid"]
	}
	s, _, _ := strings.Cut(str(v), "|")
	return s
}

func (t *tools) buildWeapons() ([]*rules.Weapon, error) {
	o, err := readJSON(filepath.Join(t.dir, "items-base.json"))
	if err != nil {
		return nil, err
	}
	var out []*rules.Weapon
	for _, x := range list(o["baseitem"]) {
		x := x.(obj)
		if x["weaponCategory"] == nil || str(x["dmg1"]) == "" {
			continue
		}
		w := &rules.Weapon{
			Common:     t.common(x),
			Martial:    x["weaponCategory"] == "martial",
			Ranged:     beforePipe(x["type"]) == "R",
			Damage:     str(x["dmg1"]),
			Versatile:  str(x["dmg2"]),
			DamageType: damageTypes[str(x["dmgType"])],
			Range:      str(x["range"]),
		}
		for _, p := range list(x["property"]) {
			if n := weaponProps[beforePipe(p)]; n != "" && n != "versatile" {
				w.Props = append(w.Props, n)
			}
		}
		if m := list(x["mastery"]); len(m) > 0 {
			w.Mastery = beforePipe(m[0])
		}
		out = append(out, w)
	}
	slices.SortFunc(out, func(a, b *rules.Weapon) int { return strings.Compare(a.Name+a.Source, b.Name+b.Source) })
	return out, nil
}

var abilityAbbr = map[string]string{
	"strength": "STR", "dexterity": "DEX", "constitution": "CON",
	"intelligence": "INT", "wisdom": "WIS", "charisma": "CHA",
}

// cantripTiers are the character levels where cantrip damage grows.
var cantripTiers = []string{"1", "5", "11", "17"}

func (t *tools) buildCantrips() ([]*rules.Cantrip, error) {
	files, _ := filepath.Glob(filepath.Join(t.dir, "spells", "spells-*.json"))
	var out []*rules.Cantrip
	for _, f := range files {
		o, err := readJSON(f)
		if err != nil {
			return nil, err
		}
	spells:
		for _, s := range list(o["spell"]) {
			s := s.(obj)
			if n, _ := num(s["level"]); n != 0 {
				continue
			}
			c := &rules.Cantrip{Common: t.common(s)}
			if sv := list(s["savingThrow"]); len(sv) > 0 {
				c.Save = abilityAbbr[str(sv[0])]
			}
			if a := list(s["spellAttack"]); len(a) > 0 {
				c.Attack = map[string]string{"M": "melee", "R": "ranged"}[str(a[0])]
			}
			if c.Save == "" && c.Attack == "" {
				continue
			}
			scaling := list(s["scalingLevelDice"])
			if sd, ok := s["scalingLevelDice"].(obj); ok {
				scaling = []any{sd}
			}
			// Eldritch Blast grows in beams, not dice.
			if c.Name == "Eldritch Blast" {
				c.Beams = true
				c.Damage = []rules.CantripDamage{{Label: "force damage", Dice: []string{"1d10", "1d10", "1d10", "1d10"}}}
			}
			for _, sd := range scaling {
				sd := sd.(obj)
				sc, _ := sd["scaling"].(obj)
				d := rules.CantripDamage{Label: strings.ToLower(str(sd["label"]))}
				for _, tier := range cantripTiers {
					if str(sc[tier]) == "" {
						continue spells // weapon-rider cantrips start at level 5
					}
					d.Dice = append(d.Dice, str(sc[tier]))
				}
				c.Damage = append(c.Damage, d)
			}
			if len(c.Damage) > 0 {
				out = append(out, c)
			}
		}
	}
	slices.SortFunc(out, func(a, b *rules.Cantrip) int { return strings.Compare(a.Name+a.Source, b.Name+b.Source) })
	return out, nil
}
