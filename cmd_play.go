package main

import (
	"errors"
	"fmt"
	"go/constant"
	"strconv"
	"strings"

	"dnd/internal/character"
	"dnd/internal/dice"
)

func cmdRoll(_ *Session, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	r, err := dice.Eval(strings.Join(args, " "))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "  %v\n", r)
	return nil
}

func cmdCheck(save bool) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		name, mode := splitMode(args)
		a, ok := character.ParseAbility(name)
		if !ok {
			return errUsage
		}
		kind, mod := "check", s.Current.CheckMod(a)
		if save {
			kind, mod = "save", s.Current.SaveMod(a)
		}
		mode, why := s.Current.RollMode(a, false, mode)
		fmt.Fprintf(stdout, "  %s %v %s\n", s.Current.Name, a, kind)
		printWhy(stdout, why)
		fmt.Fprintf(stdout, "  %v\n", dice.D20(mod, mode))
		return nil
	}
}

func cmdSkill(s *Session, args []string) error {
	name, mode := splitMode(args)
	sk, ok := character.ParseSkill(name)
	if !ok {
		return errUsage
	}
	mode, why := s.Current.RollMode(sk.Ability(), sk == character.Stealth, mode)
	fmt.Fprintf(stdout, "  %s %v check\n", s.Current.Name, sk)
	printWhy(stdout, why)
	fmt.Fprintf(stdout, "  %v\n", dice.D20(s.Current.SkillMod(sk), mode))
	return nil
}

func cmdInit(s *Session, args []string) error {
	mode, ok := dice.ParseMode(strings.Join(args, ""))
	if !ok {
		return errUsage
	}
	mode, why := s.Current.RollMode(character.DEX, false, mode)
	fmt.Fprintf(stdout, "  %s initiative\n", s.Current.Name)
	printWhy(stdout, why)
	fmt.Fprintf(stdout, "  %v\n", dice.D20(s.Current.Init(), mode))
	return nil
}

func cmdAttack(s *Session, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	name, mode := splitMode(args)
	c := s.Current
	atk, err := c.FindAttack(name)
	if err != nil {
		return err
	}
	if atk.Uses != "" {
		r, err := c.FindResource(atk.Uses)
		if err != nil {
			return err
		}
		if err := c.Spend(stdout, r, 1); err != nil {
			return err
		}
	}
	count := max(atk.Count, 1)
	for i := range count {
		if count > 1 {
			fmt.Fprintf(stdout, "  -- %d of %d --\n", i+1, count)
		}
		rollAttack(c, atk, mode)
	}
	return nil
}

func rollAttack(c *character.Character, atk character.Attack, mode dice.Mode) {
	crit := false
	switch {
	case atk.AutoHit:
		fmt.Fprintf(stdout, "  %s hits with %s\n", c.Name, atk.Name)
	case atk.Save != nil:
		fmt.Fprintf(stdout, "  %s uses %s: DC %d %v save\n", c.Name, atk.Name, c.SpellDC(atk.Ability), *atk.Save)
	default:
		mode, why := c.RollMode(atk.Ability, false, mode)
		check := dice.D20(c.ToHit(atk), mode)
		fmt.Fprintf(stdout, "  %s attacks with %s\n", c.Name, atk.Name)
		printWhy(stdout, why)
		fmt.Fprintf(stdout, "  %v\n", check)
		if check.Natural == 1 {
			fmt.Fprintln(stdout, "  miss")
			return
		}
		crit = check.Natural == 20
	}

	dmg, extra := atk.Damage.Plus(c.DamageBonus(atk)), atk.Extra
	if crit {
		dmg, extra = dmg.Crit(), extra.Crit()
	}
	fmt.Fprintf(stdout, "  damage: %v\n", dmg.Roll())
	if extra != (dice.Dice{}) {
		fmt.Fprintf(stdout, "  extra: %v\n", extra.Roll())
	}
}

func cmdHP(apply func(*character.Character, int)) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		if len(args) == 0 {
			return errUsage
		}
		r, err := dice.Eval(strings.Join(args, " "))
		if err != nil {
			return err
		}
		if r.Value.Kind() == constant.Bool {
			return errUsage
		}
		n := r.Int()
		if n < 0 {
			return fmt.Errorf("negative amount %d", n)
		}
		if len(r.Terms) > 0 {
			fmt.Fprintf(stdout, "  %v\n", r)
		} else if r.Expr != strconv.Itoa(n) {
			fmt.Fprintf(stdout, "  %s = %v\n", r.Expr, r.Value)
		}
		c := s.Current
		apply(c, n)
		fmt.Fprintf(stdout, "  %s HP: %d/%d\n", c.Name, c.HP, c.MaxHP)
		if c.HP == 0 {
			fmt.Fprintln(stdout, "  down! roll death saves with 'roll d20'")
		}
		return nil
	}
}

func cmdSpend(spend bool) func(*Session, []string) error {
	return func(s *Session, args []string) error {
		if len(args) == 0 {
			return errUsage
		}
		name, n := splitCount(args)
		if n < 1 {
			return errors.New("count must be at least 1")
		}
		r, err := s.Current.FindResource(name)
		if err != nil {
			return err
		}
		if spend {
			return s.Current.Spend(stdout, r, n)
		}
		r.Regain(n)
		fmt.Fprintf(stdout, "  %v\n", r)
		return nil
	}
}

func cmdRest(s *Session, args []string) error {
	var kind string
	switch strings.ToLower(strings.Join(args, "")) {
	case "short", "s":
		kind = "short"
	case "long", "l":
		kind = "long"
	default:
		return errUsage
	}
	s.Current.Rest(kind == "long")
	fmt.Fprintf(stdout, "  %s finishes a %s rest\n", s.Current.Name, kind)
	printResources(stdout, s.Current)
	return nil
}
