package character

import (
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func derived(t *testing.T, sheet string) *Character {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(sheet), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func res(t *testing.T, c *Character, name string) *Resource {
	t.Helper()
	for _, r := range c.Resources {
		if r.Name == name {
			return r
		}
	}
	var have []string
	for _, r := range c.Resources {
		have = append(have, r.Summary())
	}
	t.Fatalf("no resource %q in %v", name, have)
	return nil
}

const abilities = `"abilities": {"STR": 18, "DEX": 12, "CON": 14, "INT": 12, "WIS": 16, "CHA": 10}`

func TestDeriveFighter2024(t *testing.T) {
	c := derived(t, `{"name": "S", "class": "Fighter", "subclass": "Sorrow Knight", "species": "Aasimar",
		"background": "Guard", "level": 5, `+abilities+`}`)
	if c.MaxHP != 44 {
		t.Errorf("max hp %d, want 44", c.MaxHP)
	}
	if !c.SaveProfs.Has(STR) || !c.SaveProfs.Has(CON) {
		t.Errorf("saves %v", c.SaveProfs)
	}
	if !c.InitProf {
		t.Error("Alert from Guard should give init prof")
	}
	if !slices.Contains(c.Features, "Darkvision 120 ft.") {
		t.Errorf("features %v lack Darkvision 120 ft.", c.Features)
	}
	if r := res(t, c, "Despairing Strike"); r.Max != 3 || r.Reset != ShortRest || r.Dice.Sides != 8 {
		t.Errorf("Despairing Strike %+v", r)
	}
	if r := res(t, c, "Hit Dice"); r.Max != 5 || r.Dice.Sides != 10 || !r.Heal || !r.Half {
		t.Errorf("Hit Dice %+v", r)
	}
	if c.Spellcasting != nil {
		t.Errorf("fighter got spellcasting %+v", c.Spellcasting)
	}
	if c.Speed != "30 ft." {
		t.Errorf("speed %q", c.Speed)
	}
}

func TestDeriveCleric2014(t *testing.T) {
	c := derived(t, `{"name": "Y", "version": "5e", "class": "Cleric", "subclass": "Ambition Domain",
		"level": 13, `+abilities+`}`)
	sc := c.Spellcasting
	if sc == nil {
		t.Fatal("no spellcasting")
	}
	if sc.Ability != WIS || sc.MaxLevel != 7 || sc.PrepLimit != 16 {
		t.Errorf("spellcasting %+v", sc)
	}
	if r := res(t, c, "7th Slot"); r.Max != 1 || r.Reset != LongRest {
		t.Errorf("7th Slot %+v", r)
	}
	if !slices.ContainsFunc(sc.Fixed, func(l SpellList) bool { return l.Source == "Ambition Domain" }) {
		t.Errorf("fixed %v lack domain spells", sc.Fixed)
	}
	if r := res(t, c, "Channel Divinity"); r.Max != 2 || r.Reset != ShortRest {
		t.Errorf("Channel Divinity %+v", r)
	}
}

func TestDeriveWarlockPact(t *testing.T) {
	c := derived(t, `{"name": "W", "version": "5e", "class": "Warlock", "level": 7, `+abilities+`}`)
	if r := res(t, c, "Pact Slot (4th)"); r.Max != 2 || r.Reset != ShortRest {
		t.Errorf("pact slot %+v", r)
	}
	if c.Spellcasting == nil || c.Spellcasting.MaxLevel != 4 {
		t.Errorf("spellcasting %+v", c.Spellcasting)
	}
}

func TestSheetWins(t *testing.T) {
	c := derived(t, `{"name": "S", "class": "Fighter", "level": 5, "max_hp": 50, "speed": "25 ft.",
		"features": ["Second Wind (homebrew)"], `+abilities+`,
		"resources": [{"name": "Second Wind", "reset": "long", "left": 1}, {"name": "Lucky Coin", "max": 1}]}`)
	if c.MaxHP != 50 || c.Speed != "25 ft." {
		t.Errorf("hp %d speed %q", c.MaxHP, c.Speed)
	}
	if r := res(t, c, "Second Wind"); r.Reset != LongRest || r.Left != 1 || r.Max != 3 {
		t.Errorf("Second Wind %+v", r)
	}
	if r := res(t, c, "Lucky Coin"); r.Reset != NoReset || r.Max != 1 {
		t.Errorf("Lucky Coin %+v", r)
	}
	if slices.Contains(c.Features, "Second Wind") || !slices.Contains(c.Features, "Second Wind (homebrew)") {
		t.Errorf("features %v", c.Features)
	}
}

func TestSaveWritesOnlySheet(t *testing.T) {
	sheet := `{"name": "S", "class": "Fighter", "level": 5, ` + abilities + `}`
	c := derived(t, sheet)
	res(t, c, "Action Surge").Left = 0
	if err := saveSheet(c); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(c.path)
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"max_hp", "save_profs", "features", "speed", "spellcasting"} {
		if _, ok := raw[k]; ok {
			t.Errorf("saved derived field %q", k)
		}
	}
	if !strings.Contains(string(data), `"name": "Action Surge",`+"\n"+`      "left": 0`) {
		t.Errorf("spent derived resource not saved as patch:\n%s", data)
	}
	c2, err := Load(c.path)
	if err != nil {
		t.Fatal(err)
	}
	if r := res(t, c2, "Action Surge"); r.Left != 0 || r.Max != 1 {
		t.Errorf("reloaded Action Surge %+v", r)
	}
	c2.Rest(true)
	if err := saveSheet(c2); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(c.path)
	if strings.Contains(string(data), "Action Surge") {
		t.Errorf("full patch kept after rest:\n%s", data)
	}
}

func TestBadVersion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(p, []byte(`{"name": "S", "version": "4e", "class": "Fighter", "level": 1, `+abilities+`}`), 0o644)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "4e") {
		t.Errorf("err %v", err)
	}
}

func TestUnknownOptionsWarn(t *testing.T) {
	c := &Character{Name: "H", Class: "Homebrewer", Species: "Moonfolk", Level: 3, MaxHP: 20}
	var b strings.Builder
	if err := c.derive(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `class "Homebrewer"`) || !strings.Contains(b.String(), `species "Moonfolk"`) {
		t.Errorf("warnings %q", b.String())
	}
	if err := (&Character{Name: "H", Class: "Homebrewer", Level: 3}).derive(io.Discard); err == nil {
		t.Error("missing max_hp with unknown class should fail")
	}
}

func attack(t *testing.T, c *Character, name string) Attack {
	t.Helper()
	a, err := c.FindAttack(name)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != name {
		t.Fatalf("found %q for %q", a.Name, name)
	}
	return a
}

func TestWeaponToHit(t *testing.T) {
	c := derived(t, `{"name": "S", "class": "Fighter", "level": 5, "features": ["Dueling"], "masteries": ["Longsword"], `+abilities+`,
		"equipped": ["Longsword +1", "Chain Mail"], "inventory": ["8 Javelins", "Rapier", "Whip"]}`)
	ls := attack(t, c, "Longsword +1")
	if c.ToHit(ls) != 4+3+1 || ls.Damage.Plus(c.DamageBonus(ls)).String() != "1d8+7" {
		t.Errorf("longsword hit %d dmg %v", c.ToHit(ls), ls.Damage.Plus(c.DamageBonus(ls)))
	}
	if !strings.Contains(strings.Join(ls.Tags, ","), "mastery Sap") {
		t.Errorf("tags %v", ls.Tags)
	}
	two := attack(t, c, "Longsword +1 (two-handed)")
	if two.Damage.String() != "1d10" {
		t.Errorf("versatile %v", two.Damage)
	}
	if _, err := c.FindAttack("Whip"); err == nil {
		t.Error("attack from unequipped inventory weapon")
	}
	c.Equipped = []string{"Rapier", "8 Javelins"}
	if r := attack(t, c, "Rapier"); r.Ability != STR {
		t.Errorf("finesse picks higher STR, got %v", r.Ability)
	}
	if j := attack(t, c, "Javelin"); j.Ability != STR || j.Damage.Bonus != 0 {
		t.Errorf("javelin %+v", j)
	}
	c.Equipped = []string{"Longsword +1", "Shield"}
	if _, err := c.FindAttack("Longsword +1 (two-handed)"); err == nil {
		t.Error("two-handed variant with shield")
	}
}

func TestCantripDerived(t *testing.T) {
	c := derived(t, `{"name": "Y", "version": "5e", "class": "Cleric", "subclass": "Ambition Domain", "level": 13, `+abilities+`,
		"spellcasting": {"cantrips": ["Toll the Dead", "Sacred Flame"]}}`)
	td := attack(t, c, "Toll the Dead (wounded)")
	if td.Damage.String() != "3d12" || td.NoMod || td.Save == nil || *td.Save != WIS {
		t.Errorf("toll the dead %+v", td)
	}
	w := derived(t, `{"name": "W", "class": "Warlock", "level": 11, "features": ["Agonizing Blast"], `+abilities+`,
		"spellcasting": {"cantrips": ["Eldritch Blast", "Fire Bolt"]}}`)
	if eb := attack(t, w, "Eldritch Blast"); eb.Count != 3 || eb.NoMod || eb.Damage.String() != "1d10" {
		t.Errorf("eldritch blast %+v", eb)
	}
	if fb := attack(t, w, "Fire Bolt"); !fb.NoMod || fb.Damage.String() != "3d10" {
		t.Errorf("fire bolt %+v", fb)
	}
}

func TestSheetAttackWins(t *testing.T) {
	c := derived(t, `{"name": "S", "class": "Fighter", "level": 1, `+abilities+`, "equipped": ["Flail"],
		"attacks": [{"name": "Flail", "ability": "STR", "damage": "2d8"}]}`)
	if n := len(c.AllAttacks()); n != 1 || attack(t, c, "Flail").Damage.String() != "2d8" {
		t.Errorf("attacks %v", c.AllAttacks())
	}
}

func TestUnarmoredAC(t *testing.T) {
	cases := []struct {
		sheet string
		want  int
	}{
		{`"class": "Monk", "level": 1`, 10 + 1 + 3},
		{`"class": "Monk", "level": 1, "equipped": ["Shield"]`, 10 + 1}, // untrained shield adds nothing
		{`"class": "Barbarian", "level": 1, "equipped": ["Shield"]`, 10 + 1 + 2 + 2},
		{`"version": "5e", "class": "Sorcerer", "subclass": "Draconic Bloodline", "level": 1`, 13 + 1},
		{`"class": "Sorcerer", "subclass": "Draconic Sorcery", "level": 3`, 10 + 1 + 0},
		{`"class": "Wizard", "level": 1, "features": ["Natural Armor"], "species": "Tortle"`, 17},
	}
	for _, tc := range cases {
		c := derived(t, `{"name": "U", `+tc.sheet+`, `+abilities+`}`)
		if got := c.ArmorClass(); got != tc.want {
			t.Errorf("%s: AC %d, want %d", tc.sheet, got, tc.want)
		}
	}
}

func TestBoonsDerived(t *testing.T) {
	c := derived(t, `{"name": "B", "class": "Fighter", "level": 1, "features": ["Defense"], `+abilities+`,
		"equipped": ["Chain Mail"], "attuned": ["Ring of Protection", "Luckstone"]}`)
	if ac := c.ArmorClass(); ac != 16+1+1 {
		t.Errorf("AC %d", ac)
	}
	if s := c.SaveMod(DEX); s != 1+1+1 {
		t.Errorf("DEX save %d", s)
	}
	if m := c.CheckMod(WIS); m != 3+1 {
		t.Errorf("WIS check %d", m)
	}
	c.Equipped = nil
	if ac := c.ArmorClass(); ac != 10+1+1 {
		t.Errorf("unarmored AC %d: Defense needs armor", ac)
	}
	c.ACBonus, c.SaveBonus = 3, 5
	if ac, s := c.ArmorClass(), c.SaveMod(DEX); ac != 10+1+3 || s != 1+5 {
		t.Errorf("sheet bonuses: AC %d save %d", ac, s)
	}
}

func TestAuraOfProtection(t *testing.T) {
	c := derived(t, `{"name": "P", "version": "5e", "class": "Paladin", "level": 6, `+abilities+`}`)
	if s := c.SaveMod(INT); s != 1+1 {
		t.Errorf("INT save %d, want CHA 0 raised to +1", s)
	}
	c = derived(t, `{"name": "P", "version": "5e", "class": "Paladin", "level": 5, `+abilities+`}`)
	if s := c.SaveMod(INT); s != 1 {
		t.Errorf("level 5 INT save %d", s)
	}
}
