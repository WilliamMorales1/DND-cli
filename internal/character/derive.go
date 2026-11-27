package character

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"dnd/internal/dice"
	"dnd/internal/rules"
)

// Edition is the character's ruleset; absent means 2024 rules.
func (c *Character) Edition() rules.Edition {
	if c.Version == "" {
		return rules.E2024
	}
	return c.Version
}

func (c *Character) checkVersion() error {
	switch c.Version {
	case "", rules.E2014, rules.E2024:
		return nil
	}
	return fmt.Errorf("version %q: want %q or %q", c.Version, rules.E2014, rules.E2024)
}

// options are the embedded rules a sheet names.
type options struct {
	class   *rules.Class
	sub     *rules.Subclass
	species *rules.Species
	bg      *rules.Background
	feats   []*rules.Feat
	grants  []sourced
}

// sourced is a set of grants with the name it shows as on the sheet.
type sourced struct {
	name string
	g    *rules.Grants
}

func (c *Character) options(warn io.Writer) options {
	ed := c.Edition()
	var o options
	unknown := func(kind, name string) {
		fmt.Fprintf(warn, "  %s: %s %q not in rules data; using sheet values only\n", c.Name, kind, name)
	}
	if c.Class != "" {
		if cl, ok := rules.FindClass(ed, c.Class); ok {
			o.class = cl
			o.grants = append(o.grants, sourced{c.Class, &cl.Grants})
		} else {
			unknown("class", c.Class)
		}
	}
	if c.Subclass != "" {
		if s, ok := rules.FindSubclass(ed, c.Class, c.Subclass); ok {
			o.sub = s
			o.grants = append(o.grants, sourced{c.Subclass, &s.Grants})
		} else {
			unknown("subclass", c.Subclass)
		}
	}
	if c.Species != "" {
		if s, ok := rules.FindSpecies(ed, c.Species); ok {
			o.species = s
			o.grants = append(o.grants, sourced{c.Species, &s.Grants})
		} else {
			unknown("species", c.Species)
		}
	}
	var featNames []string
	if c.Background != "" {
		if b, ok := rules.FindBackground(ed, c.Background); ok {
			o.bg = b
			o.grants = append(o.grants, sourced{c.Background, &b.Grants})
			featNames = append(featNames, b.Feats...)
		} else {
			unknown("background", c.Background)
		}
	}
	// Only exact feat names count: features like "Light" must not match a feat by substring.
	for _, f := range c.Features {
		if ft, ok := rules.FindFeat(ed, f); ok && rules.Key(rules.BaseName(f)) == rules.Key(rules.BaseName(ft.Name)) {
			featNames = append(featNames, f)
		}
	}
	seen := map[string]bool{}
	for _, n := range featNames {
		ft, ok := rules.FindFeat(ed, n)
		if !ok || seen[ft.Name] {
			continue
		}
		seen[ft.Name] = true
		o.feats = append(o.feats, ft)
		o.grants = append(o.grants, sourced{n, &ft.Grants})
	}
	return o
}

// derive fills everything the rules data knows that the sheet leaves out.
// Sheet values win; derived resources take the sheet's same-name entry as an overlay.
func (c *Character) derive(warn io.Writer) error {
	o := c.options(warn)
	lvl := c.Level
	if o.class != nil {
		for _, s := range o.class.Saves {
			if a, ok := ParseAbility(s); ok {
				c.SaveProfs |= SetOf(a)
			}
		}
	}
	dv, dvBonus, hpPer := 0, 0, 0
	var features []string
	var cantrips []string
	for _, s := range o.grants {
		g := s.g
		for _, sk := range g.Skills {
			var k Skill
			if k.UnmarshalText([]byte(sk)) == nil {
				c.SkillProfs |= SetOf(k)
			}
		}
		c.Profs.Armor = union(c.Profs.Armor, g.Armor)
		c.Profs.Weapons = union(c.Profs.Weapons, g.Weapons)
		c.Profs.Tools = union(c.Profs.Tools, g.Tools)
		c.Profs.Languages = union(c.Profs.Languages, g.Languages)
		c.InitProf = c.InitProf || g.InitProf
		dv = max(dv, g.Darkvision)
		dvBonus += g.DarkvisionBonus
		hpPer += g.HPPerLevel
		for _, f := range g.Features {
			if f.Level <= lvl {
				features = append(features, f.Name)
			}
		}
		for _, f := range g.Cantrips {
			if f.Level <= lvl {
				cantrips = append(cantrips, f.Name)
			}
		}
	}
	for _, f := range o.feats {
		features = append(features, f.Name)
	}
	if dv+dvBonus > 0 {
		features = append(features, fmt.Sprintf("Darkvision %d ft.", dv+dvBonus))
	}
	if c.Speed == "" {
		c.Speed = "30 ft."
		if o.species != nil && o.species.Speed != "" {
			c.Speed = o.species.Speed
		}
	}
	hd := 0
	if o.class != nil {
		hd = o.class.HitDie
	}
	// A sheet's own hit die (house rule, multiclass) also drives derived max HP.
	if i := slices.IndexFunc(c.Resources, func(r *Resource) bool { return rules.Key(r.Name) == "hit dice" }); i >= 0 && c.Resources[i].Dice.Sides > 0 {
		hd = c.Resources[i].Dice.Sides
	}
	if c.MaxHP == 0 {
		if hd == 0 {
			return fmt.Errorf("max_hp missing and class %q has no hit die in rules data", c.Class)
		}
		con := c.Mod(CON)
		c.MaxHP = hd + con + (lvl-1)*(hd/2+1+con) + hpPer*lvl
	}

	res := c.derivedResources(o, hd)
	fixed, innate := c.derivedSpells(o)
	res = append(res, innate...)
	c.deriveSpellcasting(o, fixed, cantrips, &features)
	c.mergeResources(res, warn)
	c.mergeFeatures(features)
	return nil
}

func union(have, add []string) []string {
	for _, a := range add {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, a) || rules.ArmorCovers(h, a) }) {
			have = append(have, a)
		}
	}
	return have
}

func atLevel[T any](list []T, lvl int) (T, bool) {
	var zero T
	if len(list) == 0 {
		return zero, false
	}
	return list[min(lvl, len(list))-1], true
}

func ruleReset(s string) Reset {
	switch s {
	case "short":
		return ShortRest
	case "long":
		return LongRest
	case "daily":
		return Daily
	}
	return NoReset
}

// ruleResource sizes r for c; ok is false before r's level or at zero uses.
func (c *Character) ruleResource(r rules.Resource) (*Resource, bool) {
	lvl := c.Level
	if lvl < r.Level {
		return nil, false
	}
	out := &Resource{Name: r.Name, Left: -1, Reset: ruleReset(r.Reset)}
	if r.ShortAt > 0 && lvl >= r.ShortAt {
		out.Reset = ShortRest
	}
	if m, ok := atLevel(r.Max, lvl); ok {
		out.Max = m
	} else {
		switch u := r.Uses; {
		case u == "prof":
			out.Max = c.Prof()
		case u == "level":
			out.Max = lvl
		case strings.HasSuffix(u, "*level"):
			n, _ := strconv.Atoi(strings.TrimSuffix(u, "*level"))
			out.Max = n * lvl
		default:
			if a, ok := ParseAbility(u); ok {
				out.MaxMod = &a
				out.Max = max(c.Mod(a), 1)
			} else if n, err := strconv.Atoi(u); err == nil {
				out.Max = n
			} else {
				out.Max = 1
			}
		}
	}
	if d, ok := atLevel(r.Dice, lvl); ok && d != "" {
		out.Dice, _ = dice.Parse(d)
	}
	return out, out.Max > 0
}

var ordinals = []string{"1st", "2nd", "3rd", "4th", "5th", "6th", "7th", "8th", "9th"}

func (c *Character) derivedResources(o options, hd int) []*Resource {
	var out []*Resource
	if hd > 0 {
		out = append(out, &Resource{Name: "Hit Dice", Max: c.Level, Left: -1, Reset: LongRest,
			Dice: dice.MustParse("1d" + strconv.Itoa(hd)), Heal: true, Half: true})
	}
	for _, s := range o.grants {
		for _, r := range s.g.Resources {
			if rr, ok := c.ruleResource(r); ok {
				out = append(out, rr)
			}
		}
	}
	slots, pact := o.slots()
	row, ok := atLevel(slots, c.Level)
	switch {
	case !ok:
	case pact && len(row) == 2 && row[0] > 0:
		lv := row[1]
		if lv == 0 {
			lv = min(5, (c.Level+1)/2)
		}
		out = append(out, &Resource{Name: "Pact Slot (" + ordinals[lv-1] + ")", Max: row[0], Left: -1, Reset: ShortRest})
	case !pact:
		for i, n := range row {
			if n > 0 {
				out = append(out, &Resource{Name: ordinals[i] + " Slot", Max: n, Left: -1, Reset: LongRest})
			}
		}
	}
	return out
}

// slots is the slot table from the class, else from a casting subclass like Eldritch Knight.
func (o options) slots() ([][]int, bool) {
	if o.class != nil && len(o.class.Slots) > 0 {
		return o.class.Slots, o.class.Caster == "pact"
	}
	if o.sub != nil && len(o.sub.Slots) > 0 {
		return o.sub.Slots, o.sub.Caster == "pact"
	}
	return nil, false
}

// derivedSpells returns always-prepared lists and the once-per-rest resources of innate casts.
func (c *Character) derivedSpells(o options) ([]SpellList, []*Resource) {
	var lists []SpellList
	var res []*Resource
	for _, s := range o.grants {
		var l SpellList
		for _, sp := range s.g.Spells {
			if sp.Level > c.Level || sp.SpellLevel == 0 {
				continue
			}
			l.Spells = append(l.Spells, Spell{Name: sp.Name, Level: sp.SpellLevel})
			if sp.Daily {
				res = append(res, &Resource{Name: sp.Name + " (" + s.name + ")", Max: 1, Left: -1, Reset: LongRest})
			}
		}
		if len(l.Spells) > 0 {
			l.Source = s.name
			lists = append(lists, l)
		}
	}
	return lists, res
}

func (c *Character) deriveSpellcasting(o options, fixed []SpellList, cantrips []string, features *[]string) {
	ability, class := "", ""
	var prepared []int
	prepDiv := 0
	switch {
	case o.class != nil && o.class.Caster != "":
		ability, class, prepared, prepDiv = o.class.Ability, o.class.Name, o.class.Prepared, o.class.PrepDiv
	case o.sub != nil && o.sub.Caster != "":
		ability, class, prepared = o.sub.Ability, c.Class, o.sub.Prepared
	}
	sc := c.Spellcasting
	if sc == nil && ability != "" {
		if slots, _ := o.slots(); len(slots) >= c.Level && slices.Max(slots[c.Level-1]) > 0 {
			sc = &Spellcasting{Ability: noAbility}
			c.Spellcasting = sc
		}
	}
	if sc == nil {
		// Non-casters still list innate cantrips and spells somewhere visible.
		*features = append(*features, cantrips...)
		for _, l := range fixed {
			for _, s := range l.Spells {
				*features = append(*features, s.Name)
			}
		}
		return
	}
	if sc.Class == "" {
		sc.Class = cmpOr(class, c.Class)
	}
	if sc.Ability == noAbility {
		if a, ok := ParseAbility(ability); ok {
			sc.Ability = a
		}
	}
	if sc.MaxLevel == 0 {
		slots, pact := o.slots()
		if row, ok := atLevel(slots, c.Level); ok {
			if pact && len(row) == 2 {
				sc.MaxLevel = cmpOr(row[1], min(5, (c.Level+1)/2))
			} else {
				for i, n := range row {
					if n > 0 {
						sc.MaxLevel = i + 1
					}
				}
			}
		}
	}
	if sc.PrepLimit == 0 && sc.Ability != noAbility {
		if n, ok := atLevel(prepared, c.Level); ok {
			sc.PrepLimit = n
		} else if prepDiv > 0 {
			sc.PrepLimit = max(c.Mod(sc.Ability)+c.Level/prepDiv, 1)
		}
	}
	sc.Cantrips = union(sc.Cantrips, cantrips)
	for _, l := range fixed {
		if !slices.ContainsFunc(sc.Fixed, func(f SpellList) bool { return rules.Key(f.Source) == rules.Key(l.Source) }) {
			sc.Fixed = append(sc.Fixed, l)
		}
	}
}

func cmpOr[T comparable](vs ...T) T {
	var zero T
	for _, v := range vs {
		if v != zero {
			return v
		}
	}
	return zero
}

// mergeResources lays sheet entries over derived ones of the same name; a sheet slot list replaces derived slots.
func (c *Character) mergeResources(derived []*Resource, warn io.Writer) {
	if slices.ContainsFunc(c.Resources, (*Resource).IsSlot) {
		derived = slices.DeleteFunc(derived, (*Resource).IsSlot)
	}
	for _, fr := range c.Resources {
		i := slices.IndexFunc(derived, func(d *Resource) bool { return sameResource(d.Name, fr.Name) })
		if i < 0 {
			if fr.Reset < 0 {
				fr.Reset = NoReset
			}
			if fr.Max == 0 && fr.MaxMod == nil {
				fmt.Fprintf(warn, "  %s: resource %q has no max and no rules match\n", c.Name, fr.Name)
			}
			derived = append(derived, fr)
			continue
		}
		d := derived[i]
		if fr.Max > 0 || fr.MaxMod != nil {
			d.Max, d.MaxMod = fr.Max, fr.MaxMod
		}
		if fr.Reset >= 0 {
			d.Reset = fr.Reset
		}
		if fr.Dice != (dice.Dice{}) {
			d.Dice = fr.Dice
		}
		d.Heal = d.Heal || fr.Heal
		d.Half = d.Half || fr.Half
		d.Also = cmpOr(fr.Also, d.Also)
		d.Range = cmpOr(fr.Range, d.Range)
		d.Name = fr.Name
		d.Left = fr.Left
	}
	c.Resources = derived
}

// sameResource also matches "Channel Divinity: Harness Divine Power" to "Harness Divine Power".
func sameResource(derived, sheet string) bool {
	k := rules.Key(sheet)
	if rules.Key(derived) == k {
		return true
	}
	_, after, ok := strings.Cut(derived, ":")
	return ok && rules.Key(after) == k
}

// mergeFeatures puts derived features first; a sheet feature replaces the derived one with its base name.
func (c *Character) mergeFeatures(derived []string) {
	var out []string
	used := make([]bool, len(c.Features))
	for _, d := range derived {
		k := rules.Key(rules.BaseName(d))
		i := slices.IndexFunc(c.Features, func(f string) bool { return rules.Key(rules.BaseName(f)) == k })
		switch {
		case i >= 0 && !used[i]:
			used[i] = true
			out = append(out, c.Features[i])
		case i >= 0:
		case !slices.Contains(out, d):
			out = append(out, d)
		}
	}
	for i, f := range c.Features {
		if !used[i] && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	c.Features = out
}
