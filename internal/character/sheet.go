package character

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"dnd/internal/rules"
)

// sheetFile is one characters/<slug>.json: the sheet and its play state.
type sheetFile struct {
	Schema     string `json:"$schema,omitempty"`
	*Character `json:",inline"`
}

const (
	currentName   = ".current"
	schemaName    = "character.schema.json"
	exampleSuffix = ".example.json"
	knownName     = "known.schema.json"
	schemaRef     = "./" + schemaName
)

// LoadRoster reads every *.json in dir and returns the characters plus the
// one named in dir/.current (first by filename if unset or unknown).
func LoadRoster(dir string) ([]*Character, *Character, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, nil, err
	}
	paths = slices.DeleteFunc(paths, func(p string) bool {
		base := filepath.Base(p)
		return base == schemaName || base == knownName || strings.HasSuffix(base, exampleSuffix)
	})
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("%s: no character files", dir)
	}
	var chars []*Character
	seen := map[string]bool{}
	var errs []error
	for _, p := range paths {
		c, err := Load(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if c.Name == "" || seen[c.Name] {
			errs = append(errs, fmt.Errorf("%s: missing or duplicate name %q", p, c.Name))
		}
		seen[c.Name] = true
		chars = append(chars, c)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}

	current := chars[0]
	name, err := os.ReadFile(filepath.Join(dir, currentName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	for _, c := range chars {
		if c.Name == strings.TrimSpace(string(name)) {
			current = c
		}
	}
	return chars, current, nil
}

func Load(path string) (*Character, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// -1 survives an absent "hp" key and means full.
	f := sheetFile{Character: &Character{HP: -1}}
	if err := json.Unmarshal(data, &f, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c := f.Character
	c.path, c.modTime = path, fi.ModTime()
	if err := c.checkVersion(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// A second decode keeps the sheet as written so saves don't bake in derived values.
	base := &Character{HP: -1}
	if err := json.Unmarshal(data, &sheetFile{Character: base}); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.base = base
	if err := c.derive(os.Stderr); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.HP < 0 {
		c.HP = c.MaxHP
	}
	c.HP = min(c.HP, c.MaxHP)
	for _, r := range c.Resources {
		if r.MaxMod != nil {
			r.Max = max(c.Mod(*r.MaxMod), 1)
		}
		if r.Left < 0 {
			r.Left = r.Max
		}
		r.Left = min(r.Left, r.Max)
	}
	return c, nil
}

// Save writes each character file whose content changed, then the current name.
func Save(dir string, chars []*Character, current *Character) error {
	var errs []error
	for _, c := range chars {
		errs = append(errs, saveSheet(c))
	}
	errs = append(errs, writeIfChanged(filepath.Join(dir, currentName), []byte(current.Name+"\n")))
	return errors.Join(errs...)
}

func saveSheet(c *Character) error {
	c.sortLists()
	out := c.written()
	data, err := json.Marshal(sheetFile{Schema: schemaRef, Character: out},
		jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return err
	}
	// A failed reload leaves an outside edit on disk; don't overwrite it.
	if fi, err := os.Stat(c.path); err == nil && !fi.ModTime().Equal(c.modTime) {
		return fmt.Errorf("%s changed on disk and failed to load; not saved", c.path)
	}
	if err := writeIfChanged(c.path, append(data, '\n')); err != nil {
		return err
	}
	if fi, err := os.Stat(c.path); err == nil {
		c.modTime = fi.ModTime()
	}
	return nil
}

// writeIfChanged replaces path atomically (temp file, then rename), skipping
// files that already hold data, keeping the existing file mode.
func writeIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".save-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// written is the sheet as loaded with c's play state applied.
func (c *Character) written() *Character {
	out := *c.base
	out.HP, out.Gold = c.HP, c.Gold
	out.Attuned, out.Equipped, out.Inventory, out.Thrown = c.Attuned, c.Equipped, c.Inventory, c.Thrown
	if c.Spellcasting != nil && (out.Spellcasting != nil || len(c.Spellcasting.Prepared) > 0) {
		sc := Spellcasting{Ability: noAbility}
		if out.Spellcasting != nil {
			sc = *out.Spellcasting
		}
		sc.Prepared = c.Spellcasting.Prepared
		out.Spellcasting = &sc
	}
	left := map[string]*Resource{}
	for _, r := range c.Resources {
		left[rules.Key(r.Name)] = r
	}
	out.Resources = nil
	for _, br := range c.base.Resources {
		rr := *br
		if r := left[rules.Key(br.Name)]; r != nil {
			rr.Left = r.Left
			delete(left, rules.Key(br.Name))
			if rr == (Resource{Name: br.Name, Left: r.Max, Reset: unsetReset}) {
				continue // a patch back at full says nothing
			}
		}
		out.Resources = append(out.Resources, &rr)
	}
	// Derived resources reach the file only as {name, left} once spent.
	for _, r := range c.Resources {
		if left[rules.Key(r.Name)] != nil && r.Left < r.Max {
			out.Resources = append(out.Resources, &Resource{Name: r.Name, Left: r.Left, Reset: unsetReset})
		}
	}
	return &out
}

// sortLists orders mutable lists in place so the sheet and save stay tidy
// however items were added.
func (c *Character) sortLists() {
	slices.SortStableFunc(c.Resources, func(a, b *Resource) int { return NaturalCompare(a.Name, b.Name) })
	for _, l := range [][]string{c.Attuned, c.Equipped, c.Inventory, c.Thrown} {
		slices.SortStableFunc(l, NaturalCompare)
	}
}

// Path is the sheet file the character was loaded from.
func (c *Character) Path() string { return c.path }

// Changed reports whether the sheet file was modified since load or last save.
func (c *Character) Changed() bool {
	fi, err := os.Stat(c.path)
	return err == nil && !fi.ModTime().Equal(c.modTime)
}
