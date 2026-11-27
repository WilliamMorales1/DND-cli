package character

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strings"

	"dnd/internal/dice"
)

type Reset int

const (
	NoReset   Reset = iota // never recharges (consumables, stored spells)
	ShortRest              // short or long rest
	LongRest               // long rest
	Daily                  // dawn/sunset; restored by a long rest
)

// unsetReset marks a sheet resource that leaves reset to the rules data.
const unsetReset Reset = -1

func (r Reset) IsZero() bool { return r == unsetReset }

func (r Reset) String() string {
	if r < 0 {
		return ""
	}
	return [...]string{"", "SR", "LR", "day"}[r]
}

var resetNames = [...]string{"none", "short", "long", "daily"}

func (r Reset) MarshalText() ([]byte, error) { return []byte(resetNames[r]), nil }

func (r *Reset) UnmarshalText(b []byte) error {
	i := slices.Index(resetNames[:], strings.ToLower(string(b)))
	if i < 0 {
		return fmt.Errorf("unknown reset %q, want one of %s", b, strings.Join(resetNames[:], ", "))
	}
	*r = Reset(i)
	return nil
}

// Resource is a limited-use feature, spell slot, pool, or item charge.
type Resource struct {
	Name   string    `json:"name"`
	Max    int       `json:"max,omitzero"`
	MaxMod *Ability  `json:"max_mod,omitzero"` // max is this ability's modifier (min 1), overriding Max
	Left   int       `json:"left"`             // always written: absent means full on load
	Reset  Reset     `json:"reset,omitzero"`
	Dice   dice.Dice `json:"dice,omitzero"`  // rolled once per use spent; zero = none
	Heal   bool      `json:"heal,omitzero"`  // dice total (+CON mod per die) heals the character: hit dice
	Half   bool      `json:"half,omitzero"`  // long rest only regains half of max (min 1): hit dice
	Also   string    `json:"also,omitempty"` // another resource spent alongside, e.g. Channel Divinity
	Range  string    `json:"range,omitempty"`
}

// UnmarshalJSONFrom marks an absent "left" as -1 (full); decoder options such as RejectUnknownMembers carry through.
func (r *Resource) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	type plain Resource
	p := plain{Left: -1, Reset: unsetReset}
	if err := json.UnmarshalDecode(dec, &p); err != nil {
		return err
	}
	*r = Resource(p)
	return nil
}

func (r *Resource) String() string { return fmt.Sprintf("%s: %d/%d left", r.Name, r.Left, r.Max) }

func (c *Character) FindResource(query string) (*Resource, error) {
	i, err := Lookup(c.Resources, func(r *Resource) string { return r.Name }, query)
	if err != nil {
		return nil, fmt.Errorf("resource %q: %w", query, err)
	}
	return c.Resources[i], nil
}

// Spend uses n charges of r plus one of r.Also, rolling r.Dice per charge.
// Nothing changes unless all charges are available.
func (c *Character) Spend(w io.Writer, r *Resource, n int) error {
	if r.Left < n {
		return fmt.Errorf("not enough %s: %d/%d left", r.Name, r.Left, r.Max)
	}
	var also *Resource
	if r.Also != "" {
		var err error
		if also, err = c.FindResource(r.Also); err != nil {
			return err
		}
		if also.Left < 1 {
			return fmt.Errorf("%s also needs %s: 0/%d left", r.Name, also.Name, also.Max)
		}
		also.Left--
	}
	r.Left -= n
	fmt.Fprintf(w, "  %v\n", r)
	if also != nil {
		fmt.Fprintf(w, "  %v\n", also)
	}

	if r.Dice == (dice.Dice{}) {
		return nil
	}
	d := r.Dice
	if r.Heal {
		d = d.Plus(c.Mod(CON))
	}
	total := 0
	for range n {
		roll := d.Roll()
		fmt.Fprintf(w, "  %v\n", roll)
		total += max(roll.Int(), 0)
	}
	if r.Heal {
		c.Heal(total)
		fmt.Fprintf(w, "  healed %d, HP: %d/%d\n", total, c.HP, c.MaxHP)
	}
	return nil
}

func (r *Resource) Regain(n int) { r.Left = min(r.Left+n, r.Max) }

func (c *Character) Rest(long bool) {
	for _, r := range c.Resources {
		if r.Reset == NoReset || (!long && r.Reset != ShortRest) {
			continue
		}
		if r.Half {
			r.Regain(max(r.Max/2, 1))
		} else {
			r.Left = r.Max
		}
	}
	if long {
		c.HP = c.MaxHP
	}
}

// Summary is r's name, uses left, and reset on one line.
func (r *Resource) Summary() string {
	s := fmt.Sprintf("%s %d/%d", r.Name, r.Left, r.Max)
	if r.Reset != NoReset {
		s += " per " + r.Reset.String()
	}
	return s
}

// SpellSlots returns the resources that are spell slots, judged by name.
func (c *Character) SpellSlots() []*Resource {
	var out []*Resource
	for _, r := range c.Resources {
		if r.IsSlot() {
			out = append(out, r)
		}
	}
	return out
}

func (r *Resource) IsSlot() bool { return strings.Contains(strings.ToLower(r.Name), "slot") }
