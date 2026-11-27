package main

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"dnd/internal/fivetools"
	"dnd/internal/rules"
)

type obj = map[string]any

// skipSources are non-D&D or companion content.
var skipSources = map[string]bool{"WoW": true}

type tools struct {
	dir        string
	src2024    map[string]bool
	spellLevel map[string]int
	classFeat  map[string]obj
	subFeat    map[string]obj
	subclasses []obj
	classes    []obj
}

func readJSON(path string) (obj, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var o obj
	if err := json.Unmarshal(data, &o); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return o, nil
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) (int, bool) {
	switch v := v.(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	case string:
		n, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(v), "stndrh"))
		return n, err == nil
	case obj:
		if v["value"] != nil {
			return num(v["value"])
		}
	}
	return 0, false
}

func ints(v any) []int {
	var out []int
	for _, x := range list(v) {
		n, _ := num(x)
		out = append(out, n)
	}
	return out
}

func loadFivetools(dir string) (*tools, error) {
	t := &tools{dir: dir, src2024: map[string]bool{}, spellLevel: map[string]int{},
		classFeat: map[string]obj{}, subFeat: map[string]obj{}}
	spellFiles, _ := filepath.Glob(filepath.Join(dir, "spells", "spells-*.json"))
	for _, f := range spellFiles {
		o, err := readJSON(f)
		if err != nil {
			return nil, err
		}
		for _, s := range list(o["spell"]) {
			s := s.(obj)
			n, _ := num(s["level"])
			k := strings.ToLower(str(s["name"]))
			if _, ok := t.spellLevel[k]; !ok || s["source"] == "XPHB" {
				t.spellLevel[k] = n
			}
		}
	}
	classFiles, _ := filepath.Glob(filepath.Join(dir, "class", "class-*.json"))
	for _, f := range classFiles {
		o, err := readJSON(f)
		if err != nil {
			return nil, err
		}
		for _, c := range list(o["class"]) {
			t.classes = append(t.classes, c.(obj))
		}
		for _, s := range list(o["subclass"]) {
			t.subclasses = append(t.subclasses, s.(obj))
		}
		for _, x := range list(o["classFeature"]) {
			x := x.(obj)
			t.classFeat[featKey(str(x["name"]), str(x["className"]), str(x["classSource"]), "", "", x["level"])] = x
		}
		for _, x := range list(o["subclassFeature"]) {
			x := x.(obj)
			t.subFeat[featKey(str(x["name"]), str(x["className"]), str(x["classSource"]),
				str(x["subclassShortName"]), str(x["subclassSource"]), x["level"])] = x
		}
	}
	for _, name := range []string{"races.json", "backgrounds.json", "feats.json"} {
		o, err := readJSON(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		for _, l := range o {
			for _, x := range list(l) {
				if x, ok := x.(obj); ok && x["edition"] == "one" {
					t.src2024[str(x["source"])] = true
				}
			}
		}
	}
	for _, c := range t.classes {
		if c["edition"] == "one" {
			t.src2024[str(c["source"])] = true
		}
	}
	return t, nil
}

func featKey(name, class, classSrc, short, subSrc string, level any) string {
	n, _ := num(level)
	return strings.ToLower(strings.Join([]string{name, class, classSrc, short, subSrc, strconv.Itoa(n)}, "|"))
}

func (t *tools) edition(o obj) rules.Edition {
	if o["edition"] == "one" || (o["edition"] == nil && t.src2024[str(o["source"])]) {
		return rules.E2024
	}
	return rules.E2014
}

// text flattens 5etools entries to plain text, skipping named sub-entries when flat.
func text(v any, nested bool) string {
	var b strings.Builder
	var walk func(any, bool)
	walk = func(v any, top bool) {
		switch v := v.(type) {
		case string:
			b.WriteString(fivetools.StripTags(v))
			b.WriteString("\n")
		case []any:
			for _, x := range v {
				walk(x, top)
			}
		case obj:
			if !top && !nested && v["name"] != nil && v["type"] == "entries" {
				return
			}
			for _, k := range []string{"entries", "items", "entry", "rows"} {
				if v[k] != nil {
					walk(v[k], false)
				}
			}
		}
	}
	walk(v, true)
	return b.String()
}

// named returns direct named sub-entries of entries.
func named(v any) []obj {
	var out []obj
	for _, x := range list(v) {
		if o, ok := x.(obj); ok && o["name"] != nil && (o["type"] == "entries" || o["type"] == "inset") {
			out = append(out, o)
		}
	}
	return out
}

var (
	resetShortRE = regexp.MustCompile(`(?i)finish a short (?:or|rest or a) long rest|finish a short rest`)
	resetLongRE  = regexp.MustCompile(`(?i)finish a long rest`)
	resetDawnRE  = regexp.MustCompile(`(?i)at dawn|next dawn`)
	limitRE      = regexp.MustCompile(`(?i)once you use (?:it|this|that)|can't (?:use|do) (?:it|this|that|so|them|this feature|this trait) again|regain all expended uses|a number of times equal to|you can use (?:this|it) (?:feature |trait )?(?:once|twice|\w+ times)|(?:once|twice) per`)
	usesProfRE   = regexp.MustCompile(`(?i)number of times equal to your proficiency bonus`)
	usesModRE    = regexp.MustCompile(`(?i)number of times equal to (?:1 \+ )?your (strength|dexterity|constitution|intelligence|wisdom|charisma) modifier`)
	usesTwiceRE  = regexp.MustCompile(`(?i)\b(?:use (?:it|this \w+) |)twice\b|two times`)
	usesThreeRE  = regexp.MustCompile(`(?i)three times`)
	hpLevelRE    = regexp.MustCompile(`(?i)hit points? maximum increases by \d+,? and (?:it )?increases by (\d+) (?:again )?(?:whenever|every time|each time) you gain`)
	hpTwiceRE    = regexp.MustCompile(`(?i)hit points? maximum increases by an amount equal to twice your (?:character )?level`)
	dvBonusRE    = regexp.MustCompile(`(?i)darkvision with a range of (\d+) feet\. if you already have darkvision, its range increases by (\d+) feet`)
	dvRE         = regexp.MustCompile(`(?i)you (?:gain|have) darkvision (?:with a|out to a) range of (\d+) feet`)
	initProfRE   = regexp.MustCompile(`(?i)roll initiative, you can add your proficiency bonus`)
	castRE       = regexp.MustCompile(`(?i)\bcast\b`)
)

var abilityShort = map[string]string{"strength": "STR", "dexterity": "DEX", "constitution": "CON",
	"intelligence": "INT", "wisdom": "WIS", "charisma": "CHA"}

// noResource lists features whose rest wording is not a use limit.
var noResource = map[string]bool{"spellcasting": true, "pact magic": true, "spell slots": true,
	"spellcasting focus": true, "ritual casting": true, "spellbook": true, "hit points": true}

// heuristic reads use limits, HP, darkvision, and initiative from feature text.
func heuristic(g *rules.Grants, name string, level int, txt string, spellsHere bool) {
	if m := hpLevelRE.FindStringSubmatch(txt); m != nil {
		n, _ := strconv.Atoi(m[1])
		g.HPPerLevel += n
	} else if hpTwiceRE.MatchString(txt) {
		g.HPPerLevel += 2
	}
	if m := dvBonusRE.FindStringSubmatch(txt); m != nil {
		g.DarkvisionBonus, _ = strconv.Atoi(m[2])
	} else if m := dvRE.FindStringSubmatch(txt); m != nil {
		g.Darkvision, _ = strconv.Atoi(m[1])
	}
	if initProfRE.MatchString(txt) {
		g.InitProf = true
	}
	if noResource[strings.ToLower(name)] || !limitRE.MatchString(txt) || (spellsHere && castRE.MatchString(txt)) {
		return
	}
	r := rules.Resource{Name: name, Level: level}
	switch {
	case resetShortRE.MatchString(txt):
		r.Reset = "short"
	case resetLongRE.MatchString(txt):
		r.Reset = "long"
	case resetDawnRE.MatchString(txt):
		r.Reset = "daily"
	default:
		return
	}
	switch {
	case usesProfRE.MatchString(txt):
		r.Uses = "prof"
	case usesModRE.MatchString(txt):
		r.Uses = abilityShort[strings.ToLower(usesModRE.FindStringSubmatch(txt)[1])]
	case usesThreeRE.MatchString(txt):
		r.Uses = "3"
	case usesTwiceRE.MatchString(txt):
		r.Uses = "2"
	default:
		r.Uses = "1"
	}
	g.Resources = append(g.Resources, r)
}

// featureGrants adds a feature and its sub-entries' mechanics.
func featureGrants(g *rules.Grants, name string, level int, entries any, spellsHere bool) {
	g.Features = append(g.Features, rules.Feature{Name: name, Level: level})
	heuristic(g, name, level, text(entries, false), spellsHere)
	for _, sub := range named(entries) {
		heuristic(g, str(sub["name"]), level, text(sub["entries"], true), spellsHere)
	}
}

func (t *tools) spellLvl(ref string) (string, int) {
	name, _, _ := strings.Cut(ref, "|")
	name, _, _ = strings.Cut(name, "#")
	lvl := t.spellLevel[strings.ToLower(name)]
	return titleCase(name), lvl
}

var smallWords = map[string]bool{"of": true, "the": true, "and": true, "or": true, "to": true, "a": true, "in": true, "from": true, "with": true}

func titleCase(s string) string {
	w := strings.Fields(s)
	for i, x := range w {
		if i > 0 && smallWords[x] {
			continue
		}
		w[i] = capFirst(x)
	}
	return strings.Join(w, " ")
}

// addSpells reads additionalSpells; several alternatives mean a choice, so only one set counts.
func (t *tools) addSpells(g *rules.Grants, v any) {
	alts := list(v)
	if len(alts) != 1 {
		return
	}
	a := alts[0].(obj)
	levelOf := func(k string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(k, "s"))
		return n
	}
	var walk func(any, int, bool)
	walk = func(v any, lvl int, daily bool) {
		switch v := v.(type) {
		case string:
			name, sl := t.spellLvl(v)
			if sl == 0 {
				g.Cantrips = append(g.Cantrips, rules.Gained{Name: name, Level: lvl})
			} else {
				g.Spells = append(g.Spells, rules.Spell{Name: name, SpellLevel: sl, Level: lvl, Daily: daily})
			}
		case []any:
			for _, x := range v {
				walk(x, lvl, daily)
			}
		case obj:
			for k, x := range v {
				switch k {
				case "daily", "rest", "resource":
					for _, y := range x.(obj) {
						walk(y, lvl, true)
					}
				case "will", "ritual":
					walk(x, lvl, false)
				}
			}
		}
	}
	for _, kind := range []string{"prepared", "known", "innate"} {
		m, _ := a[kind].(obj)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			lvl := 0
			if k != "_" {
				lvl = levelOf(k)
			}
			walk(m[k], lvl, kind == "innate")
		}
	}
}

var armorNames = map[string]string{"light": "Light armor", "medium": "Medium armor", "heavy": "Heavy armor", "shield": "Shields"}
var weaponNames = map[string]string{"simple": "Simple weapons", "martial": "Martial weapons"}

func profNames(v any, known map[string]string) []string {
	var out []string
	for _, x := range list(v) {
		s := str(x)
		if o, ok := x.(obj); ok {
			s = str(o["full"])
			if s == "" {
				s = str(o["proficiency"])
			}
		}
		if n, ok := known[s]; ok {
			out = append(out, n)
		} else if s != "" {
			out = append(out, capFirst(fivetools.StripTags(s)))
		}
	}
	return out
}

func capFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// fixed returns true-valued keys of 5etools choice objects like [{"athletics": true}].
func fixed(v any) []string {
	var out []string
	for _, x := range list(v) {
		o, _ := x.(obj)
		for _, k := range slices.Sorted(maps.Keys(o)) {
			if o[k] == true && k != "other" {
				name, _, _ := strings.Cut(k, "|")
				out = append(out, titleCase(name))
			}
		}
	}
	return out
}

var srcSuffix = regexp.MustCompile(`^(.*) \(([A-Z][A-Za-z0-9]*)\)$`)

// common fills shared fields; "Ambition Domain (PSA)" also answers to "Ambition Domain".
func (t *tools) common(o obj) rules.Common {
	c := rules.Common{Name: str(o["name"]), Edition: t.edition(o), Source: str(o["source"])}
	if m := srcSuffix.FindStringSubmatch(c.Name); m != nil && strings.EqualFold(m[2], c.Source) {
		c.Aliases = append(c.Aliases, m[1])
	}
	return c
}
