package character

import (
	"encoding/json/v2"
	"fmt"
	"strings"
)

type Ability int

const (
	STR Ability = iota
	DEX
	CON
	INT
	WIS
	CHA
	NumAbilities
)

var abilityNames = [NumAbilities][2]string{
	{"STR", "strength"},
	{"DEX", "dexterity"},
	{"CON", "constitution"},
	{"INT", "intelligence"},
	{"WIS", "wisdom"},
	{"CHA", "charisma"},
}

func (a Ability) String() string { return abilityNames[a][0] }

func (a Ability) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

func (a *Ability) UnmarshalText(b []byte) error {
	v, ok := ParseAbility(string(b))
	if !ok {
		return fmt.Errorf("unknown ability %q", b)
	}
	*a = v
	return nil
}

// Scores is the six ability scores, written in JSON as {"STR": 10, ...}.
type Scores [NumAbilities]int

// MarshalJSON keeps sheet order (STR..CHA); a map would sort alphabetically.
func (s Scores) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for a, v := range s {
		if a > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, "%q:%d", Ability(a), v)
	}
	return append(b, '}'), nil
}

func (s *Scores) UnmarshalJSON(b []byte) error {
	var m map[Ability]int
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	for a := range NumAbilities {
		v, ok := m[a]
		if !ok {
			return fmt.Errorf("missing ability score %v", a)
		}
		s[a] = v
	}
	return nil
}

// ParseAbility accepts the short or long name, any case.
func ParseAbility(s string) (Ability, bool) {
	for a, names := range abilityNames {
		if strings.EqualFold(s, names[0]) || strings.EqualFold(s, names[1]) {
			return Ability(a), true
		}
	}
	return 0, false
}

type Skill int

type skillInfo struct {
	name    string
	ability Ability
}

var skills = []skillInfo{
	{"Acrobatics", DEX},
	{"Animal Handling", WIS},
	{"Arcana", INT},
	{"Athletics", STR},
	{"Deception", CHA},
	{"History", INT},
	{"Insight", WIS},
	{"Intimidation", CHA},
	{"Investigation", INT},
	{"Medicine", WIS},
	{"Nature", INT},
	{"Perception", WIS},
	{"Performance", CHA},
	{"Persuasion", CHA},
	{"Religion", INT},
	{"Sleight of Hand", DEX},
	{"Stealth", DEX},
	{"Survival", WIS},
}

const (
	Acrobatics Skill = iota
	AnimalHandling
	Arcana
	Athletics
	Deception
	History
	Insight
	Intimidation
	Investigation
	Medicine
	Nature
	Perception
	Performance
	Persuasion
	Religion
	SleightOfHand
	Stealth
	Survival
	NumSkills
)

func (s Skill) String() string { return skills[s].name }

func (s Skill) Ability() Ability { return skills[s].ability }

func (s Skill) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText wants the full name; ParseSkill's prefix match is too loose for sheets.
func (s *Skill) UnmarshalText(b []byte) error {
	for i, sk := range skills {
		if squash(sk.name) == squash(string(b)) {
			*s = Skill(i)
			return nil
		}
	}
	return fmt.Errorf("unknown skill %q", b)
}

var squasher = strings.NewReplacer(" ", "", "_", "")

func squash(s string) string { return strings.ToLower(squasher.Replace(s)) }

// ParseSkill matches a prefix, ignoring case and spaces: "sleight", "perc".
func ParseSkill(s string) (Skill, bool) {
	needle := squash(s)
	for i, sk := range skills {
		if needle != "" && strings.HasPrefix(squash(sk.name), needle) {
			return Skill(i), true
		}
	}
	return 0, false
}

// Set is a bitset of small enum values.
type Set[T ~int] uint64

func SetOf[T ~int](vs ...T) Set[T] {
	var s Set[T]
	for _, v := range vs {
		s |= 1 << v
	}
	return s
}

func (s Set[T]) Has(v T) bool { return s&(1<<v) != 0 }

// MarshalJSON writes s as a list of T's text forms.
func (s Set[T]) MarshalJSON() ([]byte, error) {
	vs := []T{}
	for v := range T(64) {
		if s.Has(v) {
			vs = append(vs, v)
		}
	}
	return json.Marshal(vs)
}

func (s *Set[T]) UnmarshalJSON(b []byte) error {
	var vs []T
	if err := json.Unmarshal(b, &vs); err != nil {
		return err
	}
	*s = SetOf(vs...)
	return nil
}
