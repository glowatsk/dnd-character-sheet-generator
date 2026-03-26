# D&D Character Sheet Generator

A Go program that reads character data from a TOML file and renders a filled-in HTML character sheet. Optionally generates a PDF via headless Chromium.

## Usage

```
go run main.go character.toml
go run main.go -pdf character.toml
```

This produces `<name>_sheet.html` (and optionally `<name>_sheet.pdf`) in the same directory as the TOML file.

## How It Works

1. Parses the TOML character file
2. Auto-calculates derived stats (see below)
3. Pads fixed-size layout arrays (e.g. 10 spell card slots) — TOML data fills in what exists, the rest render as empty boxes
4. Renders the `Character_Sheet.tmpl` Go template with the data
5. Writes the filled HTML (single US Letter page, fits exactly 8.5" x 11")
6. With `-pdf`, uses headless Chromium (via [go-rod](https://github.com/go-rod/rod)) to generate a PDF

## Auto-Calculated Fields

The following fields are computed from `level`, ability `score` values, and `_prof` booleans. If a value is present in the TOML, it is used as-is (override). If empty or missing, it is calculated.

| Field | Formula |
|---|---|
| Proficiency bonus | `(level - 1) / 4 + 2` |
| Ability modifier | `floor((score - 10) / 2)` |
| Saving throw | modifier + proficiency (if proficient) |
| Skill bonus | ability modifier + proficiency (if proficient) |
| Passive Perception | `10 + Perception bonus` |
| Passive Insight | `10 + Insight bonus` |
| Initiative | DEX modifier |
| Spell Attack Bonus | proficiency + spellcasting ability modifier |
| Spell Save DC | `8 + proficiency + spellcasting ability modifier` |

## TOML Structure

```toml
name = "Gandalf the Grey"
race = "Human"
background = "Sage"
alignment = "Neutral Good"
archetype = "Wizard"
class = "Wizard"
level = 10
xp = "50000"
spellcasting_ability = "intelligence" # or "wisdom", "charisma"

[stats]
# Auto-calculated fields can be omitted or left empty.
# Set them explicitly to override.
ac = "12"
speed = "30"
hp_max = "80"

[abilities.intelligence]
score = "20"
saving_throw_prof = true
[abilities.intelligence.skills]
arcana_prof = true
history_prof = true

[[attacks]]
name = "Quarterstaff"
bonus = "+4"
damage = "1d6+1 Bludgeoning"

[[spells]]
name = "Fireball"
range = "150ft"
casting_time = "1 action"
save = "DEX"
concentration = false
notes = "8d6 fire damage, 20ft radius"

[[levels]]
title = "Wizard 1"
features = "Arcane Recovery, Spellcasting"

[proficiencies]
simple_weapons = true
languages = ["Common", "Elvish"]
tools = ["Herbalism Kit"]
racial_traits = ["Versatile"]

[spell_slots]
level1 = 4
level2 = 3
```

See `character.toml` for a complete example.

## Layout

The HTML output is designed to fit exactly on a single US Letter page (8.5" x 11"). The layout uses CSS flexbox and grid:

- **Column 1**: Ability scores, skills, saving throws, proficiencies
- **Column 2**: Combat stats, attacks, spellcasting (spell attack/save DC), 10 favourite spell slots, spell slot tracker
- **Column 3**: Level progression boxes

Spell slot dots use inverted fill: empty dots = available slots you can mark off when spent.

## Files

| File | Purpose |
|---|---|
| `main.go` | CLI program — TOML parsing, auto-calculation, template rendering, PDF generation |
| `main_test.go` | Unit and integration tests |
| `Character_Sheet.tmpl` | Go HTML template with `{{ .Field }}` placeholders |
| `Character_Sheet.html` | Original blank interactive character sheet |
| `character.toml` | Example character (Gandalf the Grey, Wizard 10) |

## Testing

```
go test -v
```

## Dependencies

- [github.com/BurntSushi/toml](https://github.com/BurntSushi/toml) — TOML parsing
- [github.com/go-rod/rod](https://github.com/go-rod/rod) — headless Chromium for PDF generation
- Go stdlib: `html/template`, `os`, `flag`, `io`

### PDF generation

The `-pdf` flag uses go-rod to drive headless Chromium. It will look for a browser in this order:

1. `CHROME_PATH` environment variable
2. System Chromium/Chrome (via `launcher.LookPath`)
3. Auto-download a Chromium binary to `~/.cache/rod/`

On NixOS, use `nix-shell -p chromium --run "./charsheet -pdf character.toml"` or set `CHROME_PATH`.

## AI Transparency

This project was built with [Claude Code](https://claude.com/claude-code) (Anthropic's Claude, model claude-opus-4-6).
