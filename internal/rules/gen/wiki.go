package main

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"dnd/internal/rules"
)

// block is one heading, paragraph, list item, or table of a wiki page.
type block struct {
	heading int // 1-6 for headings
	bold    string
	text    string // full text, bold lead included
	rows    [][]string
}

type page struct {
	slug, title, source string
	edition             rules.Edition
	blocks              []block
}

var (
	titleRE   = regexp.MustCompile(`(?s)<div class="page-title[^"]*">\s*<span>(.*?)</span>`)
	bodyRE    = regexp.MustCompile(`(?s)<div id="page-content">(.*?)(?:<div class="page-tags"|<div id="page-info"|$)`)
	blockRE   = regexp.MustCompile(`(?s)<(h[1-6]|p|li|table)\b[^>]*>(.*?)</(?:h[1-6]|p|li|table)>`)
	rowRE     = regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	cellRE    = regexp.MustCompile(`(?s)<t[hd][^>]*>(.*?)</t[hd]>`)
	leadRE    = regexp.MustCompile(`(?s)^\s*<(?:strong|b)>(.*?)</(?:strong|b)>`)
	labelRE   = regexp.MustCompile(`(?s)<strong>([^<]*?):?\s*</strong>:?`)
	tagRE     = regexp.MustCompile(`(?s)<[^>]+>`)
	spaceRE   = regexp.MustCompile(`\s+`)
	scriptRE  = regexp.MustCompile(`(?s)<(script|style)\b.*?</(?:script|style)>`)
	sourceRE  = regexp.MustCompile(`^Source:\s*(.+)`)
	ordinalRE = regexp.MustCompile(`(?i)\b(\d+)(?:st|nd|rd|th)[- ]level\b|\blevel (\d+)\b`)
	headLvlRE = regexp.MustCompile(`(?i)^level (\d+):\s*(.+)`)
)

var quoteFix = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`)

func clean(s string) string {
	s = tagRE.ReplaceAllString(strings.ReplaceAll(s, "<br", " <br"), "")
	s = quoteFix.Replace(html.UnescapeString(s))
	return strings.TrimSpace(spaceRE.ReplaceAllString(s, " "))
}

func readPage(path string, ed rules.Edition) (*page, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := string(raw)
	p := &page{slug: strings.TrimSuffix(filepath.Base(path), ".html"), edition: ed}
	if m := titleRE.FindStringSubmatch(s); m != nil {
		p.title = clean(m[1])
	}
	m := bodyRE.FindStringSubmatch(s)
	if m == nil {
		return p, nil
	}
	body := scriptRE.ReplaceAllString(m[1], "")
	for _, b := range blockRE.FindAllStringSubmatch(body, -1) {
		var bl block
		switch tag := b[1]; {
		case tag == "table":
			for _, r := range rowRE.FindAllStringSubmatch(b[2], -1) {
				var cells []string
				for _, c := range cellRE.FindAllStringSubmatch(r[1], -1) {
					cells = append(cells, clean(c[1]))
				}
				bl.rows = append(bl.rows, cells)
			}
		case tag[0] == 'h':
			bl.heading = int(tag[1] - '0')
			bl.text = clean(b[2])
		default:
			bl.text = clean(b[2])
			if l := leadRE.FindStringSubmatch(b[2]); l != nil {
				bl.bold = strings.TrimRight(clean(l[1]), ".: ")
			}
			if p.source == "" {
				if sm := sourceRE.FindStringSubmatch(bl.text); sm != nil {
					p.source = sm[1]
					continue
				}
			}
			for _, part := range splitLabels(b[2]) {
				p.blocks = append(p.blocks, part)
			}
			continue
		}
		p.blocks = append(p.blocks, bl)
	}
	return p, nil
}

// splitLabels breaks "**Armor:** x **Weapons:** y" paragraphs into one block per label.
func splitLabels(raw string) []block {
	locs := labelRE.FindAllStringSubmatchIndex(raw, -1)
	if len(locs) < 2 || !strings.Contains(raw[locs[0][0]:locs[0][1]], ":") {
		b := block{text: clean(raw)}
		if l := leadRE.FindStringSubmatch(raw); l != nil {
			b.bold = strings.TrimRight(clean(l[1]), ".: ")
		}
		return []block{b}
	}
	var out []block
	for i, l := range locs {
		end := len(raw)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		out = append(out, block{bold: strings.TrimRight(clean(raw[l[2]:l[3]]), ".: "), text: clean(raw[l[0]:end])})
	}
	return out
}

// field finds a "Label: value" line or two-cell table row.
func (p *page) field(labels ...string) string {
	for _, b := range p.blocks {
		for _, l := range labels {
			if b.bold != "" && strings.EqualFold(b.bold, l) {
				v := strings.TrimSpace(strings.TrimPrefix(b.text, b.bold))
				return strings.TrimSpace(strings.TrimLeft(v, ".:"))
			}
			for _, r := range b.rows {
				if len(r) == 2 && strings.EqualFold(strings.TrimRight(r[0], ":"), l) {
					return r[1]
				}
			}
		}
	}
	return ""
}

// section is the content under one heading.
type section struct {
	name   string
	level  int
	blocks []block
}

func (p *page) sections(minHeading int) []section {
	var out []section
	cur := section{}
	for _, b := range p.blocks {
		if b.heading > 0 && b.heading >= minHeading {
			out = append(out, cur)
			cur = section{name: b.text}
			if m := headLvlRE.FindStringSubmatch(b.text); m != nil {
				cur.level, _ = strconv.Atoi(m[1])
				cur.name = m[2]
			}
			continue
		}
		cur.blocks = append(cur.blocks, b)
	}
	return append(out, cur)
}

// prose joins non-bold paragraphs of a section.
func (s section) prose() string {
	var parts []string
	for _, b := range s.blocks {
		if b.bold == "" && b.text != "" {
			parts = append(parts, b.text)
		}
	}
	return strings.Join(parts, " ")
}

func (s section) all() string {
	var parts []string
	for _, b := range s.blocks {
		parts = append(parts, b.text)
	}
	return strings.Join(parts, " ")
}

func firstLevel(txt string) int {
	if m := ordinalRE.FindStringSubmatch(txt); m != nil {
		n, _ := strconv.Atoi(m[1] + m[2])
		return n
	}
	return 0
}

var (
	dieRE     = regexp.MustCompile(`(?i)^d(\d+)$|^1?d(\d+)$`)
	levelCol  = regexp.MustCompile(`(?i)^(?:[\w ]+ )?level$`)
	listSplit = regexp.MustCompile(`\s*(?:,|\band\b|\bor\b)\s*`)
)

// levelTable reads a table whose first column is a class level into per-level rows.
func levelTable(rows [][]string) (header []string, byLvl map[int][]string) {
	byLvl = map[int][]string{}
	for _, r := range rows {
		if len(r) == 0 {
			continue
		}
		if levelCol.MatchString(r[0]) {
			header = r
			continue
		}
		if header == nil {
			continue
		}
		if n, ok := num(r[0]); ok && n >= 1 && n <= 20 {
			byLvl[n] = r
		}
	}
	return header, byLvl
}

func expand(byLvl map[int][]string, col int, conv func(string) (int, bool)) []int {
	out := make([]int, 20)
	cur := 0
	for l := 1; l <= 20; l++ {
		if r, ok := byLvl[l]; ok && col < len(r) {
			if n, ok := conv(r[col]); ok {
				cur = n
			} else {
				cur = 0
			}
		}
		out[l-1] = cur
	}
	return out
}

func plainNum(s string) (int, bool) { return num(strings.TrimPrefix(strings.TrimSpace(s), "+")) }

// sectionGrants applies a subclass, class, or feat section to g.
func (w *wikiCtx) sectionGrants(g *rules.Grants, s section, lvl int) {
	g.Features = append(g.Features, rules.Feature{Name: s.name, Level: lvl})
	caption := ""
	tableRes := false
	for _, b := range s.blocks {
		if b.rows == nil {
			if b.bold != "" && b.bold == b.text {
				caption = b.bold
			}
			continue
		}
		header, byLvl := levelTable(b.rows)
		if header == nil {
			continue
		}
		dieCol, numCol, spellCol := -1, -1, -1
		for i, h := range header {
			switch hl := strings.ToLower(h); {
			case strings.Contains(hl, "spell"):
				spellCol = i
			case strings.Contains(hl, "die") || strings.Contains(hl, "dice"):
				dieCol = i
			case i > 0 && (strings.Contains(hl, "number") || strings.Contains(hl, "uses")):
				numCol = i
			}
		}
		switch {
		case spellCol > 0:
			for l, r := range byLvl {
				for _, n := range listSplit.Split(r[spellCol], -1) {
					if n = strings.Trim(n, "* "); n != "" {
						g.Spells = append(g.Spells, rules.Spell{Name: titleCase(n), SpellLevel: w.t.spellLevel[strings.ToLower(n)], Level: l})
					}
				}
			}
			slices.SortFunc(g.Spells, func(a, b rules.Spell) int { return a.Level - b.Level })
		case numCol > 0:
			name := strings.TrimSuffix(strings.TrimSuffix(caption, " Dice"), " Die")
			if name == "" {
				name = s.name
			}
			r := rules.Resource{Name: name, Level: lvl, Max: expand(byLvl, numCol, plainNum)}
			if dieCol > 0 {
				sizes := expand(byLvl, dieCol, func(c string) (int, bool) {
					m := dieRE.FindStringSubmatch(strings.TrimSpace(c))
					if m == nil {
						return 0, false
					}
					return num(m[1] + m[2])
				})
				for _, n := range sizes {
					d := ""
					if n > 0 {
						d = "1d" + itoa(n)
					}
					r.Dice = append(r.Dice, d)
				}
			}
			txt := s.prose()
			switch {
			case resetShortRE.MatchString(txt):
				r.Reset = "short"
			case resetLongRE.MatchString(txt):
				r.Reset = "long"
			}
			g.Resources = append(g.Resources, r)
			tableRes = true
		}
	}
	if !tableRes {
		heuristic(g, s.name, lvl, s.prose(), len(g.Spells) > 0)
	}
	for _, b := range s.blocks {
		if b.bold != "" && b.rows == nil && b.bold != b.text {
			heuristic(g, b.bold, max(lvl, firstLevel(b.text)), b.text, false)
		}
	}
}

type wikiCtx struct {
	t       *tools
	classes map[string]bool   // keys of class names, both editions
	slugCls map[string]string // wiki slug prefix to class name
	have    map[string]bool   // kind|edition|key of existing entries
	d       *rules.Data
}

func (w *wikiCtx) exists(kind string, ed rules.Edition, names ...string) bool {
	for _, n := range names {
		if w.have[kind+"|"+ed+"|"+rules.Key(n)] {
			return true
		}
	}
	return false
}

func (w *wikiCtx) mark(kind string, c rules.Common) {
	for _, n := range append([]string{c.Name}, c.Aliases...) {
		w.have[kind+"|"+c.Edition+"|"+rules.Key(n)] = true
		// 5etools "Gnome (Rock)" is the wiki's "Rock Gnome".
		if m := subRE.FindStringSubmatch(n); m != nil {
			w.have[kind+"|"+c.Edition+"|"+rules.Key(m[2]+" "+m[1])] = true
		}
	}
}

var subRE = regexp.MustCompile(`^(.+?) \(([^)]+)\)$`)

// skipWiki marks pages outside D&D or not rules options.
// notSubclass matches class option lists that share the subclass slug shape.
var notSubclass = regexp.MustCompile(`(?i)infusions?$|invocations?$|mutagens?$|blood curses?$|forms$|maneuvers$|metamagic|fighting styles?$|spell ?lists?$|disciplines$|^optional|variant features|pact boons?$`)

var indexTitle = regexp.MustCompile(`(?i)^(backgrounds|feats|species|lineages|races|spells|magic items|classes)$`)

var skipWiki = regexp.MustCompile(`(?i)warcraft|^all$|^main$`)

func addWiki(d *rules.Data, t *tools, dir string) error {
	w := &wikiCtx{t: t, d: d, classes: map[string]bool{}, slugCls: map[string]string{}, have: map[string]bool{}}
	for _, c := range d.Classes {
		w.classes[rules.Key(c.Name)] = true
		w.mark("class", c.Common)
	}
	for _, x := range d.Subclasses {
		w.mark("sub|"+rules.Key(x.Class), x.Common)
	}
	for _, x := range d.Species {
		w.mark("species", x.Common)
	}
	for _, x := range d.Backgrounds {
		w.mark("bg", x.Common)
	}
	for _, x := range d.Feats {
		w.mark("feat", x.Common)
	}
	var pages []*page
	for ed, host := range wikiSites {
		files, _ := filepath.Glob(filepath.Join(dir, host, "*.html"))
		slices.Sort(files)
		for _, f := range files {
			p, err := readPage(f, ed)
			if err != nil {
				return err
			}
			_, rest, _ := strings.Cut(p.slug, ":")
			if p.title == "" || p.title == p.slug || rest == "all" || skipWiki.MatchString(p.source) || skipWiki.MatchString(p.title) || indexTitle.MatchString(p.title) {
				continue
			}
			pages = append(pages, p)
		}
	}
	// Classes first so wiki-only subclasses can find their class.
	for _, p := range pages {
		if kind, _ := w.kind(p); kind == "class" {
			w.addClass(p)
		}
	}
	for _, p := range pages {
		switch kind, class := w.kind(p); kind {
		case "subclass":
			w.addSubclass(p, class)
		case "species":
			w.addSpecies(p)
		case "background":
			w.addBackground(p)
		case "feat":
			w.addFeat(p)
		}
	}
	return nil
}

var uaRE = regexp.MustCompile(`^ua:(subclass|feat|species|class|background)-(.+)$`)

// kind classifies a page by slug; class is the owning class key for subclasses.
func (w *wikiCtx) kind(p *page) (string, string) {
	slug := p.slug
	if m := uaRE.FindStringSubmatch(slug); m != nil {
		if m[1] != "subclass" {
			return m[1], ""
		}
		best := ""
		for c := range w.classes {
			if strings.HasPrefix(m[2], strings.ReplaceAll(c, " ", "-")+"-") && len(c) > len(best) {
				best = c
			}
		}
		if best == "" {
			return "", ""
		}
		return "subclass", titleCase(best)
	}
	prefix, rest, sub := strings.Cut(slug, ":")
	switch prefix {
	case "lineage", "species":
		return "species", ""
	case "background":
		return "background", ""
	case "feat":
		return "feat", ""
	}
	key := strings.ReplaceAll(prefix, "-", " ")
	if !sub || rest == "main" {
		if w.classes[key] || w.wikiClassPage(p) {
			return "class", ""
		}
		return "", ""
	}
	if strings.Contains(rest, ":") {
		return "", ""
	}
	if c, ok := w.slugCls[prefix]; ok {
		return "subclass", c
	}
	if w.classes[key] {
		return "subclass", titleCase(key)
	}
	return "", ""
}

// wikiClassPage detects class pages for classes absent from 5etools.
func (w *wikiCtx) wikiClassPage(p *page) bool {
	return p.field("Hit Dice", "Hit Point Die") != "" && p.field("Saving Throws", "Saving Throw Proficiencies") != ""
}

var (
	uaSuffix = regexp.MustCompile(`\s*\((?:UA|Unearthed Arcana)[^)]*\)\s*$`)
	nameTail = regexp.MustCompile(`(?:\s*\([^)]*\))+\s*$`)
	kindHead = regexp.MustCompile(`^(?:Background|Feat|Species|Lineage|Race):\s*`)
)

func (p *page) common(name string) rules.Common {
	name = kindHead.ReplaceAllString(name, "")
	c := rules.Common{Name: name, Edition: p.edition, Source: p.source}
	if c.Source == "" {
		c.Source = "wiki"
	}
	ua := strings.HasPrefix(p.slug, "ua:") || strings.Contains(p.slug, "-ua") ||
		strings.HasPrefix(p.source, "Unearthed Arcana") || uaSuffix.MatchString(name)
	if ua {
		// Playtest versions stay distinct from the printed option of the same name.
		c.Source = "UA " + strings.TrimSpace(strings.TrimPrefix(p.source, "Unearthed Arcana"))
		if !strings.Contains(name, "UA") {
			c.Name = name + " (UA)"
		}
		return c
	}
	if base := nameTail.ReplaceAllString(c.Name, ""); base != c.Name {
		c.Aliases = append(c.Aliases, base)
	}
	// Slug words catch titles with extra words, e.g. "Gloom Stalker Conclave" for ranger:gloom-stalker.
	if _, rest, ok := strings.Cut(p.slug, ":"); ok {
		if r := strings.ReplaceAll(rest, "-", " "); rules.Key(r) != rules.Key(c.Name) {
			c.Aliases = append(c.Aliases, r)
		}
	}
	return c
}

func (w *wikiCtx) addSubclass(p *page, class string) {
	name := p.title
	if _, after, ok := strings.Cut(name, ":"); ok {
		name = strings.TrimSpace(after)
	}
	name = strings.TrimPrefix(name, "Subclass - ")
	if notSubclass.MatchString(name) {
		return
	}
	if !strings.Contains(name, " ") && strings.Contains(name, "-") {
		name = titleCase(strings.ReplaceAll(name, "-", " "))
	}
	sc := &rules.Subclass{Common: p.common(name)}
	sc.Class = class
	class = rules.Key(class)
	if w.exists("sub|"+class, p.edition, append(sc.Aliases, sc.Name)...) {
		return
	}
	minH := 6
	for _, b := range p.blocks {
		if b.heading > 1 && b.heading < minH && b.text != "" {
			minH = b.heading
		}
	}
	for _, s := range p.sections(minH) {
		if s.name == "" || skipFeature.MatchString(s.name) {
			continue
		}
		lvl := s.level
		if lvl == 0 && p.edition == rules.E2014 {
			lvl = firstLevel(s.all())
		}
		if lvl == 0 {
			continue
		}
		w.sectionGrants(&sc.Grants, s, lvl)
	}
	if len(sc.Features) == 0 {
		return
	}
	sc.Features = dedupeFeatures(sc.Features)
	sc.Resources = mergeResources(sc.Resources)
	w.d.Subclasses = append(w.d.Subclasses, sc)
	w.mark("sub|"+class, sc.Common)
}

var (
	walkRE  = regexp.MustCompile(`(?i)(?:walking )?speed (?:is|of|:)?\s*(\d+) f(?:ee)?t`)
	flyRE   = regexp.MustCompile(`(?i)(fly(?:ing)?|swim(?:ming)?|climb(?:ing)?|burrow(?:ing)?) speed (?:of|equal to) (\d+|your walking speed)`)
	dimRE   = regexp.MustCompile(`(?i)(?:dim light within|darkvision (?:with a range of|out to)|range of) (\d+) feet`)
	knowRE  = regexp.MustCompile(`(?i)you know the ([A-Z][\w' ]+?) cantrip`)
	castOne = regexp.MustCompile(`(?i)cast (?:the )?([A-Z][\w' ]+?) spell`)
)

var moveWord = map[string]string{"fly": "flying", "swim": "swimming", "climb": "climbing", "burrow": "burrowing"}

func (w *wikiCtx) addSpecies(p *page) {
	sp := &rules.Species{Common: p.common(p.title)}
	if w.exists("species", p.edition, sp.Name) || w.exists("species", p.edition, sp.Aliases...) {
		return
	}
	walk := 30
	if m := walkRE.FindStringSubmatch(p.field("Speed")); m != nil {
		walk, _ = strconv.Atoi(m[1])
	}
	parts := []string{fmtFeet(walk)}
	for _, b := range p.blocks {
		if b.bold == "" || b.rows != nil {
			continue
		}
		name := b.bold
		switch {
		case strings.EqualFold(name, "Size"):
			sp.Size = sizeOf(b.text)
			continue
		case strings.EqualFold(name, "Darkvision"):
			if m := dimRE.FindStringSubmatch(b.text); m != nil {
				sp.Darkvision, _ = strconv.Atoi(m[1])
			}
			continue
		case skipTrait.MatchString(name):
			continue
		}
		for _, m := range flyRE.FindAllStringSubmatch(b.text, -1) {
			n := walk
			if v, err := strconv.Atoi(m[2]); err == nil {
				n = v
			}
			kind := moveWord[strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(m[1]), "ing"), "m")]
			if kind == "" {
				kind = strings.ToLower(m[1])
			}
			if s := fmtFeet(n) + " " + kind; !slices.Contains(parts, s) && !strings.Contains(strings.ToLower(b.text), "temporar") {
				parts = append(parts, s)
			}
		}
		lvl := 0
		if m := reachRE.FindStringSubmatch(b.text); m != nil {
			lvl, _ = num(m[1] + m[2] + m[3])
		}
		sp.Features = append(sp.Features, rules.Feature{Name: name, Level: lvl})
		for _, m := range knowRE.FindAllStringSubmatch(b.text, -1) {
			sp.Cantrips = append(sp.Cantrips, rules.Gained{Name: titleCase(m[1]), Level: 1})
		}
		spells := false
		for _, m := range castOne.FindAllStringSubmatch(b.text, -1) {
			if l, ok := w.t.spellLevel[strings.ToLower(m[1])]; ok && l > 0 {
				sp.Spells = append(sp.Spells, rules.Spell{Name: titleCase(m[1]), SpellLevel: l, Level: max(lvl, firstLevel(b.text)), Daily: true})
				spells = true
			}
		}
		heuristic(&sp.Grants, name, lvl, b.text, spells)
	}
	if len(sp.Features) == 0 {
		return
	}
	sp.Speed = strings.Join(parts, ", ")
	if sp.Size == "" {
		sp.Size = sizeOf(p.field("Size"))
	}
	sp.Features = dedupeFeatures(sp.Features)
	sp.Resources = mergeResources(sp.Resources)
	w.d.Species = append(w.d.Species, sp)
	w.mark("species", sp.Common)
}

func sizeOf(s string) string {
	var out []string
	for _, z := range []string{"Tiny", "Small", "Medium", "Large"} {
		if strings.Contains(s, z) {
			out = append(out, z[:1])
		}
	}
	slices.Sort(out)
	slices.Reverse(out) // S before M, matching 5etools order
	return strings.Join(out, "/")
}

var choiceRE = regexp.MustCompile(`(?i)choose|choice|of your|one type|any |none|\bor\b`)

func fixedList(s string) []string {
	if s == "" || choiceRE.MatchString(s) {
		return nil
	}
	var out []string
	for _, x := range listSplit.Split(s, -1) {
		if x = strings.TrimSpace(strings.TrimSuffix(x, ".")); x != "" {
			out = append(out, capFirst(x))
		}
	}
	return out
}

var featRefRE = regexp.MustCompile(`\s*\(see .*?\)|\s*\*`)

func (w *wikiCtx) addBackground(p *page) {
	bg := &rules.Background{Common: p.common(p.title)}
	if w.exists("bg", p.edition, bg.Name) || w.exists("bg", p.edition, bg.Aliases...) {
		return
	}
	bg.Skills = fixedList(p.field("Skill Proficiencies"))
	bg.Tools = fixedList(p.field("Tool Proficiencies", "Tool Proficiency"))
	bg.Languages = fixedList(p.field("Languages"))
	if f := featRefRE.ReplaceAllString(p.field("Feat"), ""); f != "" && !choiceRE.MatchString(f) {
		bg.Feats = []string{f}
	}
	if bg.Skills == nil && bg.Feats == nil {
		return
	}
	w.d.Backgrounds = append(w.d.Backgrounds, bg)
	w.mark("bg", bg.Common)
}

func (w *wikiCtx) addFeat(p *page) {
	ft := &rules.Feat{Common: p.common(p.title)}
	if w.exists("feat", p.edition, ft.Name) || w.exists("feat", p.edition, ft.Aliases...) {
		return
	}
	var txt []string
	for _, b := range p.blocks {
		if b.rows == nil && b.heading == 0 {
			txt = append(txt, b.text)
		}
	}
	heuristic(&ft.Grants, ft.Name, 0, strings.Join(txt, " "), false)
	w.d.Feats = append(w.d.Feats, ft)
	w.mark("feat", ft.Common)
}

var (
	hdRE      = regexp.MustCompile(`(?i)d(\d+)`)
	abilityRE = regexp.MustCompile(`(?i)(strength|dexterity|constitution|intelligence|wisdom|charisma) is your spellcasting ability`)
	ordCol    = regexp.MustCompile(`^(\d)(?:st|nd|rd|th)$`)
)

func (w *wikiCtx) addClass(p *page) {
	name, _, _ := strings.Cut(p.title, ":")
	cl := &rules.Class{Common: p.common(strings.TrimSpace(name))}
	if w.exists("class", p.edition, cl.Name) || w.exists("class", p.edition, cl.Aliases...) {
		return
	}
	if m := hdRE.FindStringSubmatch(p.field("Hit Dice", "Hit Point Die")); m != nil {
		cl.HitDie, _ = strconv.Atoi(m[1])
	}
	if cl.HitDie == 0 {
		return
	}
	for _, a := range listSplit.Split(p.field("Saving Throws", "Saving Throw Proficiencies"), -1) {
		if s := abilityShort[strings.ToLower(strings.TrimSpace(a))]; s != "" {
			cl.Saves = append(cl.Saves, s)
		}
	}
	cl.Armor = fixedList(p.field("Armor", "Armor Training"))
	cl.Weapons = fixedList(p.field("Weapons", "Weapon Proficiencies"))
	var all []string
	for _, b := range p.blocks {
		all = append(all, b.text)
	}
	if m := abilityRE.FindStringSubmatch(strings.Join(all, " ")); m != nil {
		cl.Ability = abilityShort[strings.ToLower(m[1])]
	}
	var features [][2]string // level, name
	for _, b := range p.blocks {
		header, byLvl := levelTable(b.rows)
		if header == nil || len(byLvl) < 3 || cl.Slots != nil || features != nil {
			continue
		}
		var slotCols []int
		for i, h := range header {
			hl := strings.ToLower(h)
			switch {
			case hl == "features":
				for l := 1; l <= 20; l++ {
					if i >= len(byLvl[l]) {
						continue
					}
					for _, f := range strings.Split(byLvl[l][i], ",") {
						features = append(features, [2]string{itoa(l), strings.TrimSpace(f)})
					}
				}
			case ordCol.MatchString(h):
				slotCols = append(slotCols, i)
			case strings.Contains(hl, "cantrips"):
				cl.Cantrips = expand(byLvl, i, plainNum)
			case strings.Contains(hl, "spells known") || strings.Contains(hl, "prepared spells"):
				cl.Prepared = expand(byLvl, i, plainNum)
			default:
				if col, ok := columns[h]; ok {
					r := rules.Resource{Name: col[0], Reset: col[1], Max: expand(byLvl, i, plainNum)}
					r.Level = slices.IndexFunc(r.Max, func(n int) bool { return n > 0 }) + 1
					cl.Resources = append(cl.Resources, r)
				}
			}
		}
		for l := 1; l <= 20 && slotCols != nil; l++ {
			var row []int
			for _, c := range slotCols {
				if c >= len(byLvl[l]) {
					row = append(row, 0)
					continue
				}
				n, _ := plainNum(strings.Trim(byLvl[l][c], "-—–"))
				row = append(row, n)
			}
			cl.Slots = append(cl.Slots, row)
		}
	}
	switch len(cl.Slots) {
	case 0:
	default:
		switch n := len(cl.Slots[0]); {
		case n >= 9:
			cl.Caster = "full"
		case n == 5:
			cl.Caster = "half"
		case n == 4:
			cl.Caster = "third"
		}
	}
	secs := p.sections(3)
	for _, f := range features {
		lvl, _ := strconv.Atoi(f[0])
		if f[1] == "" || f[1] == "-" || skipFeature.MatchString(f[1]) || strings.Contains(strings.ToLower(f[1]), "feature") {
			continue
		}
		base := upgradeRE.ReplaceAllString(f[1], "")
		i := slices.IndexFunc(secs, func(s section) bool { return rules.Key(s.name) == rules.Key(base) })
		if i < 0 {
			cl.Features = append(cl.Features, rules.Feature{Name: f[1], Level: lvl})
			continue
		}
		w.sectionGrants(&cl.Grants, secs[i], lvl)
		secs[i].name = "" // grant once
	}
	if len(cl.Features) == 0 {
		return
	}
	cl.Features = dedupeFeatures(cl.Features)
	cl.Resources = mergeResources(cl.Resources)
	for _, s := range secs {
		if s.name != "" && strings.Contains(strings.ToLower(s.name), "archetype") || strings.Contains(strings.ToLower(s.name), "subclass") {
			cl.SubclassLevel = firstLevel(s.all())
		}
	}
	w.d.Classes = append(w.d.Classes, cl)
	w.mark("class", cl.Common)
	w.classes[rules.Key(cl.Name)] = true
	w.slugCls[strings.TrimSuffix(strings.Split(p.slug, ":")[0], ".html")] = cl.Name
}
