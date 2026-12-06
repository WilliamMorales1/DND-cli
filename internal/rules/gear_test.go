package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestArmorClass(t *testing.T) {
	all := []string{"All armor", "Shields"}
	tests := []struct {
		name     string
		dex      int
		profs    []string
		equipped []string
		custom   []Armor
		bonus    int
		want     int
	}{
		{"unarmored", 2, nil, nil, nil, 0, 12},
		{"leather", 3, all, []string{"Leather Armor"}, nil, 0, 14},
		{"gloves are not armor", 3, all, []string{"Leather Gloves"}, nil, 0, 13},
		{"studded british +2", 2, all, []string{"Studded Leather Armour +2"}, nil, 0, 16},
		{"medium caps dex", 4, all, []string{"Half Plate"}, nil, 0, 17},
		{"breastplate is not plate", 2, all, []string{"Breastplate"}, nil, 0, 16},
		{"heavy ignores dex", 4, all, []string{"Plate Armor", "Shield +1"}, nil, 1, 22},
		{"untrained shield", 0, []string{"Light armor"}, []string{"Shield"}, nil, 0, 10},
		{"custom", 2, all, []string{"Bark Hide"}, []Armor{{Name: "Bark Hide", Kind: MediumArmor, AC: 16}}, 0, 18},
	}
	for _, tt := range tests {
		k := &Kit{ArmorProfs: tt.profs, Equipped: tt.equipped, Custom: tt.custom, ACBonus: tt.bonus, Str: 15}
		k.Mods[1] = tt.dex
		if got := k.AC(); got != tt.want {
			t.Errorf("%s: AC %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestArmorEffects(t *testing.T) {
	k := &Kit{Str: 13, Equipped: []string{"Splint Armor"}}
	if got := k.Speed("30 ft., 60 ft. swim"); got != "20 ft., 60 ft. swim" {
		t.Errorf("speed %q", got)
	}
	if why := k.Disadvantage("DEX", true); len(why) != 2 {
		t.Errorf("untrained stealth DEX: %v", why)
	}
	if why := k.Disadvantage("WIS", false); len(why) != 0 {
		t.Errorf("WIS: %v", why)
	}
	k.ArmorProfs = []string{"Heavy armor"}
	if why := k.Disadvantage("STR", false); len(why) != 0 {
		t.Errorf("trained STR: %v", why)
	}
	k.Equipped = []string{"Mithral Splint Armor"}
	if why := k.Disadvantage("DEX", true); len(why) != 0 || k.Speed("30 ft.") != "30 ft." {
		t.Errorf("mithral: %v %q", why, k.Speed("30 ft."))
	}
}

// fighter has STR +4, DEX +1 and martial training.
func fighter(features ...string) *Kit {
	return &Kit{Edition: E2024, Class: "Fighter", Level: 5, Mods: [6]int{4, 1, 2, 1, 3, 0},
		Features: features, WeaponProfs: []string{"Simple weapons", "Martial weapons"}, ArmorProfs: []string{"All armor", "Shields"}}
}

func findAtk(t *testing.T, atks []Attack, name string) Attack {
	t.Helper()
	i := slices.IndexFunc(atks, func(a Attack) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("no %q in %v", name, atks)
	}
	return atks[i]
}

func TestWeaponAttacks(t *testing.T) {
	k := fighter("Dueling")
	k.Masteries = []string{"Longsword"}
	k.Equipped = []string{"Longsword +1", "Chain Mail"}
	k.Inventory = []string{"Whip"}
	atks := k.WeaponAttacks()
	ls := findAtk(t, atks, "Longsword +1")
	if ls.Magic != 1 || ls.Ability != "STR" || ls.Damage.String() != "1d8+2" || !strings.Contains(strings.Join(ls.Tags, ","), "mastery Sap") {
		t.Errorf("longsword %+v", ls)
	}
	if two := findAtk(t, atks, "Longsword +1 (two-handed)"); two.Damage.String() != "1d10" {
		t.Errorf("versatile %v", two.Damage)
	}
	if slices.ContainsFunc(atks, func(a Attack) bool { return a.Name == "Whip" }) {
		t.Error("attack from unequipped inventory weapon")
	}
	k.Equipped = []string{"Rapier", "8 Javelins"}
	atks = k.WeaponAttacks()
	if r := findAtk(t, atks, "Rapier"); r.Ability != "STR" {
		t.Errorf("finesse picks higher STR, got %v", r.Ability)
	}
	if j := findAtk(t, atks, "Javelin"); j.Damage.Bonus != 0 {
		t.Errorf("javelin %+v", j)
	}
	k.Equipped = []string{"Longsword +1"}
	k.Equipped = append(k.Equipped, "Shield")
	if slices.ContainsFunc(k.WeaponAttacks(), func(a Attack) bool { return strings.HasSuffix(a.Name, "(two-handed)") }) {
		t.Error("two-handed variant with shield")
	}
}

func TestWeaponUntrainedAndArchery(t *testing.T) {
	k := &Kit{Class: "Wizard", Level: 1, Mods: [6]int{4, 1}, Features: []string{"Fighting Style: Archery"},
		Equipped: []string{"Greataxe", "Longbow"}}
	atks := k.WeaponAttacks()
	if g := findAtk(t, atks, "Greataxe"); !g.Untrained {
		t.Errorf("greataxe %+v", g)
	}
	if b := findAtk(t, atks, "Longbow"); b.Ability != "DEX" || b.Hit != 2 {
		t.Errorf("longbow %+v", b)
	}
}

func TestGreatWeaponFighting(t *testing.T) {
	for ed, want := range map[Edition][2]int{E2014: {0, 2}, E2024: {3, 0}} {
		k := fighter("Great Weapon Fighting")
		k.Edition = ed
		k.Equipped = []string{"Greatsword", "Longsword"}
		atks := k.WeaponAttacks()
		if g := findAtk(t, atks, "Greatsword"); g.Damage.Floor != want[0] || g.Damage.Reroll != want[1] {
			t.Errorf("%v greatsword %+v", ed, g.Damage)
		}
		if l := findAtk(t, atks, "Longsword"); l.Damage.Floor != 0 || l.Damage.Reroll != 0 || l.Damage.Bonus != 0 {
			t.Errorf("%v one-handed longsword %+v", ed, l.Damage)
		}
	}
}

func TestCantripAttacks(t *testing.T) {
	k := &Kit{Class: "Warlock", Level: 11, Features: []string{"Agonizing Blast"}}
	atks := k.CantripAttacks([]string{"Eldritch Blast", "Fire Bolt"})
	if eb := findAtk(t, atks, "Eldritch Blast"); eb.Count != 3 || eb.NoMod || eb.Damage.String() != "1d10" {
		t.Errorf("eldritch blast %+v", eb)
	}
	if fb := findAtk(t, atks, "Fire Bolt"); !fb.NoMod || fb.Damage.String() != "3d10" {
		t.Errorf("fire bolt %+v", fb)
	}
}

func TestBonuses(t *testing.T) {
	k := fighter("Defense")
	k.Equipped = []string{"Chain Mail"}
	k.Attuned = []string{"Ring of Protection", "Luckstone"}
	if ac := k.AC(); ac != 16+1+1 {
		t.Errorf("AC %d", ac)
	}
	if s := k.SaveBonuses().Total(); s != 2 {
		t.Errorf("save bonus %d", s)
	}
	if n := k.CheckBonus(); n != 1 {
		t.Errorf("check bonus %d", n)
	}
	k.Equipped = nil
	if ac := k.AC(); ac != 10+1+1 {
		t.Errorf("unarmored AC %d: Defense needs armor", ac)
	}
	k.ACBonus, k.SaveBonus = 3, 5
	if ac, s := k.AC(), k.SaveBonuses().Total(); ac != 10+1+3 || s != 5 {
		t.Errorf("sheet bonuses: AC %d save %d", ac, s)
	}
	p := &Kit{Class: "Paladin", Level: 6, Features: []string{AuraOfProtection}}
	if s := p.SaveBonuses().Total(); s != 1 {
		t.Errorf("aura %d, want CHA 0 raised to +1", s)
	}
	p.Level = 5
	if s := p.SaveBonuses().Total(); s != 0 {
		t.Errorf("level 5 aura %d", s)
	}
}
