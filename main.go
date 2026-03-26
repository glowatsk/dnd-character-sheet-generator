package main

import (
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// ===== TOML data structures =====

type Character struct {
	Name                string `toml:"name"`
	Race                string `toml:"race"`
	Background          string `toml:"background"`
	Alignment           string `toml:"alignment"`
	Archetype           string `toml:"archetype"`
	Class               string `toml:"class"`
	Level               int    `toml:"level"`
	XP                  string `toml:"xp"`
	SpellcastingAbility string `toml:"spellcasting_ability"` // "intelligence" (default), "wisdom", "charisma"

	Stats         Stats         `toml:"stats"`
	HitDice       HitDice       `toml:"hit_dice"`
	Abilities     Abilities     `toml:"abilities"`
	Attacks       []Attack      `toml:"attacks"`
	Spells        []Spell       `toml:"spells"`
	Levels        []Level       `toml:"levels"`
	Proficiencies Proficiencies `toml:"proficiencies"`
	SpellSlots    SpellSlots    `toml:"spell_slots"`

	// Fixed-size lists for template (10 slots each)
	SpellCards [10]Spell
	LevelCards [10]Level

	// Hoisted from proficiencies for template convenience
	Languages    []string `toml:"-"`
	Tools        []string `toml:"-"`
	RacialTraits []string `toml:"-"`

	// Computed for template
	LevelStr      string        `toml:"-"`
	SpellSlotDots SpellSlotDots `toml:"-"`
}

type Stats struct {
	Proficiency       string `toml:"proficiency"`        // optional — calculated from level
	PassivePerception string `toml:"passive_perception"` // optional — calculated from Wisdom/Perception
	Inspiration       string `toml:"inspiration"`
	PassiveInsight    string `toml:"passive_insight"` // optional — calculated from Wisdom/Insight
	AC                string `toml:"ac"`
	Initiative        string `toml:"initiative"` // optional — calculated from DEX mod
	Speed             string `toml:"speed"`
	HPMax             string `toml:"hp_max"`
	HPTemp            string `toml:"hp_temp"`
	SpellAttackBonus  string `toml:"spell_attack_bonus"` // optional — calculated from prof + INT mod
	SpellSaveDC       string `toml:"spell_save_dc"`      // optional — calculated from 8 + prof + INT mod
	SpellPointsUsed   string `toml:"spell_points_used"`
	SpellPointsTotal  string `toml:"spell_points_total"`
}

type HitDice struct {
	Used  string `toml:"used"`
	Total string `toml:"total"`
}

type Abilities struct {
	Strength     Ability `toml:"strength"`
	Dexterity    Ability `toml:"dexterity"`
	Constitution Ability `toml:"constitution"`
	Intelligence Ability `toml:"intelligence"`
	Wisdom       Ability `toml:"wisdom"`
	Charisma     Ability `toml:"charisma"`
}

type Ability struct {
	Score           string        `toml:"score"`
	Modifier        string        `toml:"modifier"`     // optional — calculated from score
	SavingThrow     string        `toml:"saving_throw"` // optional — calculated from mod + prof
	SavingThrowProf bool          `toml:"saving_throw_prof"`
	Skills          SkillsGeneric `toml:"skills"`
}

type SkillsGeneric struct {
	// Strength
	Athletics     string `toml:"athletics"` // optional — all skill values calculated if empty
	AthleticsProf bool   `toml:"athletics_prof"`
	// Dexterity
	Acrobatics        string `toml:"acrobatics"`
	AcrobaticsProf    bool   `toml:"acrobatics_prof"`
	SleightOfHand     string `toml:"sleight_of_hand"`
	SleightOfHandProf bool   `toml:"sleight_of_hand_prof"`
	Stealth           string `toml:"stealth"`
	StealthProf       bool   `toml:"stealth_prof"`
	// Intelligence
	Arcana            string `toml:"arcana"`
	ArcanaProf        bool   `toml:"arcana_prof"`
	History           string `toml:"history"`
	HistoryProf       bool   `toml:"history_prof"`
	Investigation     string `toml:"investigation"`
	InvestigationProf bool   `toml:"investigation_prof"`
	Nature            string `toml:"nature"`
	NatureProf        bool   `toml:"nature_prof"`
	Religion          string `toml:"religion"`
	ReligionProf      bool   `toml:"religion_prof"`
	// Wisdom
	AnimalHandling     string `toml:"animal_handling"`
	AnimalHandlingProf bool   `toml:"animal_handling_prof"`
	Insight            string `toml:"insight"`
	InsightProf        bool   `toml:"insight_prof"`
	Medicine           string `toml:"medicine"`
	MedicineProf       bool   `toml:"medicine_prof"`
	Perception         string `toml:"perception"`
	PerceptionProf     bool   `toml:"perception_prof"`
	Survival           string `toml:"survival"`
	SurvivalProf       bool   `toml:"survival_prof"`
	// Charisma
	Deception        string `toml:"deception"`
	DeceptionProf    bool   `toml:"deception_prof"`
	Intimidation     string `toml:"intimidation"`
	IntimidationProf bool   `toml:"intimidation_prof"`
	Performance      string `toml:"performance"`
	PerformanceProf  bool   `toml:"performance_prof"`
	Persuasion       string `toml:"persuasion"`
	PersuasionProf   bool   `toml:"persuasion_prof"`
}

type Attack struct {
	Name   string `toml:"name"`
	Bonus  string `toml:"bonus"`
	Damage string `toml:"damage"`
}

type Spell struct {
	Name          string `toml:"name"`
	Range         string `toml:"range"`
	CastingTime   string `toml:"casting_time"`
	Save          string `toml:"save"`
	Concentration bool   `toml:"concentration"`
	Notes         string `toml:"notes"`
}

type Feature struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
}

type Level struct {
	Title    string    `toml:"title"`
	Features []Feature `toml:"features"`
}

type Proficiencies struct {
	LightArmour    bool     `toml:"light_armour"`
	MediumArmour   bool     `toml:"medium_armour"`
	HeavyArmour    bool     `toml:"heavy_armour"`
	SimpleWeapons  bool     `toml:"simple_weapons"`
	MartialWeapons bool     `toml:"martial_weapons"`
	Shields        bool     `toml:"shields"`
	Languages      []string `toml:"languages"`
	Tools          []string `toml:"tools"`
	RacialTraits   []string `toml:"racial_traits"`
}

type SpellSlots struct {
	Level1 int `toml:"level1"`
	Level2 int `toml:"level2"`
	Level3 int `toml:"level3"`
	Level4 int `toml:"level4"`
	Level5 int `toml:"level5"`
	Level6 int `toml:"level6"`
	Level7 int `toml:"level7"`
	Level8 int `toml:"level8"`
	Level9 int `toml:"level9"`
}

type SpellSlotDots struct {
	Level1 []bool
	Level2 []bool
	Level3 []bool
	Level4 []bool
	Level5 []bool
	Level6 []bool
	Level7 []bool
	Level8 []bool
	Level9 []bool
}

// ===== D&D Math =====

func floorDiv(a, b int) int {
	q := a / b
	if (a^b) < 0 && q*b != a {
		q--
	}
	return q
}

func calcAbilityMod(score int) int {
	return floorDiv(score-10, 2)
}

// profBonus: levels 1-4: +2, 5-8: +3, 9-12: +4, 13-16: +5, 17-20: +6
func profBonus(level int) int {
	if level < 1 {
		level = 1
	}
	return (level-1)/4 + 2
}

func fmtMod(n int) string {
	if n >= 0 {
		return fmt.Sprintf("+%d", n)
	}
	return fmt.Sprintf("%d", n)
}

func skillBonus(score int, proficient bool, prof int) int {
	mod := calcAbilityMod(score)
	if proficient {
		return mod + prof
	}
	return mod
}

// parseScore extracts the integer ability score from the string.
func parseScore(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		log.Printf("Warning: invalid ability score %q, using 0", s)
		return 0
	}
	return n
}

// or returns the existing value if non-empty, otherwise the computed fallback.
func or(existing, computed string) string {
	if existing != "" {
		return existing
	}
	return computed
}

// ===== Auto-fill logic =====

func calcAbility(a *Ability, prof int) {
	score := parseScore(a.Score)
	mod := calcAbilityMod(score)

	a.Modifier = or(a.Modifier, fmtMod(mod))

	st := mod
	if a.SavingThrowProf {
		st = mod + prof
	}
	a.SavingThrow = or(a.SavingThrow, fmtMod(st))
}

func calcSkill(val *string, score int, proficient bool, prof int) {
	*val = or(*val, fmtMod(skillBonus(score, proficient, prof)))
}

func calcAllSkills(char *Character, prof int) {
	str := parseScore(char.Abilities.Strength.Score)
	dex := parseScore(char.Abilities.Dexterity.Score)
	intel := parseScore(char.Abilities.Intelligence.Score)
	wis := parseScore(char.Abilities.Wisdom.Score)
	cha := parseScore(char.Abilities.Charisma.Score)

	// Strength
	s := &char.Abilities.Strength.Skills
	calcSkill(&s.Athletics, str, s.AthleticsProf, prof)

	// Dexterity
	d := &char.Abilities.Dexterity.Skills
	calcSkill(&d.Acrobatics, dex, d.AcrobaticsProf, prof)
	calcSkill(&d.SleightOfHand, dex, d.SleightOfHandProf, prof)
	calcSkill(&d.Stealth, dex, d.StealthProf, prof)

	// Intelligence
	i := &char.Abilities.Intelligence.Skills
	calcSkill(&i.Arcana, intel, i.ArcanaProf, prof)
	calcSkill(&i.History, intel, i.HistoryProf, prof)
	calcSkill(&i.Investigation, intel, i.InvestigationProf, prof)
	calcSkill(&i.Nature, intel, i.NatureProf, prof)
	calcSkill(&i.Religion, intel, i.ReligionProf, prof)

	// Wisdom
	w := &char.Abilities.Wisdom.Skills
	calcSkill(&w.AnimalHandling, wis, w.AnimalHandlingProf, prof)
	calcSkill(&w.Insight, wis, w.InsightProf, prof)
	calcSkill(&w.Medicine, wis, w.MedicineProf, prof)
	calcSkill(&w.Perception, wis, w.PerceptionProf, prof)
	calcSkill(&w.Survival, wis, w.SurvivalProf, prof)

	// Charisma
	c := &char.Abilities.Charisma.Skills
	calcSkill(&c.Deception, cha, c.DeceptionProf, prof)
	calcSkill(&c.Intimidation, cha, c.IntimidationProf, prof)
	calcSkill(&c.Performance, cha, c.PerformanceProf, prof)
	calcSkill(&c.Persuasion, cha, c.PersuasionProf, prof)
}

// spellcastingMod returns the ability modifier for the character's spellcasting ability.
func spellcastingMod(char *Character) int {
	switch strings.ToLower(char.SpellcastingAbility) {
	case "wisdom", "wis":
		return calcAbilityMod(parseScore(char.Abilities.Wisdom.Score))
	case "charisma", "cha":
		return calcAbilityMod(parseScore(char.Abilities.Charisma.Score))
	default: // "intelligence", "int", or empty
		return calcAbilityMod(parseScore(char.Abilities.Intelligence.Score))
	}
}

func autoFill(char *Character) {
	if char.Level < 1 {
		log.Printf("Warning: level %d is below minimum, clamping to 1", char.Level)
		char.Level = 1
	} else if char.Level > 20 {
		log.Printf("Warning: level %d exceeds D&D maximum of 20", char.Level)
	}

	prof := profBonus(char.Level)

	// Proficiency bonus
	char.Stats.Proficiency = or(char.Stats.Proficiency, fmtMod(prof))

	// Ability modifiers and saving throws
	calcAbility(&char.Abilities.Strength, prof)
	calcAbility(&char.Abilities.Dexterity, prof)
	calcAbility(&char.Abilities.Constitution, prof)
	calcAbility(&char.Abilities.Intelligence, prof)
	calcAbility(&char.Abilities.Wisdom, prof)
	calcAbility(&char.Abilities.Charisma, prof)

	// All skill bonuses
	calcAllSkills(char, prof)

	// Initiative = DEX mod
	dexMod := calcAbilityMod(parseScore(char.Abilities.Dexterity.Score))
	char.Stats.Initiative = or(char.Stats.Initiative, fmtMod(dexMod))

	// Passive perception = 10 + Perception bonus
	wisScore := parseScore(char.Abilities.Wisdom.Score)
	percBonus := skillBonus(wisScore, char.Abilities.Wisdom.Skills.PerceptionProf, prof)
	char.Stats.PassivePerception = or(char.Stats.PassivePerception, fmt.Sprintf("%d", 10+percBonus))

	// Passive insight = 10 + Insight bonus
	insightBonus := skillBonus(wisScore, char.Abilities.Wisdom.Skills.InsightProf, prof)
	char.Stats.PassiveInsight = or(char.Stats.PassiveInsight, fmt.Sprintf("%d", 10+insightBonus))

	// Spell attack bonus = prof + casting ability mod
	castMod := spellcastingMod(char)
	char.Stats.SpellAttackBonus = or(char.Stats.SpellAttackBonus, fmtMod(prof+castMod))

	// Spell save DC = 8 + prof + casting ability mod
	char.Stats.SpellSaveDC = or(char.Stats.SpellSaveDC, fmt.Sprintf("%d", 8+prof+castMod))

	// Level string for template
	char.LevelStr = fmt.Sprintf("%d", char.Level)

	// Copy spells and levels into fixed-size arrays (warn on truncation)
	if len(char.Spells) > len(char.SpellCards) {
		log.Printf("Warning: %d spells provided but only %d slots available; extras will be truncated", len(char.Spells), len(char.SpellCards))
	}
	if len(char.Levels) > len(char.LevelCards) {
		log.Printf("Warning: %d levels provided but only %d slots available; extras will be truncated", len(char.Levels), len(char.LevelCards))
	}
	copy(char.SpellCards[:], char.Spells)
	copy(char.LevelCards[:], char.Levels)

	// Hoist arrays from proficiencies to top level for template access
	char.Languages = char.Proficiencies.Languages
	char.Tools = char.Proficiencies.Tools
	char.RacialTraits = char.Proficiencies.RacialTraits

	// Build spell slot dot arrays
	char.SpellSlotDots = buildSpellSlotDots(char.SpellSlots)
}

// ===== Helpers =====

// makeDots creates a bool slice where dots you DON'T have are filled (true).
// Available slots are empty (false) so you can mark them off when spent.
func makeDots(count, maxDots int) []bool {
	dots := make([]bool, maxDots)
	for i := count; i < maxDots; i++ {
		dots[i] = true
	}
	return dots
}

func buildSpellSlotDots(ss SpellSlots) SpellSlotDots {
	return SpellSlotDots{
		Level1: makeDots(ss.Level1, max(ss.Level1, 3)),
		Level2: makeDots(ss.Level2, max(ss.Level2, 3)),
		Level3: makeDots(ss.Level3, max(ss.Level3, 3)),
		Level4: makeDots(ss.Level4, max(ss.Level4, 2)),
		Level5: makeDots(ss.Level5, max(ss.Level5, 2)),
		Level6: makeDots(ss.Level6, max(ss.Level6, 2)),
		Level7: makeDots(ss.Level7, max(ss.Level7, 1)),
		Level8: makeDots(ss.Level8, max(ss.Level8, 1)),
		Level9: makeDots(ss.Level9, max(ss.Level9, 1)),
	}
}

// safeName converts a character name to a filesystem-safe string.
func safeName(name string) string {
	s := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return -1
	}, s)
	if s == "" {
		s = "character"
	}
	return s
}

// renderHTML renders the character data to an HTML file using the template.
func renderHTML(char Character, tmplPath, outHTML string) error {
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return fmt.Errorf("parsing template %s: %w", tmplPath, err)
	}

	f, err := os.Create(outHTML)
	if err != nil {
		return fmt.Errorf("creating %s: %w", outHTML, err)
	}

	if err := tmpl.Execute(f, char); err != nil {
		f.Close()
		return fmt.Errorf("executing template: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", outHTML, err)
	}
	return nil
}

// generatePDF renders the HTML file to a PDF using headless Chromium via go-rod.
func generatePDF(htmlPath, pdfPath string) error {
	l := launcher.New().Headless(true)
	if p := os.Getenv("CHROME_PATH"); p != "" {
		l = l.Bin(p)
	} else if p, found := launcher.LookPath(); found {
		l = l.Bin(p)
	}

	u, err := l.Launch()
	if err != nil {
		return fmt.Errorf("launching browser: %w", err)
	}

	browser := rod.New().ControlURL(u)
	if err := browser.Connect(); err != nil {
		return fmt.Errorf("connecting to browser: %w", err)
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: "file://" + htmlPath})
	if err != nil {
		return fmt.Errorf("opening page: %w", err)
	}
	if err := page.WaitStable(300 * time.Millisecond); err != nil {
		return fmt.Errorf("waiting for page: %w", err)
	}

	pdfData, err := page.PDF(&proto.PagePrintToPDF{
		PrintBackground:   true,
		PaperWidth:        ptr(8.5),
		PaperHeight:       ptr(11.0),
		MarginTop:         ptr(0.0),
		MarginBottom:      ptr(0.0),
		MarginLeft:        ptr(0.0),
		MarginRight:       ptr(0.0),
		PreferCSSPageSize: true,
	})
	if err != nil {
		return fmt.Errorf("generating PDF: %w", err)
	}

	pdfBytes, err := io.ReadAll(pdfData)
	if err != nil {
		return fmt.Errorf("reading PDF stream: %w", err)
	}

	if err := os.WriteFile(pdfPath, pdfBytes, 0644); err != nil {
		return fmt.Errorf("writing %s: %w", pdfPath, err)
	}
	return nil
}

func ptr(v float64) *float64 { return &v }

func main() {
	pdfFlag := flag.Bool("pdf", false, "Generate PDF via headless Chromium")
	flag.Parse()

	args := flag.Args()
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s [-pdf] <character.toml>\n", os.Args[0])
		os.Exit(1)
	}
	tomlPath := args[0]

	// Parse TOML
	var char Character
	if _, err := toml.DecodeFile(tomlPath, &char); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing %s: %v\n", tomlPath, err)
		os.Exit(1)
	}

	// Auto-fill computed values (only where empty)
	autoFill(&char)

	// Build output paths
	dir := filepath.Dir(tomlPath)
	tmplPath := filepath.Join(dir, "Character_Sheet.tmpl")
	base := safeName(char.Name)
	outHTML := filepath.Join(dir, base+"_sheet.html")

	if err := renderHTML(char, tmplPath, outHTML); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	absHTML, _ := filepath.Abs(outHTML)
	fmt.Printf("Wrote %s\n", absHTML)

	if *pdfFlag {
		outPDF := filepath.Join(dir, base+"_sheet.pdf")
		absPDF, _ := filepath.Abs(outPDF)
		fmt.Printf("Generating PDF: %s\n", absPDF)

		if err := generatePDF(absHTML, absPDF); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Wrote %s\n", absPDF)
	}
}
