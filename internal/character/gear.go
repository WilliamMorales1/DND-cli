package character

import (
	"fmt"
	"slices"

	"dnd/internal/dice"
	"dnd/internal/rules"
)

// Kit hands the gear rules what they read from the character.
func (c *Character) Kit() *rules.Kit {
	k := &rules.Kit{Edition: c.Edition(), Class: c.Class, Species: c.Species, Level: c.Level,
		Str: c.Abilities[STR], Features: c.Features, Masteries: c.Masteries,
		ArmorProfs: c.Profs.Armor, WeaponProfs: c.Profs.Weapons,
		Equipped: c.Equipped, Inventory: c.Inventory, Attuned: c.Attuned,
		Custom: c.CustomArmor, ACBonus: c.ACBonus, SaveBonus: c.SaveBonus}
	for a := range k.Mods {
		k.Mods[a] = c.Mod(Ability(a))
	}
	return k
}

// ArmorClass prefers the sheet's ac, for sources the rules data can't know.
func (c *Character) ArmorClass() int {
	if c.AC != 0 {
		return c.AC
	}
	return c.Kit().AC()
}

func (c *Character) EffectiveSpeed() string { return c.Kit().Speed(c.Speed) }

// CheckMod is an ability check modifier, including boons such as a Luckstone.
func (c *Character) CheckMod(a Ability) int { return c.Mod(a) + c.Kit().CheckBonus() }

// RollMode folds armor penalties into the asked-for mode and says why.
func (c *Character) RollMode(a Ability, stealth bool, asked dice.Mode) (dice.Mode, []string) {
	why := c.Kit().Disadvantage(rules.Abilities[a], stealth)
	if len(why) == 0 {
		return asked, nil
	}
	return asked.With(dice.Disadvantage), why
}

// AllAttacks is the sheet's attacks plus those derived from weapons and cantrips; a sheet attack replaces a derived one of the same name.
func (c *Character) AllAttacks() []Attack {
	k := c.Kit()
	derived := k.WeaponAttacks()
	var casting Ability
	if sc := c.Spellcasting; sc != nil {
		casting = sc.Ability
		derived = append(derived, k.CantripAttacks(sc.cantripNames())...)
	}
	out := slices.Clone(c.Attacks)
	have := map[string]bool{}
	for _, a := range out {
		have[squash(a.Name)] = true
	}
	for _, r := range derived {
		if have[squash(r.Name)] {
			continue
		}
		have[squash(r.Name)] = true
		a := Attack{Name: r.Name, Ability: casting, Damage: r.Damage, Magic: r.Magic, NoMod: r.NoMod, Count: r.Count,
			hit: r.Hit, weapon: r.Weapon, untrained: r.Untrained, Tags: r.Tags}
		if ab, ok := ParseAbility(r.Ability); ok {
			a.Ability = ab
		}
		if s, ok := ParseAbility(r.Save); ok {
			a.Save = &s
		}
		out = append(out, a)
	}
	return out
}

func (c *Character) FindAttack(query string) (Attack, error) {
	atks := c.AllAttacks()
	i, err := Lookup(atks, func(a Attack) string { return a.Name }, query)
	if err != nil {
		return Attack{}, fmt.Errorf("attack %q: %w", query, err)
	}
	return atks[i], nil
}
