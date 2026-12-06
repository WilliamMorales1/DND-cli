package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"dnd/internal/character"
	"dnd/internal/dice"
	"dnd/internal/wrap"
)

var commands []*command

// Set in init because cmdHelp and Complete read commands.
func init() {
	commands = []*command{
		{names: []string{"roll", "r"}, args: "<dice>", help: "roll/calc, e.g. 2d6+3, 4d6 >= 15", run: cmdRoll},
		{names: []string{"chars"}, help: "list characters", run: cmdChars},
		{
			names: []string{"use"}, args: "<name>", help: "pick character", mutates: true,
			complete: func(s *Session) []string { return names(s.Chars, charName) },
			run:      cmdUse,
		},
		{names: []string{"sheet"}, help: "character sheet", run: show(printSheet)},
		{
			names: []string{"check"}, args: "<ability> [adv|dis]", help: "ability check / saving throw", mode: true,
			complete: abilityList, run: cmdCheck(false),
		},
		{
			names: []string{"save"}, args: "<ability> [adv|dis]", mode: true,
			complete: abilityList, run: cmdCheck(true),
		},
		{
			names: []string{"skill"}, args: "<skill> [adv|dis]", help: "skill check", mode: true,
			complete: func(*Session) []string { return skillNames() },
			run:      cmdSkill,
		},
		{
			names: []string{"attack", "atk"}, args: "<name> [adv|dis]", help: "attack + damage",
			mutates: true, mode: true,
			complete: func(s *Session) []string { return names(s.Current.AllAttacks(), attackName) },
			run:      cmdAttack,
		},
		{
			names: []string{"init"}, args: "[adv|dis]", help: "initiative",
			complete: func(*Session) []string { return []string{"adv", "dis"} },
			run:      cmdInit,
		},
		{names: []string{"dmg"}, args: "<expr>", help: "damage / heal HP", mutates: true, run: cmdHP((*character.Character).Damage)},
		{names: []string{"heal"}, args: "<expr>", mutates: true, run: cmdHP((*character.Character).Heal)},
		{names: []string{"res"}, help: "limited uses", run: show(printResources)},
		{
			names: []string{"spend"}, args: "<resource> [n]", help: "spend / regain resource uses", mutates: true,
			complete: resourceNames, run: cmdSpend(true),
		},
		{
			names: []string{"regain"}, args: "<resource> [n]", mutates: true,
			complete: resourceNames, run: cmdSpend(false),
		},
		{
			names: []string{"rest"}, args: "short|long", help: "short or long rest", mutates: true,
			complete: func(*Session) []string { return []string{"short", "long"} },
			run:      cmdRest,
		},
		{names: []string{"inv"}, help: "inventory", run: show(printInventory)},
		{names: []string{"gold"}, args: "[+n|-n|n]", help: "show/change gold", mutates: true, run: cmdGold},
		{names: []string{"add"}, args: "<item>|<n> <item>", help: "add / remove item (stacks merge)", mutates: true, run: cmdAdd},
		{
			names: []string{"rm"}, args: "<item> [n|all]", mutates: true,
			complete: func(s *Session) []string {
				return slices.Concat(s.Current.Inventory, s.Current.Equipped, s.Current.Thrown)
			},
			run: cmdThrown((*character.Character).Remove, "removed"),
		},
		{
			names: []string{"throw", "expend"}, args: "<item> [n|all]", help: "mark thrown/used; pickup returns, lose drops", mutates: true,
			complete: func(s *Session) []string { return slices.Concat(s.Current.Equipped, s.Current.Inventory) },
			run:      cmdThrown((*character.Character).Throw, "thrown"),
		},
		{
			names: []string{"pickup"}, args: "<item> [n|all]", mutates: true,
			complete: func(s *Session) []string { return s.Current.Thrown },
			run:      cmdThrown((*character.Character).Pickup, "picked up"),
		},
		{
			names: []string{"lose"}, args: "<item> [n|all]", mutates: true,
			complete: func(s *Session) []string { return s.Current.Thrown },
			run:      cmdThrown((*character.Character).Lose, "lost"),
		},
		{
			names: []string{"attune"}, args: "<item>", help: "attune / unattune to item", mutates: true,
			complete: func(s *Session) []string { return s.Current.Inventory },
			run:      cmdAttune(true),
		},
		{
			names: []string{"unattune"}, args: "<item>", mutates: true,
			complete: func(s *Session) []string { return s.Current.Attuned },
			run:      cmdAttune(false),
		},
		{
			names: []string{"equip"}, args: "<item>", help: "equip / unequip item", mutates: true,
			complete: func(s *Session) []string { return s.Current.Inventory },
			run:      cmdEquip(true),
		},
		{
			names: []string{"unequip"}, args: "<item>", mutates: true,
			complete: func(s *Session) []string { return s.Current.Equipped },
			run:      cmdEquip(false),
		},
		{names: []string{"spells"}, help: "list spells", run: show(printSpells)},
		{
			names: []string{"prepare", "prep"}, args: "<spell>", help: "prepare / unprepare spell", mutates: true,
			run: cmdPrepare,
		},
		{
			names: []string{"unprepare", "unprep"}, args: "<spell>", mutates: true,
			complete: preparedNames, run: cmdUnprepare,
		},
		{
			names: []string{"profs"}, help: "proficiencies",
			run: show(printProfs),
		},
		{
			names: []string{"search", "lookup"}, args: "[kind] <name>[|source]", help: "5etools lookup",
			complete: searchOptions, run: cmdSearch,
		},
		{
			names: []string{"note"}, args: "[name]", help: "your notes on an item, spell, attack, ...",
			complete: noteNames, run: cmdNote,
		},
		{names: []string{"clear", "cls"}, help: "clear screen", run: cmdClear},
		{names: []string{"help", "h", "?"}, help: "this list", run: cmdHelp},
		{names: []string{"quit", "exit", "q"}, help: "exit", run: func(*Session, []string) error { return errQuit }},
	}
}

func show(printTo func(io.Writer, *character.Character)) func(*Session, []string) error {
	return func(s *Session, _ []string) error {
		printTo(stdout, s.Current)
		return nil
	}
}

func names[T any](items []T, name func(T) string) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = name(it)
	}
	return out
}

func charName(c *character.Character) string { return c.Name }

func attackName(a character.Attack) string { return a.Name }

func resourceName(r *character.Resource) string { return r.Name }

func spellName(s character.Spell) string { return s.Name }

func skillNames() []string {
	out := make([]string, character.NumSkills)
	for s := range character.NumSkills {
		out[s] = s.String()
	}
	return out
}

func abilityList(*Session) []string {
	out := make([]string, character.NumAbilities)
	for a := range character.NumAbilities {
		out[a] = a.String()
	}
	return out
}

func resourceNames(s *Session) []string { return names(s.Current.Resources, resourceName) }

func noteNames(s *Session) []string {
	return slices.SortedFunc(maps.Keys(s.Current.Notes), character.NaturalCompare)
}

func preparedNames(s *Session) []string {
	if s.Current.Spellcasting == nil {
		return nil
	}
	return names(s.Current.Spellcasting.Prepared, spellName)
}

// splitMode peels a trailing adv|dis off args. Names may contain spaces.
func splitMode(args []string) (string, dice.Mode) {
	if len(args) > 1 {
		if m, ok := dice.ParseMode(args[len(args)-1]); ok {
			return strings.Join(args[:len(args)-1], " "), m
		}
	}
	return strings.Join(args, " "), dice.Normal
}

// splitCount peels a trailing number off args, defaulting to 1.
func splitCount(args []string) (string, int) {
	if len(args) > 1 {
		if n, err := strconv.Atoi(args[len(args)-1]); err == nil {
			return strings.Join(args[:len(args)-1], " "), n
		}
	}
	return strings.Join(args, " "), 1
}

func cmdChars(s *Session, _ []string) error {
	for _, c := range s.Chars {
		mark := " "
		if c == s.Current {
			mark = ">"
		}
		fmt.Fprintf(stdout, "  %s %s (level %d %s)\n", mark, c.Name, c.Level, c.Class)
	}
	return nil
}

func cmdUse(s *Session, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	query := strings.Join(args, " ")
	i, err := character.Lookup(s.Chars, charName, query)
	if err != nil {
		return fmt.Errorf("character %q: %w", query, err)
	}
	s.Current = s.Chars[i]
	fmt.Fprintf(stdout, "  now playing %s\n", s.Current.Name)
	return nil
}

func cmdNote(s *Session, args []string) error {
	c, keys := s.Current, noteNames(s)
	width, _ := termStyle()
	if len(args) == 0 {
		if len(keys) == 0 {
			fmt.Fprintln(stdout, "  no notes")
		}
		for _, k := range keys {
			fmt.Fprintf(stdout, "  %s:\n", k)
			wrap.Hang(stdout, "", c.Notes[k], 4, width)
		}
		return nil
	}
	query := strings.Join(args, " ")
	i, err := character.Lookup(keys, func(k string) string { return k }, query)
	if err != nil {
		return fmt.Errorf("no note for %q: %w", query, err)
	}
	fmt.Fprintf(stdout, "  %s:\n", keys[i])
	wrap.Hang(stdout, "", c.Notes[keys[i]], 4, width)
	return nil
}

func cmdClear(*Session, []string) error {
	// 3J also drops scrollback, matching clear(1).
	fmt.Fprint(stdout, "\x1b[H\x1b[2J\x1b[3J")
	return nil
}

func cmdHelp(*Session, []string) error {
	fmt.Fprintln(stdout, "Commands:")
	for i, c := range commands {
		if c.help == "" {
			continue
		}
		var name strings.Builder
		name.WriteString(c.names[0])
		for _, next := range commands[i+1:] {
			if next.help != "" {
				break
			}
			name.WriteString("|")
			name.WriteString(next.names[0])
		}
		fmt.Fprintf(stdout, "  %-31s %s\n", strings.TrimSpace(name.String()+" "+c.args), c.help)
	}
	fmt.Fprintln(stdout, "Tab, Right, End complete.")
	return nil
}
