// Command dnd is a terminal D&D character tracker: dice, checks, attacks,
// resources, and inventory, with state saved after every change.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"dnd/internal/character"
	"dnd/internal/lineedit"
)

var stdout io.Writer = os.Stdout

func main() {
	dir := charsDir()
	chars, current, err := character.LoadRoster(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n(copy characters/<name>.example.json to characters/<name>.json, or set DND_CHARACTERS)\n", err)
		os.Exit(1)
	}
	s := &Session{Chars: chars, Current: current, Dir: dir, Library: openLibrary()}

	ed := lineedit.New()
	ed.Complete = s.Complete

	fmt.Println("D&D CLI — type 'help' for commands.")
	for {
		prompt := fmt.Sprintf("[%s %d/%d] > ", s.Current.Name, s.Current.HP, s.Current.MaxHP)
		line, err := ed.ReadLine(prompt)
		if err != nil {
			if !ed.IsTTY() {
				fmt.Println()
			}
			if !errors.Is(err, io.EOF) {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		if errors.Is(s.Exec(line), errQuit) {
			return
		}
	}
}

// charsDir sits next to the executable so it doesn't depend on the working
// directory. DND_CHARACTERS overrides it (useful with `go run`).
const charsDirName = "characters"

func charsDir() string {
	if p := os.Getenv("DND_CHARACTERS"); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return charsDirName
	}
	return filepath.Join(filepath.Dir(exe), charsDirName)
}
