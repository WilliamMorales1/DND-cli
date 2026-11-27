package main

import (
	"fmt"
	"slices"
	"strings"

	"dnd/internal/character"
	"dnd/internal/fivetools"
)

// casting returns the current character's spellcasting for a command needing args.
func casting(s *Session, args []string) (*character.Spellcasting, error) {
	switch {
	case len(args) == 0:
		return nil, errUsage
	case s.Current.Spellcasting == nil:
		return nil, fmt.Errorf("%s has no spellcasting", s.Current.Name)
	}
	return s.Current.Spellcasting, nil
}

func cmdPrepare(s *Session, args []string) error {
	sc, err := casting(s, args)
	if err != nil {
		return err
	}
	entry, err := s.findOne(fivetools.Query{Text: strings.Join(args, " "), Kind: fivetools.Spell})
	if err != nil {
		return err
	}
	if err := sc.Prepare(entry); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "  prepared %s (%s level), %d/%d\n", entry.Name, fivetools.Ordinal(entry.Level), len(sc.Prepared), sc.PrepLimit)
	return nil
}

func cmdUnprepare(s *Session, args []string) error {
	sc, err := casting(s, args)
	if err != nil {
		return err
	}
	query := strings.Join(args, " ")
	i, err := character.Lookup(sc.Prepared, spellName, query)
	if err != nil {
		return fmt.Errorf("prepared spell %q: %w", query, err)
	}
	name := sc.Prepared[i].Name
	sc.Prepared = slices.Delete(sc.Prepared, i, i+1)
	fmt.Fprintf(stdout, "  unprepared %s, %d/%d\n", name, len(sc.Prepared), sc.PrepLimit)
	return nil
}
