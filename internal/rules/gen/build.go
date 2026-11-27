package main

import (
	"regexp"
	"slices"
	"strings"

	"dnd/internal/fivetools"
	"dnd/internal/rules"
)

// byLevel expands level/value pairs into a 20-level table.
func byLevel(pairs ...int) []int {
	out := make([]int, 20)
	for i := 0; i+1 < len(pairs); i += 2 {
		for l := pairs[i]; l <= 20; l++ {
			out[l-1] = pairs[i+1]
		}
	}
	return out
}

// columns maps class table labels to resource name and reset.
var columns = map[string][2]string{
	"Rages": {"Rage", "long"}, "Ki Points": {"Ki Points", "short"}, "Focus Points": {"Focus Points", "short"},
	"Sorcery Points": {"Sorcery Points", "long"}, "Channel Divinity": {"Channel Divinity", "short"},
	"Wild Shape": {"Wild Shape", "short"}, "Second Wind": {"Second Wind", "short"},
	"Psi Points": {"Psi Points", "long"}, "Favored Enemy": {"Favored Enemy", "long"},
}

// hand holds resources whose counts live in prose; key is "Class" or "Class|edition".
var hand = map[string][]rules.Resource{
	"Fighter": {
		{Name: "Action Surge", Level: 2, Max: byLevel(2, 1, 17, 2), Reset: "short"},
		{Name: "Indomitable", Level: 9, Max: byLevel(9, 1, 13, 2, 17, 3), Reset: "long"},
	},
	"Fighter|5e":   {{Name: "Second Wind", Level: 1, Max: byLevel(1, 1), Reset: "short", Dice: []string{"1d10"}}},
	"Fighter|5.5e": {{Name: "Second Wind", Level: 1, Max: byLevel(1, 2, 4, 3, 10, 4), Reset: "short", Dice: []string{"1d10"}}},
	"Cleric|5e": {
		{Name: "Channel Divinity", Level: 2, Max: byLevel(2, 1, 6, 2, 18, 3), Reset: "short"},
		{Name: "Divine Intervention", Level: 10, Max: byLevel(10, 1), Reset: "long"},
	},
	"Cleric|5.5e": {{Name: "Divine Intervention", Level: 10, Max: byLevel(10, 1), Reset: "long"}},
	"Paladin":     {{Name: "Lay on Hands", Level: 1, Uses: "5*level", Reset: "long"}},
	"Paladin|5e": {
		{Name: "Channel Divinity", Level: 3, Max: byLevel(3, 1), Reset: "short"},
		{Name: "Divine Sense", Level: 1, Uses: "1+CHA", Reset: "long"},
	},
	"Druid|5e":    {{Name: "Wild Shape", Level: 2, Max: byLevel(2, 2), Reset: "short"}},
	"Bard":        {{Name: "Bardic Inspiration", Level: 1, Uses: "CHA", Reset: "long", ShortAt: 5}},
	"Wizard":      {{Name: "Arcane Recovery", Level: 1, Max: byLevel(1, 1), Reset: "long"}},
	"Monk|5e":     {{Name: "Ki Points", Level: 2, Uses: "level", Reset: "short"}},
	"Sorcerer|5e": {{Name: "Sorcery Points", Level: 2, Uses: "level", Reset: "long"}},
}

// skipFeature names are bookkeeping, not traits.
var skipFeature = regexp.MustCompile(`(?i)^(ability score improvement|epic boon|subclass feature|proficiencies|hit points|spellcasting|pact magic|.* subclass|starting equipment)$`)

func casterKind(s string) string {
	switch s {
	case "1/2":
		return "half"
	case "1/3":
		return "third"
	}
	return s
}

func upperAll(v any) []string {
	var out []string
	for _, x := range list(v) {
		out = append(out, strings.ToUpper(str(x)))
	}
	return out
}

// tableData reads slots and resource columns from class or subclass table groups.
func tableData(groups any) (slots [][]int, res []rules.Resource) {
	for _, g := range list(groups) {
		g := g.(obj)
		if rows := list(g["rowsSpellProgression"]); rows != nil {
			for _, r := range rows {
				slots = append(slots, ints(r))
			}
		}
		labels := list(g["colLabels"])
		rows := list(g["rows"])
		slotCol, levelCol := -1, -1
		for i, l := range labels {
			label := fivetools.StripTags(str(l))
			switch label {
			case "Spell Slots":
				slotCol = i
			case "Slot Level":
				levelCol = i
			}
			col, ok := columns[label]
			if !ok || len(rows) != 20 {
				continue
			}
			r := rules.Resource{Name: col[0], Reset: col[1], Max: make([]int, 20)}
			for lvl, row := range rows {
				n, _ := num(list(row)[i])
				r.Max[lvl] = n
				if n > 0 && r.Level == 0 {
					r.Level = lvl + 1
				}
			}
			res = append(res, r)
		}
		if slotCol >= 0 && levelCol >= 0 {
			for _, row := range rows {
				n, _ := num(list(row)[slotCol])
				l, _ := num(list(row)[levelCol])
				slots = append(slots, []int{n, l})
			}
		}
	}
	return slots, res
}

// mergeResources lets later lists replace same-named resources.
func mergeResources(lists ...[]rules.Resource) []rules.Resource {
	var out []rules.Resource
	for _, l := range lists {
		for _, r := range l {
			i := slices.IndexFunc(out, func(o rules.Resource) bool { return rules.Key(o.Name) == rules.Key(r.Name) })
			if i >= 0 {
				out[i] = r
			} else {
				out = append(out, r)
			}
		}
	}
	return out
}

// upgradeRE marks repeat entries like "Indomitable (two uses)" or "Extra Attack (2)".
var upgradeRE = regexp.MustCompile(`(?i)\s*\((\d+|.*\buses?|.*\bdie|improvement|improved|cr .*)\)$`)

func dedupeFeatures(fs []rules.Feature) []rules.Feature {
	seen := map[string]bool{}
	return slices.DeleteFunc(fs, func(f rules.Feature) bool {
		k := rules.Key(upgradeRE.ReplaceAllString(f.Name, ""))
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}

func (t *tools) buildClasses() []*rules.Class {
	var out []*rules.Class
	for _, c := range t.classes {
		if skipSources[str(c["source"])] || strings.Contains(str(c["name"]), "Sidekick") {
			continue
		}
		cl := &rules.Class{Common: t.common(c)}
		hd, _ := c["hd"].(obj)
		cl.HitDie, _ = num(hd["faces"])
		cl.Saves = upperAll(c["proficiency"])
		sp, _ := c["startingProficiencies"].(obj)
		cl.Armor = profNames(sp["armor"], armorNames)
		cl.Weapons = profNames(sp["weapons"], weaponNames)
		for _, tool := range profNames(sp["tools"], nil) {
			if !regexp.MustCompile(`(?i)choose|one type|of your choice|\bor\b`).MatchString(tool) {
				cl.Tools = append(cl.Tools, tool)
			}
		}
		cl.Caster = casterKind(str(c["casterProgression"]))
		cl.Ability = strings.ToUpper(str(c["spellcastingAbility"]))
		cl.Cantrips = ints(c["cantripProgression"])
		cl.Prepared = ints(c["preparedSpellsProgression"])
		if cl.Prepared == nil {
			cl.Prepared = ints(c["spellsKnownProgression"])
		}
		if f := str(c["preparedSpells"]); f != "" {
			cl.PrepDiv = 1
			if strings.Contains(f, "/ 2") {
				cl.PrepDiv = 2
			}
		}
		slots, cols := tableData(c["classTableGroups"])
		cl.Slots = slots
		for _, ref := range list(c["classFeatures"]) {
			s := str(ref)
			if o, ok := ref.(obj); ok {
				s = str(o["classFeature"])
				if o["gainSubclassFeature"] == true {
					p := strings.Split(s, "|")
					if cl.SubclassLevel == 0 && len(p) > 3 {
						cl.SubclassLevel, _ = num(p[3])
					}
					continue
				}
			}
			p := strings.Split(s, "|")
			if len(p) < 4 || skipFeature.MatchString(p[0]) {
				continue
			}
			src := p[2]
			if src == "" {
				src = "PHB"
			}
			lvl, _ := num(p[3])
			f := t.classFeat[featKey(p[0], p[1], src, "", "", lvl)]
			featureGrants(&cl.Grants, p[0], lvl, f["entries"], false)
		}
		cl.Features = dedupeFeatures(cl.Features)
		cl.Resources = mergeResources(cl.Resources, cols, hand[cl.Name], hand[cl.Name+"|"+cl.Edition])
		out = append(out, cl)
	}
	return out
}

func (t *tools) findSub(ref obj) obj {
	for _, s := range t.subclasses {
		if s["_copy"] == nil && s["name"] == ref["name"] && s["source"] == ref["source"] &&
			s["className"] == ref["className"] && s["classSource"] == ref["classSource"] {
			return s
		}
	}
	return nil
}

// reprinted reports a legacy copy whose name has a 2024 version.
func (t *tools) reprinted(s obj) bool {
	return slices.ContainsFunc(t.subclasses, func(o obj) bool {
		return o["_copy"] == nil && o["name"] == s["name"] && o["className"] == s["className"] && o["source"] != s["source"] && t.src2024[str(o["source"])]
	})
}

func (t *tools) buildSubclasses() []*rules.Subclass {
	var out []*rules.Subclass
	for _, s := range t.subclasses {
		if skipSources[str(s["source"])] || skipSources[str(s["classSource"])] {
			continue
		}
		src := s
		if cp, ok := s["_copy"].(obj); ok {
			if src = t.findSub(cp); src == nil || t.reprinted(s) {
				continue
			}
		}
		sc := &rules.Subclass{Common: t.common(src), Short: str(src["shortName"]), Class: str(s["className"])}
		if t.src2024[str(s["classSource"])] {
			sc.Edition = rules.E2024
		}
		if sc.Short != "" && sc.Short != sc.Name {
			sc.Aliases = append(sc.Aliases, sc.Short)
		}
		sc.Caster = casterKind(str(src["casterProgression"]))
		sc.Ability = strings.ToUpper(str(src["spellcastingAbility"]))
		sc.Cantrips = ints(src["cantripProgression"])
		sc.Prepared = ints(src["preparedSpellsProgression"])
		if sc.Prepared == nil {
			sc.Prepared = ints(src["spellsKnownProgression"])
		}
		sc.Slots, _ = tableData(src["subclassTableGroups"])
		t.addSpells(&sc.Grants, src["additionalSpells"])
		spells := src["additionalSpells"] != nil
		for i, ref := range list(src["subclassFeatures"]) {
			p := strings.Split(str(ref), "|")
			if len(p) < 6 {
				continue
			}
			for _, j := range []int{2, 4} {
				if p[j] == "" {
					p[j] = "PHB"
				}
			}
			lvl, _ := num(p[5])
			f := t.subFeat[featKey(p[0], p[1], p[2], p[3], p[4], lvl)]
			if i == 0 {
				// The first entry is the subclass intro; its named children are the real features.
				for _, sub := range named(f["entries"]) {
					featureGrants(&sc.Grants, str(sub["name"]), lvl, sub["entries"], spells)
				}
				for _, x := range list(f["entries"]) {
					if r, ok := x.(obj); ok && r["type"] == "refSubclassFeature" {
						q := strings.Split(str(r["subclassFeature"]), "|")
						if len(q) >= 6 && !skipFeature.MatchString(q[0]) {
							for _, j := range []int{2, 4} {
								if q[j] == "" {
									q[j] = "PHB"
								}
							}
							rl, _ := num(q[5])
							rf := t.subFeat[featKey(q[0], q[1], q[2], q[3], q[4], rl)]
							featureGrants(&sc.Grants, q[0], lvl, rf["entries"], spells)
						}
					}
				}
				continue
			}
			featureGrants(&sc.Grants, p[0], lvl, f["entries"], spells)
		}
		if s["_copy"] != nil {
			// Legacy subclasses in 2024 start at the copy's level instead of the original's.
			start, _ := num(s["level"])
			for i := range sc.Features {
				sc.Features[i].Level = max(sc.Features[i].Level, start)
			}
			for i := range sc.Spells {
				sc.Spells[i].Level = max(sc.Spells[i].Level, start)
			}
		}
		sc.Features = dedupeFeatures(sc.Features)
		out = append(out, sc)
	}
	// 2024 originals first so short-name aliases like "Draconic" resolve to them.
	slices.SortStableFunc(out, func(a, b *rules.Subclass) int {
		return cmpBool(a.Source == "PHB" && a.Edition == rules.E2024, b.Source == "PHB" && b.Edition == rules.E2024)
	})
	return out
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// superseded reports a 2014 entry reprinted in another 2014 book.
func superseded(o obj) bool {
	if str(o["source"]) == "DMG" {
		return true
	}
	for _, r := range list(o["reprintedAs"]) {
		if !strings.HasSuffix(strings.ToUpper(str(r)), "|XPHB") {
			return true
		}
	}
	return false
}

var (
	skipTrait = regexp.MustCompile(`(?i)^(age|size|speed|alignment|languages?|creature type|ability score increases?|darkvision)$`)
	reachRE   = regexp.MustCompile(`(?i)reach (?:character )?level (\d+)|reach (\d+)(?:st|nd|rd|th) level|(?:starting at|at) (\d+)(?:st|nd|rd|th) level`)
)

func speedText(v any) string {
	if n, ok := num(v); ok {
		return fmtFeet(n)
	}
	o, _ := v.(obj)
	walk, _ := num(o["walk"])
	parts := []string{fmtFeet(walk)}
	for _, m := range [][2]string{{"fly", "flying"}, {"swim", "swimming"}, {"climb", "climbing"}, {"burrow", "burrowing"}} {
		if o[m[0]] == nil {
			continue
		}
		n, ok := num(o[m[0]])
		if !ok {
			n = walk
		}
		parts = append(parts, fmtFeet(n)+" "+m[1])
	}
	return strings.Join(parts, ", ")
}

func fmtFeet(n int) string { return strings.TrimSpace(strings.Join([]string{itoa(n), "ft."}, " ")) }

func (t *tools) speciesGrants(g *rules.Grants, o obj) {
	if n, ok := num(o["darkvision"]); ok {
		g.Darkvision = n
	}
	g.Languages = append(g.Languages, fixed(o["languageProficiencies"])...)
	g.Skills = append(g.Skills, fixed(o["skillProficiencies"])...)
	g.Weapons = append(g.Weapons, fixed(o["weaponProficiencies"])...)
	g.Tools = append(g.Tools, fixed(o["toolProficiencies"])...)
	g.Armor = append(g.Armor, fixed(o["armorProficiencies"])...)
	spells := o["additionalSpells"] != nil
	for _, tr := range named(o["entries"]) {
		name := str(tr["name"])
		if skipTrait.MatchString(name) {
			continue
		}
		lvl := 0
		if m := reachRE.FindStringSubmatch(text(tr["entries"], true)); m != nil {
			lvl, _ = num(m[1] + m[2] + m[3])
		}
		featureGrants(g, name, lvl, tr["entries"], spells)
	}
}

func (t *tools) buildSpecies() ([]*rules.Species, error) {
	o, err := readJSON(t.dir + "/races.json")
	if err != nil {
		return nil, err
	}
	var out []*rules.Species
	bases := map[string]obj{}
	for _, x := range list(o["race"]) {
		r := x.(obj)
		if skipSources[str(r["source"])] || r["_copy"] != nil || superseded(r) || slices.Contains(list(r["traitTags"]), any("NPC Race")) {
			continue
		}
		bases[str(r["name"])+"|"+str(r["source"])] = r
		sp := &rules.Species{Common: t.common(r), Speed: speedText(r["speed"]), Size: strings.Join(strs(r["size"]), "/")}
		t.speciesGrants(&sp.Grants, r)
		t.addSpells(&sp.Grants, r["additionalSpells"])
		sp.Features = dedupeFeatures(sp.Features)
		out = append(out, sp)
	}
	for _, x := range list(o["subrace"]) {
		s := x.(obj)
		base, ok := bases[str(s["raceName"])+"|"+str(s["raceSource"])]
		if !ok || s["name"] == nil || superseded(s) || skipSources[str(s["source"])] {
			continue
		}
		sp := &rules.Species{Common: t.common(s), Size: strings.Join(strs(base["size"]), "/")}
		sp.Name = str(base["name"]) + " (" + str(s["name"]) + ")"
		sp.Edition = t.edition(base)
		sp.Speed = speedText(base["speed"])
		if s["speed"] != nil {
			sp.Speed = speedText(s["speed"])
		}
		t.speciesGrants(&sp.Grants, base)
		t.speciesGrants(&sp.Grants, s)
		if s["additionalSpells"] != nil {
			t.addSpells(&sp.Grants, s["additionalSpells"])
		} else {
			t.addSpells(&sp.Grants, base["additionalSpells"])
		}
		sp.Features = dedupeFeatures(sp.Features)
		sp.Resources = mergeResources(sp.Resources)
		out = append(out, sp)
	}
	return out, nil
}

func strs(v any) []string {
	var out []string
	for _, x := range list(v) {
		out = append(out, str(x))
	}
	return out
}

func featName(k string) string {
	name, _, _ := strings.Cut(k, "|")
	if a, b, ok := strings.Cut(name, "; "); ok {
		return titleCase(a) + " (" + titleCase(b) + ")"
	}
	return titleCase(name)
}

func (t *tools) buildBackgrounds() ([]*rules.Background, error) {
	o, err := readJSON(t.dir + "/backgrounds.json")
	if err != nil {
		return nil, err
	}
	var out []*rules.Background
	for _, x := range list(o["background"]) {
		b := x.(obj)
		if skipSources[str(b["source"])] || b["_copy"] != nil || superseded(b) {
			continue
		}
		bg := &rules.Background{Common: t.common(b)}
		bg.Skills = fixed(b["skillProficiencies"])
		bg.Tools = fixed(b["toolProficiencies"])
		bg.Languages = fixed(b["languageProficiencies"])
		for _, f := range list(b["feats"]) {
			for k, v := range f.(obj) {
				if v == true {
					bg.Feats = append(bg.Feats, featName(k))
				}
			}
		}
		out = append(out, bg)
	}
	return out, nil
}

func (t *tools) buildFeats() ([]*rules.Feat, error) {
	o, err := readJSON(t.dir + "/feats.json")
	if err != nil {
		return nil, err
	}
	var out []*rules.Feat
	for _, x := range list(o["feat"]) {
		f := x.(obj)
		if skipSources[str(f["source"])] || f["_copy"] != nil || superseded(f) {
			continue
		}
		ft := &rules.Feat{Common: t.common(f), Category: str(f["category"])}
		t.addSpells(&ft.Grants, f["additionalSpells"])
		heuristic(&ft.Grants, ft.Name, 0, text(f["entries"], true), f["additionalSpells"] != nil)
		out = append(out, ft)
	}
	return out, nil
}
