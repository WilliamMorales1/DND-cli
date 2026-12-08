package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"dnd/internal/character"
	"dnd/internal/dice"
	"dnd/internal/fivetools"
	"dnd/internal/wrap"
	"golang.org/x/term"
)

// termStyle returns the wrap width and whether ANSI bold is safe for stdout.
func termStyle() (width int, bold bool) {
	f, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return 80, false
	}
	if w, _, err := term.GetSize(int(f.Fd())); err == nil {
		return min(w-2, 100), true
	}
	return 80, true
}

func star(b bool) string {
	if b {
		return "*"
	}
	return " "
}

func printSheet(w io.Writer, c *character.Character) {
	fmt.Fprintf(w, "%s — level %d %s\n", c.Name, c.Level, strings.Join(nonEmpty(c.Class, c.Subclass), " "))
	if d := nonEmpty(c.Species, c.Background); len(d) > 0 {
		fmt.Fprintf(w, "  %s\n", strings.Join(d, ", "))
	}
	if c.Archetype != "" {
		fmt.Fprintf(w, "  %s\n", c.Archetype)
	}
	fmt.Fprintf(w, "  HP %d/%d   AC %d   Prof %+d   Init %+d   Speed %s\n",
		c.HP, c.MaxHP, c.ArmorClass(), c.Prof(), c.Init(), c.EffectiveSpeed())
	printArmor(w, c)
	if sb := c.Kit().SaveBonuses(); len(sb) > 0 {
		fmt.Fprintf(w, "  Abilities (saves include %s):\n", sb)
	} else {
		fmt.Fprintln(w, "  Abilities:")
	}
	var items []string
	for a := range character.NumAbilities {
		items = append(items, fmt.Sprintf("%v %2d (%+d)  save %+d%s",
			a, c.Abilities[a], c.Mod(a), c.SaveMod(a), star(c.SaveProfs.Has(a))))
	}
	printColumns(w, items)
	fmt.Fprintln(w, "  Skills (* = proficient):")
	items = items[:0]
	for s := range character.NumSkills {
		items = append(items, fmt.Sprintf("%-16v %+d%s", s, c.SkillMod(s), star(c.SkillProfs.Has(s))))
	}
	printColumns(w, items)
	if sc := c.Spellcasting; sc != nil {
		fmt.Fprintf(w, "  Spellcasting (%v): %s\n", sc.Ability, spellSummary(c))
	}
	if atks := c.AllAttacks(); len(atks) > 0 {
		fmt.Fprintln(w, "  Attacks:")
		for _, atk := range atks {
			switch {
			case atk.AutoHit:
				fmt.Fprintf(w, "    %-24s auto-hit", atk.Name)
			case atk.Save != nil:
				fmt.Fprintf(w, "    %-24s DC %d %v save", atk.Name, c.SpellDC(atk.Ability), *atk.Save)
			default:
				fmt.Fprintf(w, "    %-24s to-hit %+d", atk.Name, c.ToHit(atk))
			}
			fmt.Fprintf(w, "  dmg %v", atk.Damage.Plus(c.DamageBonus(atk)))
			if atk.Extra != (dice.Dice{}) {
				fmt.Fprintf(w, " + %v", atk.Extra)
			}
			if atk.Count > 1 {
				fmt.Fprintf(w, "  x%d", atk.Count)
			}
			if atk.Uses != "" {
				fmt.Fprintf(w, "  [uses %s]", atk.Uses)
			}
			if atk.Damage.Floor != 0 || atk.Damage.Reroll != 0 {
				fmt.Fprintf(w, " (1-2: %s)", map[bool]string{true: "reroll", false: "count as 3"}[atk.Damage.Reroll != 0])
			}
			if len(atk.Tags) > 0 {
				fmt.Fprintf(w, "  %s", strings.Join(atk.Tags, ", "))
			}
			fmt.Fprintln(w)
		}
	}
	printResources(w, c)
	printList(w, "Weapon masteries", c.Kit().MasteryList())
	printList(w, "Features", c.Features)
	fmt.Fprintf(w, "  Gold: %d gp", c.Gold)
	fmt.Fprintln(w)
}

func printInventory(w io.Writer, c *character.Character) {
	fmt.Fprintf(w, "  Gold: %d gp\n", c.Gold)
	printList(w, "Attuned", c.Attuned)
	printList(w, "Equipped", c.Equipped)
	printList(w, "Inventory", c.Inventory)
	printList(w, "Thrown/used", c.Thrown)
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func printList(w io.Writer, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "  %s:\n", title)
	printColumns(w, items)
}

// printColumns lays items out in as many columns as the terminal fits.
func printColumns(w io.Writer, items []string) {
	width, _ := termStyle()
	wrap.Columns(w, items, 4, width)
}

func printWhy(w io.Writer, why []string) {
	for _, s := range why {
		fmt.Fprintf(w, "  (%s)\n", s)
	}
}

func printArmor(w io.Writer, c *character.Character) {
	k := c.Kit()
	summary, notes := k.ArmorLines()
	if summary == "" {
		return
	}
	fmt.Fprintf(w, "  Armor: %s\n", summary)
	if ac := k.AC(); c.AC != 0 && c.AC != ac {
		notes = append(notes, fmt.Sprintf("sheet ac %d overrides derived AC %d", c.AC, ac))
	}
	for _, n := range notes {
		fmt.Fprintf(w, "    %s\n", n)
	}
}

func printResources(w io.Writer, c *character.Character) {
	if len(c.Resources) == 0 {
		return
	}
	var other []*character.Resource
	for _, r := range c.Resources {
		if !r.IsSlot() {
			other = append(other, r)
		}
	}
	printSlots(w, c)
	if len(other) > 0 {
		fmt.Fprintln(w, "  Resources:")
		printColumns(w, names(other, (*character.Resource).Summary))
	}
}

// printSlots writes the spell slots, if any, in columns.
func printSlots(w io.Writer, c *character.Character) {
	slots := c.SpellSlots()
	if len(slots) == 0 {
		return
	}
	fmt.Fprintln(w, "  Spell slots:")
	printColumns(w, names(slots, func(r *character.Resource) string { return fmt.Sprintf("%s %d/%d", r.Name, r.Left, r.Max) }))
}

// spellSummary formats attack and DC with the attuned items behind them.
func spellSummary(c *character.Character) string {
	sc := c.Spellcasting
	s := fmt.Sprintf("attack %+d, save DC %d", c.SpellAttack(), c.SpellDC(sc.Ability))
	var parts []string
	for _, b := range c.SpellBonuses() {
		part := b.Item
		if b.AttackOnly {
			part += " (attack only)"
		}
		parts = append(parts, part)
	}
	if len(parts) > 0 {
		s += " [incl. " + strings.Join(parts, ", ") + "]"
	}
	return s
}

// printByLevel writes one "1st: A, B" line per spell level.
func printByLevel(w io.Writer, spells []character.Spell) {
	sorted := slices.SortedStableFunc(slices.Values(spells), func(a, b character.Spell) int { return cmp.Compare(a.Level, b.Level) })
	for len(sorted) > 0 {
		n := 1
		for n < len(sorted) && sorted[n].Level == sorted[0].Level {
			n++
		}
		fmt.Fprintf(w, "    %s: %s\n", fivetools.Ordinal(sorted[0].Level), strings.Join(names(sorted[:n], func(s character.Spell) string { return s.Name }), ", "))
		sorted = sorted[n:]
	}
}

func printSpells(w io.Writer, c *character.Character) {
	sc := c.Spellcasting
	if sc == nil {
		fmt.Fprintf(w, "  %s has no spellcasting\n", c.Name)
		return
	}
	fmt.Fprintf(w, "  %s spellcasting (%v): %s, prepared %d/%d\n",
		sc.Class, sc.Ability, spellSummary(c), len(sc.Prepared), sc.PrepLimit)
	printSlots(w, c)
	if len(sc.Cantrips) > 0 {
		fmt.Fprintf(w, "  Cantrips: %s\n", strings.Join(sc.Cantrips, ", "))
	}
	for _, list := range sc.Fixed {
		fmt.Fprintf(w, "  %s:\n", list.Source)
		printByLevel(w, list.Spells)
	}
	fmt.Fprintln(w, "  Prepared:")
	if len(sc.Prepared) == 0 {
		fmt.Fprintln(w, "    none")
	}
	printByLevel(w, sc.Prepared)
}

func printProfs(w io.Writer, c *character.Character) {
	var saves, skillList []string
	for a := range character.NumAbilities {
		if c.SaveProfs.Has(a) {
			saves = append(saves, fmt.Sprintf("%v %+d", a, c.SaveMod(a)))
		}
	}
	for s := range character.NumSkills {
		if c.SkillProfs.Has(s) {
			skillList = append(skillList, fmt.Sprintf("%v %+d", s, c.SkillMod(s)))
		}
	}
	p := c.Profs
	fmt.Fprintf(w, "  %s proficiencies (bonus %+d):\n", c.Name, c.Prof())
	for _, row := range []struct {
		title string
		items []string
	}{
		{"Saving throws", saves},
		{"Skills", skillList},
		{"Armor", p.Armor},
		{"Weapons", p.Weapons},
		{"Tools", p.Tools},
		{"Languages", p.Languages},
	} {
		fmt.Fprintf(w, "    %-14s %s\n", row.title+":", cmp.Or(strings.Join(row.items, ", "), "none recorded"))
	}
}
