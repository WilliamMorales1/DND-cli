package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"dnd/internal/character"
	"dnd/internal/fivetools"
)

type Session struct {
	Chars   []*character.Character
	Current *character.Character
	Dir     string
	Library func() (*fivetools.Library, error) // nil disables search
}

var (
	errUsage = errors.New("usage")
	errQuit  = errors.New("quit")
)

type command struct {
	names    []string // canonical name first
	args     string
	help     string // empty: listed with the previous command, same args
	mutates  bool   // save after running
	mode     bool   // takes a trailing adv|dis
	complete func(s *Session) []string
	run      func(s *Session, args []string) error
}

func lookupCommand(name string) *command {
	name = strings.ToLower(name)
	for _, c := range commands {
		if slices.Contains(c.names, name) {
			return c
		}
	}
	return nil
}

func (c *command) usage() string { return strings.TrimSpace(c.names[0] + " " + c.args) }

// Exec runs one input line, returning errQuit to stop.
func (s *Session) Exec(line string) error {
	args := strings.Fields(line)
	if len(args) == 0 {
		return nil
	}
	if err := s.reloadChanged(); err != nil {
		fmt.Fprintf(stdout, "  reload failed, keeping old copy: %v\n", err)
	}
	cmd := lookupCommand(args[0])
	if cmd == nil {
		fmt.Fprintln(stdout, "  unknown command, type 'help'")
		return nil
	}
	switch err := cmd.run(s, args[1:]); {
	case errors.Is(err, errQuit):
		return err
	case errors.Is(err, errUsage):
		fmt.Fprintf(stdout, "  usage: %s\n", cmd.usage())
	case err != nil:
		fmt.Fprintf(stdout, "  %v\n", err)
	}
	if cmd.mutates {
		if err := character.Save(s.Dir, s.Chars, s.Current); err != nil {
			fmt.Fprintf(stdout, "  save failed: %v\n", err)
		}
	}
	return nil
}

// reloadChanged re-reads character files edited outside the app since load or last save.
func (s *Session) reloadChanged() error {
	var errs []error
	for i, c := range s.Chars {
		if !c.Changed() {
			continue
		}
		nc, err := character.Load(c.Path())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fmt.Fprintf(stdout, "  reloaded %s\n", filepath.Base(c.Path()))
		s.Chars[i] = nc
		if s.Current == c {
			s.Current = nc
		}
	}
	return errors.Join(errs...)
}

// Complete suggests command names, then the command's arguments, then a
// trailing adv|dis for commands that take one.
func (s *Session) Complete(line string) []string {
	lower := strings.ToLower(line)
	name, arg, hasArg := strings.Cut(lower, " ")
	var out []string
	if !hasArg {
		for _, c := range commands {
			if n := c.names[0]; strings.HasPrefix(n, name) {
				if c.args != "" {
					n += " "
				}
				out = append(out, n)
			}
		}
		return out
	}

	cmd := lookupCommand(name)
	if cmd == nil || cmd.complete == nil {
		return nil
	}
	head := lower[:len(name)+1]
	for _, opt := range cmd.complete(s) {
		opt = strings.ToLower(opt)
		if strings.HasPrefix(opt, arg) {
			out = append(out, head+opt)
		} else if rest, ok := strings.CutPrefix(arg, opt+" "); ok && cmd.mode {
			for _, m := range []string{"adv", "dis"} {
				if strings.HasPrefix(m, rest) {
					out = append(out, head+opt+" "+m)
				}
			}
		}
	}
	return out
}
