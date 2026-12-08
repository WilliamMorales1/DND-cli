# DND-go

Terminal D&D 5e character tracker: dice, checks, saves, attacks, limited-use
resources, rests, spells, inventory, and 5etools lookups. State is saved after
every change.

## Setup

Requires Go 1.27+. Only dependency: `golang.org/x/term` (raw terminal input),
fetched by `go build`.

```sh
git clone https://github.com/WilliamMorales1/DND-go.git
cd DND-go
cp characters/orrin-vale.example.json characters/orrin-vale.json   # then edit
go build -o dnd .
./dnd
```

Your files in `characters/` are gitignored, so your characters never end up
in the repo.

## Characters

Each character is one file in `characters/` next to the binary
(`DND_CHARACTERS` overrides the directory). Every `*.json` there is loaded, in
filename order. A file holds the sheet (ability scores, proficiencies, armor, max
HP, attacks, resources, spellcasting, features) and play state (`hp`, `gold`,
resource `left`, `prepared`, `attuned`, `equipped`, `inventory`). Absent `hp`
or `left` means full. Unknown keys are an error at startup.
Optional `archetype` is one sentence or phrase on personality, for roleplay.

The app rewrites a character's file after every change to it. Files edited
while the app runs are reloaded before the next command. If an edited file
fails to load, the app keeps the old copy and will not save over the file.
The selected character is stored in `characters/.current`.

`characters/character.schema.json` describes the file. Editors with JSON Schema
support (VS Code, Neovim with jsonls) pick it up from the `$schema` key for
completion and unknown-key warnings. Class, subclass, species, background,
proficiencies, features, spells, and items also complete from official names
(`characters/known.schema.json`); custom values stay valid. Regenerate it with
`go run ./internal/schemagen`.

### Embedded rules

`version` is `"5e"` (2014) or `"5.5e"` (2024, the default when absent). The
binary embeds class, subclass, species, background, and feat mechanics for both
editions, from 5etools plus dnd5e.wikidot.com and dnd2024.wikidot.com
(Unearthed Arcana, D&D Beyond drops, homebrew-listed content; UA names end in
`(UA)`). On load, the named options fill in:

- saving throws, skills, armor/weapon/tool/language proficiencies
- speed, darkvision (bonuses stack: Aasimar 60 + Sorrow Knight 60 = 120)
- max HP (average per level) when `max_hp` is absent, hit dice
- features, limited-use resources, and spell slots up to `level`
- spellcasting class, ability, max spell level, prep limit, cantrips, and
  always-prepared lists (domain, oath, species, feat spells)

So a sheet needs only name, class, level, abilities, chosen skills, extra
languages, and items. Anything you do write wins over derived values:

- A field you set (`max_hp`, `speed`, `prep_limit`) replaces the derived one.
- A resource with a derived resource's name patches it: only its given keys
  change, e.g. `{"name": "Second Wind", "reset": "long"}`.
- A feature with the same base name replaces the derived one:
  `"Darkvision 120 ft."`. Other features are added.
- Listing any `... Slot` resource replaces the derived slots.

Names fold case and punctuation. `"Fire Genasi"` and `"Genasi (Fire)"` both
work; `"Draconic Bloodline (Brass)"` falls back to `Draconic Bloodline`. Unknown
names print a warning and use only the sheet. Derived values are never written
back: the app saves your file as written plus play state, and a spent derived
resource as `{"name", "left"}`.

`go generate ./internal/rules` rebuilds `internal/rules/data.json` from the
5etools and wikidot caches; `go run ./internal/rules/gen -fetch -o internal/rules/data.json`
first downloads missing wiki pages (~4500, about an hour at the default delay).

## 5etools data

`search` and `prepare` download 5etools data on first use into your user cache
directory (`~/.cache/dnd/5etools` on Linux).

## Commands

Type `help` in the app for the full list. Common ones:

```
roll 2d6+3          sheet               chars / use <name>
check dex adv       skill stealth       attack longsword
init                dmg 2d6+3 / heal 5  res / spend <resource> [n]
rest short|long     inv / gold +50      add <item> / equip <item>
spells              prepare <spell>     search spell fireball
note [name]         clear               throw / pickup / lose <item> [n]
```
