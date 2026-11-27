// Command gen builds internal/rules/data.json from cached 5etools and wikidot data.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	home, _ := os.UserCacheDir()
	cache := flag.String("cache", filepath.Join(home, "dnd"), "cache directory")
	fetch := flag.Bool("fetch", false, "download missing wikidot pages first")
	delay := flag.Duration("delay", 500*time.Millisecond, "pause between wikidot requests")
	out := flag.String("o", "data.json", "output file")
	flag.Parse()
	ctx := context.Background()
	if *fetch {
		if err := fetchWiki(ctx, filepath.Join(*cache, "wikidot"), *delay); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := generate(*cache, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
