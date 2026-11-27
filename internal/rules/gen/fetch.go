package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// wikiSites maps an edition to its wikidot host.
var wikiSites = map[string]string{"5e": "dnd5e.wikidot.com", "5.5e": "dnd2024.wikidot.com"}

var (
	locRE     = regexp.MustCompile(`<loc>https://[^/]+/([^<]*)</loc>`)
	contentRE = regexp.MustCompile(`(?s)<div id="page-title">.*?<div class="page-tags">`)
	skipRE    = regexp.MustCompile(`^(forum|system|css|nav|help|legal|template|search|redirect-hub|admin|home|main|technical)(:|$)`)
)

// fetchWiki downloads page content for every sitemap page not already cached.
func fetchWiki(ctx context.Context, cacheDir string, delay time.Duration) error {
	client := &http.Client{Timeout: 30 * time.Second}
	errs := make(chan error, len(wikiSites))
	var wg sync.WaitGroup
	for _, host := range wikiSites {
		wg.Go(func() { errs <- fetchHost(ctx, client, filepath.Join(cacheDir, host), host, delay) })
	}
	wg.Wait()
	close(errs)
	var all []error
	for err := range errs {
		all = append(all, err)
	}
	return errors.Join(all...)
}

// rulesRE matches pages the generator parses; they download first.
var rulesRE = regexp.MustCompile(`^(lineage|species|background|feat|origin-feat|general-feat|fighting-style-feat|epic-boon-feat|artificer|barbarian|bard|cleric|druid|fighter|monk|paladin|ranger|rogue|sorcerer|warlock|wizard|blood-hunter)(:|$)`)

func fetchHost(ctx context.Context, client *http.Client, dir, host string, delay time.Duration) error {
	{
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		pages, err := sitemapPages(ctx, client, host)
		if err != nil {
			return err
		}
		slices.SortStableFunc(pages, func(a, b string) int {
			return cmpBool(!rulesRE.MatchString(a), !rulesRE.MatchString(b))
		})
		var got, failed int
		for _, slug := range pages {
			path := filepath.Join(dir, strings.ReplaceAll(slug, "/", "_")+".html")
			if _, err := os.Stat(path); err == nil {
				continue
			}
			body, err := get(ctx, client, "https://"+host+"/"+slug)
			time.Sleep(delay)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s/%s: %v\n", host, slug, err)
				failed++
				continue
			}
			if m := contentRE.Find(body); m != nil {
				body = m
			}
			if err := os.WriteFile(path, body, 0o644); err != nil {
				return err
			}
			got++
		}
		fmt.Printf("%s: %d pages, %d fetched, %d failed\n", host, len(pages), got, failed)
	}
	return nil
}

func sitemapPages(ctx context.Context, client *http.Client, host string) ([]string, error) {
	index, err := get(ctx, client, "https://"+host+"/sitemap.xml")
	if err != nil {
		return nil, err
	}
	var pages []string
	add := func(body []byte) {
		for _, m := range locRE.FindAllSubmatch(body, -1) {
			slug := string(m[1])
			if slug != "" && !strings.HasSuffix(slug, ".xml") && !skipRE.MatchString(slug) {
				pages = append(pages, slug)
			}
		}
	}
	for _, m := range locRE.FindAllSubmatch(index, -1) {
		if sub := string(m[1]); strings.HasPrefix(sub, "sitemap_page_") {
			body, err := get(ctx, client, "https://"+host+"/"+sub)
			if err != nil {
				return nil, err
			}
			add(body)
		}
	}
	add(index)
	return pages, nil
}

func get(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "dnd-cli rules generator")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}
