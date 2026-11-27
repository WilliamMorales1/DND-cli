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

### Notes

The schema and the `*.example.json` sheets (a martial and a caster) are the
only tracked files in `characters/`. The app skips them when loading, so copy
one to a name without `.example` to play it. Notes:

- `class` is the class name only, e.g. `"Paladin"`. It ranks that class's
  features first in `search` results; `search` also prefers the sheet's
  edition.
- Dice are strings: `"2d6+3"`. Abilities are `"STR"` ... `"CHA"`.
- `reset` is `none`, `short`, `long`, or `daily`. Absent: the rules value, or
  `none` for your own resources.
- `max_mod: "WIS"` sets a resource's max to that ability's modifier (min 1).
- `init_prof: true` adds proficiency to initiative (Alert; derived when the
  feat is known).
- Name spell slot resources `1st Slot`, `2nd Slot`, ... to group them.
- An attack's `uses` spends one use of the named resource. `auto_hit: true`
  skips the attack roll (Magic Missile).
- `notes` maps any name (item, spell, attack, resource, feature) to your
  notes on it. Shown only by `note [name]`, never on the sheet.
- Items and gold: use `add`, `gold`, `equip`, or edit `inventory`,
  `equipped`, `attuned`, and `gold` directly.
- AC comes from `equipped` armor (2024 PHB table): `"Chain Mail"`,
  `"Studded Leather Armor +2"`, `"Shield +1"`. Armor also applies Stealth
  disadvantage, the STR speed penalty, and, without matching `profs.armor`,
  disadvantage on STR/DEX rolls (untrained shield: no AC). Mithral drops the
  STR and Stealth penalties. Without body armor, Unarmored Defense, Draconic
  Resilience, and Natural Armor (Lizardfolk, Tortle, Loxodon) apply. Defense,
  Integrated Protection, and attuned Ring/Cloak of Protection, Ioun Stone of
  Protection, and Bracers of Defense add to it. `ac_bonus` replaces those
  bonuses; `ac` replaces the whole result. Other armor goes in
  `custom_armor`: `{"name": "Bark Hide", "type": "medium", "ac": 16}`, with
  optional `str` and `stealth_dis`; `ac` there includes any magic bonus.
- Saves add Aura of Protection (Paladin 6+, CHA mod, min +1) and attuned
  Ring/Cloak of Protection and Stone of Good Luck (Luckstone); the stone also
  adds to checks and initiative. `save_bonus` replaces those bonuses.
- Attacks are derived from weapons in `equipped`, plus trained ones in
  `inventory` (`"8 Javelins"`, `"Longsword +1"`): finesse takes the higher of
  STR/DEX, ranged uses DEX, untrained drops proficiency, versatile weapons add
  a `(two-handed)` attack when no shield is equipped. Features `Archery`
  (+2 ranged to-hit), `Dueling` (+2 one-handed melee damage with one weapon
  equipped), and `Great Weapon Fighting` (2014 reroll 1-2, 2024 count as 3)
  apply; weapons in `masteries` show their 2024 property. Known damaging
  cantrips become attacks scaled by level; Potent Spellcasting and Agonizing
  Blast add the casting modifier. An `attacks` entry with a derived attack's
  name replaces it. Not derived: Thrown Weapon and Two-Weapon Fighting,
  Elemental Affinity, Blessed Strikes.

## 5etools data

`search` and `prepare` download 5etools data on first use into your user cache
directory (`~/.cache/dnd/5etools` on Linux).

## Commands

Type `help` in the app for the full list. Common ones:

```
roll 2d6+3          sheet               chars / use <name>
check dex adv       skill stealth       attack longsword
init                dmg 7 / heal 5      res / spend <resource> [n]
rest short|long     inv / gold +50      add <item> / equip <item>
spells              prepare <spell>     search spell fireball
note [name]         clear
```
