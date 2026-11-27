package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"

	"dnd/internal/rules"
)

func itoa(n int) string { return strconv.Itoa(n) }

func generate(cache, out string) error {
	t, err := loadFivetools(filepath.Join(cache, "5etools"))
	if err != nil {
		return err
	}
	d := &rules.Data{Classes: t.buildClasses(), Subclasses: t.buildSubclasses()}
	if d.Species, err = t.buildSpecies(); err != nil {
		return err
	}
	if d.Backgrounds, err = t.buildBackgrounds(); err != nil {
		return err
	}
	if d.Feats, err = t.buildFeats(); err != nil {
		return err
	}
	if d.Weapons, err = t.buildWeapons(); err != nil {
		return err
	}
	if d.Cantrips, err = t.buildCantrips(); err != nil {
		return err
	}
	if err := addWiki(d, t, filepath.Join(cache, "wikidot")); err != nil {
		return err
	}
	data, err := json.Marshal(d, jsontext.WithIndent(" "), json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(data, '\n'), 0o644)
}
