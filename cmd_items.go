package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"dnd/internal/character"
)

func cmdGold(s *Session, args []string) error {
	c := s.Current
	switch len(args) {
	case 0:
	case 1:
		n, err := strconv.Atoi(args[0])
		if err != nil {
			return errUsage
		}
		if args[0][0] == '+' || args[0][0] == '-' {
			c.Gold += n
		} else {
			c.Gold = n
		}
		if c.Gold < 0 {
			fmt.Fprintln(stdout, "  warning: gold is negative")
		}
	default:
		return errUsage
	}
	fmt.Fprintf(stdout, "  Gold: %d gp\n", c.Gold)
	return nil
}

func cmdAdd(s *Session, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	item := strings.Join(args, " ")
	s.Current.Add(item)
	fmt.Fprintf(stdout, "  added %s\n", item)
	return nil
}

// takeItem removes the item matching query from list.
func takeItem(list *[]string, query string) (string, error) {
	i, err := character.Lookup(*list, func(s string) string { return s }, query)
	if err != nil {
		return "", fmt.Errorf("item %q: %w", query, err)
	}
	item := (*list)[i]
	*list = slices.Delete(*list, i, i+1)
	return item, nil
}

func cmdAttune(equip bool) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		if len(args) == 0 {
			return errUsage
		}
		c := s.Current
		from, to, verb := &c.Attuned, &c.Inventory, "unattuned"
		if equip {
			from, to, verb = to, from, "attuned"
		}
		item, err := takeItem(from, strings.Join(args, " "))
		if err != nil {
			return err
		}
		*to = append(*to, item)
		fmt.Fprintf(stdout, "  %s %s\n", verb, item)
		if _, ok := c.Kit().FindArmor(item); ok {
			fmt.Fprintf(stdout, "  AC %d\n", c.ArmorClass())
		}
		return nil
	}
}

func cmdEquip(equip bool) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		if len(args) == 0 {
			return errUsage
		}
		c := s.Current
		from, to, verb := &c.Equipped, &c.Inventory, "unequipped"
		if equip {
			from, to, verb = to, from, "equipped"
		}
		item, err := takeItem(from, strings.Join(args, " "))
		if err != nil {
			return err
		}
		*to = append(*to, item)
		fmt.Fprintf(stdout, "  %s %s\n", verb, item)
		if _, ok := c.Kit().FindArmor(item); ok {
			fmt.Fprintf(stdout, "  AC %d\n", c.ArmorClass())
		}
		return nil
	}
}

// cmdThrown runs act on "<item> [n|all]"; no count means 1.
func cmdThrown(act func(*character.Character, string, int) (string, error), verb string) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		n := 1
		if len(args) > 1 {
			last := args[len(args)-1]
			if v, err := strconv.Atoi(last); err == nil {
				n, args = v, args[:len(args)-1]
			} else if strings.EqualFold(last, "all") {
				n, args = 0, args[:len(args)-1]
			}
		}
		if len(args) == 0 {
			return errUsage
		}
		item, err := act(s.Current, strings.Join(args, " "), n)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "  %s %s\n", verb, item)
		return nil
	}
}
