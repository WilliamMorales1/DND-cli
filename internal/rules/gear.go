package rules

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"dnd/internal/dice"
)

// ArmorKind is an armor category.
type ArmorKind int

const (
	LightArmor ArmorKind = iota
	MediumArmor
	HeavyArmor
	ShieldArmor
)

var armorKindNames = []string{"light", "medium", "heavy", "shield"}

func (k ArmorKind) String() string { return armorKindNames[k] }

func (k ArmorKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

func (k *ArmorKind) UnmarshalText(b []byte) error {
	i := slices.Index(armorKindNames, strings.ToLower(string(b)))
	if i < 0 {
		return fmt.Errorf("unknown armor type %q", b)
	}
	*k = ArmorKind(i)
	return nil
}

// Armor is one armor or shield; custom ones go in a sheet's custom_armor.
type Armor struct {
	Name    string    `json:"name"`
	Kind    ArmorKind `json:"type"`
	AC      int       `json:"ac"`                   // base AC; for a shield, the bonus
	Str     int       `json:"str,omitzero"`         // Strength score below this costs 10 ft. of speed
	Stealth bool      `json:"stealth_dis,omitzero"` // disadvantage on Stealth checks
	match   *regexp.Regexp
}

// DexCap is the most DEX modifier a's AC takes.
func (a Armor) DexCap() int {
	switch a.Kind {
	case MediumArmor:
		return 2
	case HeavyArmor, ShieldArmor:
		return 0
	}
	return 99
}

// Bare "leather", "padded", "hide" also name gloves and cloaks, so those need "armor" in the item.
func stdArmor(name string, kind ArmorKind, ac, str int, stealth bool, pattern string) Armor {
	return Armor{name, kind, ac, str, stealth, regexp.MustCompile(`(?i)\b(?:` + pattern + `)\b`)}
}

// standardArmor is the PHB table, same in both editions, ordered so "studded leather" and "half plate" match before "leather" and "plate".
var standardArmor = []Armor{
	stdArmor("Padded Armor", LightArmor, 11, 0, true, `padded\b.*\barmou?r`),
	stdArmor("Studded Leather Armor", LightArmor, 12, 0, false, `studded leather`),
	stdArmor("Leather Armor", LightArmor, 11, 0, false, `leather\b.*\barmou?r`),
	stdArmor("Hide Armor", MediumArmor, 12, 0, false, `hide\b.*\barmou?r`),
	stdArmor("Chain Shirt", MediumArmor, 13, 0, false, `chain shirt`),
	stdArmor("Scale Mail", MediumArmor, 14, 0, true, `scale mail`),
	stdArmor("Breastplate", MediumArmor, 14, 0, false, `breastplate`),
	stdArmor("Half Plate Armor", MediumArmor, 15, 0, true, `half[- ]plate`),
	stdArmor("Ring Mail", HeavyArmor, 14, 0, true, `ring mail`),
	stdArmor("Chain Mail", HeavyArmor, 16, 13, true, `chain mail`),
	stdArmor("Splint Armor", HeavyArmor, 17, 15, true, `splint`),
	stdArmor("Plate Armor", HeavyArmor, 18, 15, true, `plate`),
	stdArmor("Shield", ShieldArmor, 2, 0, false, `shield`),
}

var (
	armorPlus = regexp.MustCompile(`\+(\d+)`)
	mithral   = regexp.MustCompile(`(?i)\bmithral\b`)
)

// FindArmor matches item against the standard table; "+N" sets magic and mithral drops STR and Stealth drawbacks.
func FindArmor(item string) (a Armor, magic int, ok bool) {
	for _, a := range standardArmor {
		if !a.match.MatchString(item) {
			continue
		}
		if m := armorPlus.FindStringSubmatch(item); m != nil {
			magic, _ = strconv.Atoi(m[1])
		}
		if mithral.MatchString(item) {
			a.Str, a.Stealth = 0, false
		}
		return a, magic, true
	}
	return Armor{}, 0, false
}

func armorProf(p string) string {
	return Key(strings.ReplaceAll(strings.ToLower(p), "armour", "armor"))
}

// ArmorTrained reads profs entries such as "All armor", "Light armor", "Shields", or an armor's name.
func ArmorTrained(profs []string, a Armor) bool {
	return slices.ContainsFunc(profs, func(p string) bool {
		p = armorProf(p)
		if a.Kind == ShieldArmor {
			return strings.Contains(p, "shield")
		}
		return p == "all armor" || strings.HasPrefix(p, a.Kind.String()) || p == Key(a.Name)
	})
}

// ArmorCovers reports whether armor proficiency have already includes add.
func ArmorCovers(have, add string) bool {
	return armorProf(have) == "all armor" && strings.HasSuffix(armorProf(add), "armor")
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// Weapon is a base weapon from the equipment tables.
type Weapon struct {
	Common
	Martial    bool     `json:"martial,omitzero"`
	Ranged     bool     `json:"ranged,omitzero"`
	Damage     string   `json:"damage"`
	Versatile  string   `json:"versatile,omitempty"` // two-handed damage
	DamageType string   `json:"damage_type,omitempty"`
	Props      []string `json:"props,omitempty"` // finesse, light, thrown, heavy, two-handed, reach, ...
	Range      string   `json:"range,omitempty"`
	Mastery    string   `json:"mastery,omitempty"`
}

// Has reports whether w has property p.
func (w *Weapon) Has(p string) bool { return slices.Contains(w.Props, p) }

// Cantrip is a damaging cantrip whose dice grow at levels 5, 11, and 17.
type Cantrip struct {
	Common
	Save   string          `json:"save,omitempty"`   // ability abbreviation
	Attack string          `json:"attack,omitempty"` // melee or ranged spell attack
	Damage []CantripDamage `json:"damage"`
	// Beams marks Eldritch Blast, which adds attacks instead of dice.
	Beams bool `json:"beams,omitzero"`
}

// CantripDamage is one damage line; Dice holds the level 1, 5, 11, 17 values.
type CantripDamage struct {
	Label string   `json:"label"`
	Dice  []string `json:"dice"`
}

// Tier is the index into CantripDamage.Dice for character level lvl.
func Tier(lvl int) int {
	switch {
	case lvl >= 17:
		return 3
	case lvl >= 11:
		return 2
	case lvl >= 5:
		return 1
	}
	return 0
}

type weaponPattern struct {
	name string
	re   *regexp.Regexp
}

// Longer names first so "Light Crossbow" wins over "Crossbow" and "Automatic Pistol" over "Pistol".
var weaponPatterns = sync.OnceValue(func() []weaponPattern {
	var out []weaponPattern
	seen := map[string]bool{}
	for _, w := range All().Weapons {
		if seen[w.Name] {
			continue
		}
		seen[w.Name] = true
		out = append(out, weaponPattern{w.Name, regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w.Name) + `(?:e?s)?\b`)})
	}
	slices.SortFunc(out, func(a, b weaponPattern) int { return cmp.Compare(len(b.name), len(a.name)) })
	return out
})

// FindWeapon matches an item such as "8 Javelins" or "Longsword +1" to a weapon, preferring edition ed.
func FindWeapon(ed Edition, item string) (w *Weapon, magic int, ok bool) {
	for _, p := range weaponPatterns() {
		if !p.re.MatchString(item) {
			continue
		}
		w, ok = find(All().Weapons, ed, p.name, nil)
		if m := armorPlus.FindStringSubmatch(item); m != nil {
			magic = atoi(m[1])
		}
		return w, magic, ok
	}
	return nil, 0, false
}

// FindCantrip returns the damaging cantrip named name, preferring edition ed.
func FindCantrip(ed Edition, name string) (*Cantrip, bool) {
	return find(All().Cantrips, ed, name, nil)
}

// WeaponTrained reads profs entries such as "Simple weapons", "Martial weapons", or "Longswords".
func WeaponTrained(profs []string, w *Weapon) bool {
	cat := "simple"
	if w.Martial {
		cat = "martial"
	}
	name := Key(w.Name)
	return slices.ContainsFunc(profs, func(p string) bool {
		p = Key(p)
		return strings.HasPrefix(p, cat) || p == name || p == name+"s" || p == name+"es"
	})
}

// Unarmored is a base AC used when no body armor is worn.
type Unarmored struct {
	Feature string
	Class   string // or Species; empty matches any
	Species string
	Edition Edition // empty matches both
	Base    int
	Mods    []string // ability modifiers added
	Shield  bool     // still applies with a shield
}

var unarmored = []Unarmored{
	{Feature: "Unarmored Defense", Class: "Barbarian", Base: 10, Mods: []string{"DEX", "CON"}, Shield: true},
	{Feature: "Unarmored Defense", Class: "Monk", Base: 10, Mods: []string{"DEX", "WIS"}},
	{Feature: "Draconic Resilience", Edition: E2014, Base: 13, Mods: []string{"DEX"}, Shield: true},
	{Feature: "Draconic Resilience", Edition: E2024, Base: 10, Mods: []string{"DEX", "CHA"}, Shield: true},
	{Feature: "Natural Armor", Species: "Lizardfolk", Base: 13, Mods: []string{"DEX"}, Shield: true},
	{Feature: "Natural Armor", Species: "Tortle", Base: 17, Shield: true},
	{Feature: "Natural Armor", Species: "Loxodon", Base: 12, Mods: []string{"CON"}, Shield: true},
}

// UnarmoredFor lists the base AC formulas that feature gives a class and species.
func UnarmoredFor(ed Edition, feature, class, species string) []Unarmored {
	var out []Unarmored
	for _, u := range unarmored {
		if Key(u.Feature) == Key(feature) && (u.Edition == "" || u.Edition == ed) &&
			(u.Class == "" || Key(u.Class) == Key(class)) &&
			(u.Species == "" || strings.Contains(Key(species), Key(u.Species))) {
			out = append(out, u)
		}
	}
	return out
}

// Boon is a flat bonus from a feature or attuned item.
type Boon struct {
	Name   string
	AC     int
	Saves  int
	Checks int
	// Armored needs body armor; Unarmored needs no armor and no shield.
	Armored, Unarmored bool
	Item               bool // needs attunement, matched inside item names
}

var boons = []Boon{
	{Name: "Defense", AC: 1, Armored: true},
	{Name: "Integrated Protection", AC: 1},
	{Name: "Ring of Protection", AC: 1, Saves: 1, Item: true},
	{Name: "Cloak of Protection", AC: 1, Saves: 1, Item: true},
	{Name: "Ioun Stone of Protection", AC: 1, Item: true},
	{Name: "Bracers of Defense", AC: 2, Unarmored: true, Item: true},
	{Name: "Stone of Good Luck", Saves: 1, Checks: 1, Item: true},
	{Name: "Luckstone", Saves: 1, Checks: 1, Item: true},
}

// FeatureBoon returns the boon a feature such as "Defense" or "Fighting Style: Defense" gives.
func FeatureBoon(feature string) (Boon, bool) {
	k := strings.TrimPrefix(Key(feature), "fighting style ")
	for _, b := range boons {
		if !b.Item && Key(b.Name) == k {
			return b, true
		}
	}
	return Boon{}, false
}

// ItemBoon returns the boon an attuned item gives.
func ItemBoon(item string) (Boon, bool) {
	k := Key(item)
	for _, b := range boons {
		if b.Item && strings.Contains(k, Key(b.Name)) {
			return b, true
		}
	}
	return Boon{}, false
}

// Style is a fighting style that changes weapon attacks.
type Style int

const (
	NoStyle Style = iota
	Archery
	Dueling
	GreatWeapon
)

// FeatureStyle reads "Dueling", "Fighting Style: Archery", "Great Weapon Fighting", and similar.
func FeatureStyle(feature string) Style {
	switch strings.TrimPrefix(Key(feature), "fighting style ") {
	case "archery":
		return Archery
	case "dueling":
		return Dueling
	case "great weapon fighting":
		return GreatWeapon
	}
	return NoStyle
}

// CantripBonus names features that add the casting modifier to cantrip damage, and the cantrips they cover (nil means all).
var CantripBonus = map[string][]string{
	"potent spellcasting": nil,
	"agonizing blast":     {"eldritch blast"},
}

// AuraOfProtection gives saves the CHA modifier, at least +1, from Paladin level 6.
const AuraOfProtection = "Aura of Protection"

// Abilities orders Kit.Mods.
var Abilities = [6]string{"STR", "DEX", "CON", "INT", "WIS", "CHA"}

// Kit is everything the gear rules read from a character.
type Kit struct {
	Edition                      Edition
	Class, Species               string
	Level                        int
	Mods                         [6]int // ability modifiers in Abilities order
	Str                          int    // Strength score, for heavy armor
	Features                     []string
	Masteries                    []string
	ArmorProfs, WeaponProfs      []string
	Equipped, Inventory, Attuned []string
	Custom                       []Armor
	// Sheet values; nonzero replaces the derived bonuses.
	ACBonus, SaveBonus int
}

func (k *Kit) mod(a string) int { return k.Mods[slices.Index(Abilities[:], a)] }

func (k *Kit) hasFeature(name string) bool {
	return slices.ContainsFunc(k.Features, func(f string) bool { return Key(BaseName(f)) == Key(name) })
}

var tailRE = regexp.MustCompile(`\s*(?:\([^)]*\)|\d+(?:\s*ft\.?)?|/.*)$`)

// BaseName drops choice and number tails: "Darkvision 120 ft." is "Darkvision".
func BaseName(s string) string {
	for {
		t := strings.TrimSpace(tailRE.ReplaceAllString(s, ""))
		if t == s || t == "" {
			return s
		}
		s = t
	}
}

// Worn is an item resolved to armor.
type Worn struct {
	Armor
	Item  string
	Magic int
}

// Total is the armor's AC plus its magic bonus.
func (w Worn) Total() int { return w.AC + w.Magic }

// FindArmor checks custom armor by name, then the standard table.
func (k *Kit) FindArmor(item string) (Worn, bool) {
	for _, a := range k.Custom {
		if Key(a.Name) == Key(item) {
			return Worn{a, item, 0}, true
		}
	}
	a, magic, ok := FindArmor(item)
	return Worn{a, item, magic}, ok
}

// ArmorSet is what is worn: at most one body armor and one shield count.
type ArmorSet struct {
	Body, Shield *Worn
	Ignored      []string // extra armor or shields beyond the first
}

func (k *Kit) Armor() ArmorSet {
	var s ArmorSet
	for _, item := range k.Equipped {
		w, ok := k.FindArmor(item)
		if !ok {
			continue
		}
		slot := &s.Body
		if w.Kind == ShieldArmor {
			slot = &s.Shield
		}
		if *slot != nil {
			s.Ignored = append(s.Ignored, item)
			continue
		}
		*slot = &w
	}
	return s
}

func (s ArmorSet) worn() []*Worn {
	var out []*Worn
	for _, w := range []*Worn{s.Body, s.Shield} {
		if w != nil {
			out = append(out, w)
		}
	}
	return out
}

func (k *Kit) trained(a Armor) bool { return ArmorTrained(k.ArmorProfs, a) }

// untrainedBody is worn body armor without training: disadvantage on STR/DEX rolls and no spellcasting.
func (k *Kit) untrainedBody() *Worn {
	if b := k.Armor().Body; b != nil && !k.trained(b.Armor) {
		return b
	}
	return nil
}

// unarmored is the best base AC from features when no body armor is worn.
func (k *Kit) unarmored(shield bool) (int, string) {
	ac, src := 10+k.mod("DEX"), ""
	for _, f := range k.Features {
		for _, u := range UnarmoredFor(k.Edition, BaseName(f), k.Class, k.Species) {
			if shield && !u.Shield {
				continue
			}
			v := u.Base
			for _, m := range u.Mods {
				v += k.mod(m)
			}
			if v > ac {
				ac, src = v, u.Feature
			}
		}
	}
	return ac, src
}

// Bonus is one named flat bonus.
type Bonus struct {
	Name string
	N    int
}

type Bonuses []Bonus

func (bs Bonuses) Total() int {
	n := 0
	for _, b := range bs {
		n += b.N
	}
	return n
}

func (bs Bonuses) String() string {
	var parts []string
	for _, b := range bs {
		parts = append(parts, fmt.Sprintf("%s %+d", b.Name, b.N))
	}
	return strings.Join(parts, ", ")
}

func (k *Kit) boons() []Boon {
	var out []Boon
	for _, f := range k.Features {
		if b, ok := FeatureBoon(BaseName(f)); ok {
			out = append(out, b)
		}
	}
	for _, item := range k.Attuned {
		if b, ok := ItemBoon(item); ok {
			out = append(out, b)
		}
	}
	return out
}

func (k *Kit) acBonuses(s ArmorSet) Bonuses {
	if k.ACBonus != 0 {
		return Bonuses{{"ac_bonus", k.ACBonus}}
	}
	var out Bonuses
	for _, b := range k.boons() {
		if b.AC == 0 || b.Armored && s.Body == nil || b.Unarmored && (s.Body != nil || s.Shield != nil) {
			continue
		}
		out = append(out, Bonus{b.Name, b.AC})
	}
	return out
}

// AC is armor or unarmored base, plus a trained shield and bonuses; an untrained shield adds nothing (2024 rules).
func (k *Kit) AC() int {
	s := k.Armor()
	ac, _ := k.unarmored(s.Shield != nil)
	if b := s.Body; b != nil {
		ac = b.Total() + min(k.mod("DEX"), b.DexCap())
	}
	if sh := s.Shield; sh != nil && k.trained(sh.Armor) {
		ac += sh.Total()
	}
	return ac + k.acBonuses(s).Total()
}

// ArmorLines describes the AC sources, then the penalties of what is worn.
func (k *Kit) ArmorLines() (summary string, notes []string) {
	s := k.Armor()
	var parts []string
	if s.Body == nil {
		if ac, src := k.unarmored(s.Shield != nil); src != "" {
			parts = append(parts, fmt.Sprintf("%s (AC %d)", src, ac))
		}
	}
	for _, a := range s.worn() {
		parts = append(parts, fmt.Sprintf("%s (%v, AC %d)", a.Item, a.Kind, a.Total()))
	}
	if b := k.acBonuses(s); len(b) > 0 {
		parts = append(parts, b.String())
	}
	for _, a := range s.worn() {
		if a.Stealth {
			notes = append(notes, a.Item+": disadvantage on Stealth")
		}
	}
	if b := s.Body; b != nil && b.Str > k.Str {
		notes = append(notes, fmt.Sprintf("%s needs STR %d (have %d): speed -10 ft.", b.Item, b.Str, k.Str))
	}
	if b := k.untrainedBody(); b != nil {
		notes = append(notes, "untrained in "+b.Item+": disadvantage on STR/DEX rolls, no spellcasting")
	}
	if sh := s.Shield; sh != nil && !k.trained(sh.Armor) {
		notes = append(notes, "untrained in "+sh.Item+": no AC bonus")
	}
	if len(s.Ignored) > 0 {
		notes = append(notes, "ignored (one armor, one shield): "+strings.Join(s.Ignored, ", "))
	}
	return strings.Join(parts, ", "), notes
}

var leadingNumber = regexp.MustCompile(`\d+`)

// Speed drops the first listed speed by 10 ft. when heavy armor's Strength requirement is unmet.
func (k *Kit) Speed(speed string) string {
	b := k.Armor().Body
	if b == nil || b.Str == 0 || k.Str >= b.Str {
		return speed
	}
	done := false
	return leadingNumber.ReplaceAllStringFunc(speed, func(n string) string {
		if done {
			return n
		}
		done = true
		return strconv.Itoa(max(atoi(n)-10, 0))
	})
}

// Disadvantage lists why armor gives disadvantage on a roll of ability a.
func (k *Kit) Disadvantage(a string, stealth bool) []string {
	var why []string
	if stealth {
		for _, w := range k.Armor().worn() {
			if w.Stealth {
				why = append(why, w.Item+": disadvantage on Stealth")
			}
		}
	}
	if b := k.untrainedBody(); b != nil && (a == "STR" || a == "DEX") {
		why = append(why, "untrained in "+b.Item+": disadvantage on STR/DEX rolls")
	}
	return why
}

// SaveBonuses is the sheet's save bonus if set, else boons and Aura of Protection.
func (k *Kit) SaveBonuses() Bonuses {
	if k.SaveBonus != 0 {
		return Bonuses{{"save_bonus", k.SaveBonus}}
	}
	var out Bonuses
	for _, b := range k.boons() {
		if b.Saves != 0 {
			out = append(out, Bonus{b.Name, b.Saves})
		}
	}
	if Key(k.Class) == "paladin" && k.Level >= 6 && k.hasFeature(AuraOfProtection) {
		out = append(out, Bonus{AuraOfProtection, max(k.mod("CHA"), 1)})
	}
	return out
}

// CheckBonus is the flat bonus to ability checks, e.g. a Luckstone.
func (k *Kit) CheckBonus() int {
	n := 0
	for _, b := range k.boons() {
		n += b.Checks
	}
	return n
}

// Attack is a derived weapon or cantrip attack.
type Attack struct {
	Name    string
	Ability string // empty means the spellcasting ability
	Damage  dice.Dice
	Magic   int
	Hit     int    // extra to-hit, e.g. Archery
	Save    string // cantrip save ability
	NoMod   bool
	Count   int
	Weapon  bool
	// Untrained drops the proficiency bonus.
	Untrained bool
	Tags      []string
}

type heldWeapon struct {
	*Weapon
	item     string
	magic    int
	equipped bool
}

// weapons lists equipped weapons, then trained ones in the inventory.
func (k *Kit) weapons() []heldWeapon {
	var out []heldWeapon
	for i, item := range slices.Concat(k.Equipped, k.Inventory) {
		if _, armor := k.FindArmor(item); armor {
			continue
		}
		w, magic, ok := FindWeapon(k.Edition, item)
		equipped := i < len(k.Equipped)
		if ok && (equipped || WeaponTrained(k.WeaponProfs, w)) {
			out = append(out, heldWeapon{w, item, magic, equipped})
		}
	}
	return out
}

func (k *Kit) styles() map[Style]bool {
	out := map[Style]bool{}
	for _, f := range k.Features {
		out[FeatureStyle(BaseName(f))] = true
	}
	return out
}

// WeaponAttacks derives attacks from held weapons, fighting styles, and masteries.
func (k *Kit) WeaponAttacks() []Attack {
	held := k.weapons()
	styles := k.styles()
	shield := k.Armor().Shield != nil
	dual := len(slices.DeleteFunc(slices.Clone(held), func(h heldWeapon) bool { return !h.equipped })) > 1
	var out []Attack
	for _, h := range held {
		ab := "STR"
		if h.Ranged || h.Has("finesse") && k.mod("DEX") > k.mod("STR") {
			ab = "DEX"
		}
		name := h.Name
		if h.magic > 0 {
			name += fmt.Sprintf(" +%d", h.magic)
		}
		base := Attack{Name: name, Ability: ab, Magic: h.magic, Weapon: true,
			Untrained: !WeaponTrained(k.WeaponProfs, h.Weapon)}
		if h.DamageType != "" {
			base.Tags = append(base.Tags, h.DamageType)
		}
		if h.Mastery != "" && slices.ContainsFunc(k.Masteries, func(m string) bool { return Key(BaseName(m)) == Key(h.Name) }) {
			base.Tags = append(base.Tags, "mastery "+h.Mastery)
		}
		if h.Range != "" {
			base.Tags = append(base.Tags, h.Range+" ft.")
		}
		if h.Ranged && styles[Archery] {
			base.Hit = 2
			base.Tags = append(base.Tags, "Archery")
		}
		if base.Untrained {
			base.Tags = append(base.Tags, "untrained")
		}

		one := base
		one.Damage = parseDice(h.Damage)
		switch {
		case h.Ranged:
		case h.Has("two-handed"):
			k.greatWeapon(&one, styles)
		case styles[Dueling] && !dual && !h.Has("thrown"):
			one.Damage.Bonus += 2
			one.Tags = append(slices.Clone(one.Tags), "Dueling")
		}
		out = append(out, one)

		if h.Versatile != "" && !shield {
			two := base
			two.Name += " (two-handed)"
			two.Damage = parseDice(h.Versatile)
			k.greatWeapon(&two, styles)
			out = append(out, two)
		}
	}
	return out
}

// greatWeapon applies Great Weapon Fighting: 2014 rerolls 1s and 2s, 2024 treats them as 3s.
func (k *Kit) greatWeapon(a *Attack, styles map[Style]bool) {
	if !styles[GreatWeapon] {
		return
	}
	if k.Edition == E2014 {
		a.Damage.Reroll = 2
	} else {
		a.Damage.Floor = 3
	}
	a.Tags = append(slices.Clone(a.Tags), "GWF")
}

func parseDice(s string) dice.Dice {
	d, err := dice.Parse(s)
	if err != nil {
		return dice.Dice{}
	}
	return d
}

// CantripAttacks derives attacks from known cantrips, scaled by level.
func (k *Kit) CantripAttacks(cantrips []string) []Attack {
	tier := Tier(k.Level)
	var out []Attack
	for _, n := range cantrips {
		ct, ok := FindCantrip(k.Edition, n)
		if !ok {
			continue
		}
		for i, d := range ct.Damage {
			name := ct.Name
			if i > 0 {
				name += " (" + labelWord(d.Label) + ")"
			}
			a := Attack{Name: name, Damage: parseDice(d.Dice[tier]), Save: ct.Save,
				NoMod: !k.cantripBonus(ct.Name), Tags: []string{d.Label}}
			if ct.Beams {
				a.Count = tier + 1
			}
			out = append(out, a)
		}
	}
	return out
}

// labelWord picks "wounded" from "necrotic damage to wounded creature".
func labelWord(label string) string {
	if _, after, ok := strings.Cut(label, " to "); ok {
		return strings.Fields(after)[0]
	}
	return label
}

func (k *Kit) cantripBonus(cantrip string) bool {
	for _, f := range k.Features {
		only, ok := CantripBonus[Key(BaseName(f))]
		if ok && (only == nil || slices.Contains(only, Key(cantrip))) {
			return true
		}
	}
	return false
}

// MasteryList shows each mastery with its property, e.g. "Flail (Sap)".
func (k *Kit) MasteryList() []string {
	out := slices.Clone(k.Masteries)
	for i, m := range out {
		if w, _, ok := FindWeapon(k.Edition, m); ok && w.Mastery != "" && !strings.Contains(m, "(") {
			out[i] = fmt.Sprintf("%s (%s)", m, w.Mastery)
		}
	}
	return out
}

// StandardArmor lists the PHB armor table.
func StandardArmor() []Armor { return slices.Clone(standardArmor) }
