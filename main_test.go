package main

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// ===== D&D Math Tests =====

func TestFloorDiv(t *testing.T) {
	tests := []struct {
		a, b, want int
	}{
		{10, 2, 5},
		{-1, 2, -1}, // key case: Go int div gives 0, we need -1
		{-2, 2, -1},
		{0, 2, 0},
		{1, 2, 0},
		{7, 2, 3},
		{-3, 2, -2},
		{-10, 2, -5},
	}
	for _, tt := range tests {
		got := floorDiv(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("floorDiv(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCalcAbilityMod(t *testing.T) {
	// Standard D&D ability modifier table
	tests := []struct {
		score, want int
	}{
		{1, -5},
		{3, -4},
		{6, -2},
		{7, -2},
		{8, -1},
		{9, -1},
		{10, 0},
		{11, 0},
		{12, 1},
		{13, 1},
		{14, 2},
		{15, 2},
		{16, 3},
		{18, 4},
		{20, 5},
		{22, 6},
		{30, 10},
	}
	for _, tt := range tests {
		got := calcAbilityMod(tt.score)
		if got != tt.want {
			t.Errorf("calcAbilityMod(%d) = %d, want %d", tt.score, got, tt.want)
		}
	}
}

func TestProfBonus(t *testing.T) {
	tests := []struct {
		level, want int
	}{
		{0, 2}, // clamped to 1
		{1, 2},
		{4, 2},
		{5, 3},
		{8, 3},
		{9, 4},
		{12, 4},
		{13, 5},
		{16, 5},
		{17, 6},
		{20, 6},
	}
	for _, tt := range tests {
		got := profBonus(tt.level)
		if got != tt.want {
			t.Errorf("profBonus(%d) = %d, want %d", tt.level, got, tt.want)
		}
	}
}

func TestFmtMod(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "+0"},
		{1, "+1"},
		{5, "+5"},
		{-1, "-1"},
		{-3, "-3"},
	}
	for _, tt := range tests {
		got := fmtMod(tt.n)
		if got != tt.want {
			t.Errorf("fmtMod(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestSkillBonus(t *testing.T) {
	tests := []struct {
		score      int
		proficient bool
		prof       int
		want       int
	}{
		{10, false, 2, 0}, // mod 0, not proficient
		{10, true, 2, 2},  // mod 0 + prof 2
		{20, true, 4, 9},  // mod 5 + prof 4
		{8, false, 3, -1}, // mod -1, not proficient
		{8, true, 3, 2},   // mod -1 + prof 3
		{14, true, 2, 4},  // mod 2 + prof 2
	}
	for _, tt := range tests {
		got := skillBonus(tt.score, tt.proficient, tt.prof)
		if got != tt.want {
			t.Errorf("skillBonus(%d, %v, %d) = %d, want %d",
				tt.score, tt.proficient, tt.prof, got, tt.want)
		}
	}
}

func TestParseScore(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"10", 10},
		{"20", 20},
		{" 8 ", 8},
		{"", 0},
		{"abc", 0},
	}
	for _, tt := range tests {
		got := parseScore(tt.input)
		if got != tt.want {
			t.Errorf("parseScore(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestOr(t *testing.T) {
	if got := or("override", "computed"); got != "override" {
		t.Errorf("or with existing: got %q, want %q", got, "override")
	}
	if got := or("", "computed"); got != "computed" {
		t.Errorf("or with empty: got %q, want %q", got, "computed")
	}
}

// ===== Auto-fill Tests =====

func TestCalcAbility(t *testing.T) {
	// INT 20, proficient in save, prof bonus +4
	a := Ability{Score: "20", SavingThrowProf: true}
	calcAbility(&a, 4)

	if a.Modifier != "+5" {
		t.Errorf("Modifier = %q, want %q", a.Modifier, "+5")
	}
	if a.SavingThrow != "+9" {
		t.Errorf("SavingThrow = %q, want %q", a.SavingThrow, "+9")
	}

	// STR 8, not proficient, prof bonus +2
	a2 := Ability{Score: "8", SavingThrowProf: false}
	calcAbility(&a2, 2)

	if a2.Modifier != "-1" {
		t.Errorf("Modifier = %q, want %q", a2.Modifier, "-1")
	}
	if a2.SavingThrow != "-1" {
		t.Errorf("SavingThrow = %q, want %q", a2.SavingThrow, "-1")
	}
}

func TestCalcAbilityOverride(t *testing.T) {
	// If modifier is already set, don't overwrite
	a := Ability{Score: "10", Modifier: "+99", SavingThrow: "+42"}
	calcAbility(&a, 2)

	if a.Modifier != "+99" {
		t.Errorf("Modifier override not preserved: got %q", a.Modifier)
	}
	if a.SavingThrow != "+42" {
		t.Errorf("SavingThrow override not preserved: got %q", a.SavingThrow)
	}
}

func TestAutoFill_Gandalf(t *testing.T) {
	// Level 10 Wizard, INT 20, WIS 16, DEX 12
	char := Character{
		Level: 10,
		Abilities: Abilities{
			Strength:     Ability{Score: "10"},
			Dexterity:    Ability{Score: "12"},
			Constitution: Ability{Score: "14"},
			Intelligence: Ability{Score: "20", SavingThrowProf: true},
			Wisdom: Ability{
				Score: "16", SavingThrowProf: true,
				Skills: SkillsGeneric{
					PerceptionProf: true,
					InsightProf:    true,
				},
			},
			Charisma: Ability{
				Score: "14",
				Skills: SkillsGeneric{
					PersuasionProf: true,
				},
			},
		},
	}

	autoFill(&char)

	// Proficiency bonus at level 10 = +4
	if char.Stats.Proficiency != "+4" {
		t.Errorf("Proficiency = %q, want %q", char.Stats.Proficiency, "+4")
	}

	// Initiative = DEX mod = +1
	if char.Stats.Initiative != "+1" {
		t.Errorf("Initiative = %q, want %q", char.Stats.Initiative, "+1")
	}

	// Passive Perception = 10 + WIS mod(3) + prof(4) = 17
	if char.Stats.PassivePerception != "17" {
		t.Errorf("PassivePerception = %q, want %q", char.Stats.PassivePerception, "17")
	}

	// Passive Insight = 10 + WIS mod(3) + prof(4) = 17
	if char.Stats.PassiveInsight != "17" {
		t.Errorf("PassiveInsight = %q, want %q", char.Stats.PassiveInsight, "17")
	}

	// Spell Attack = prof(4) + INT mod(5) = +9
	if char.Stats.SpellAttackBonus != "+9" {
		t.Errorf("SpellAttackBonus = %q, want %q", char.Stats.SpellAttackBonus, "+9")
	}

	// Spell Save DC = 8 + 4 + 5 = 17
	if char.Stats.SpellSaveDC != "17" {
		t.Errorf("SpellSaveDC = %q, want %q", char.Stats.SpellSaveDC, "17")
	}

	// INT saving throw (proficient) = +5 + 4 = +9
	if char.Abilities.Intelligence.SavingThrow != "+9" {
		t.Errorf("INT SavingThrow = %q, want %q", char.Abilities.Intelligence.SavingThrow, "+9")
	}

	// STR saving throw (not proficient) = +0
	if char.Abilities.Strength.SavingThrow != "+0" {
		t.Errorf("STR SavingThrow = %q, want %q", char.Abilities.Strength.SavingThrow, "+0")
	}

	// Perception skill (proficient) = +3 + 4 = +7
	if char.Abilities.Wisdom.Skills.Perception != "+7" {
		t.Errorf("Perception = %q, want %q", char.Abilities.Wisdom.Skills.Perception, "+7")
	}

	// Persuasion (proficient) = +2 + 4 = +6
	if char.Abilities.Charisma.Skills.Persuasion != "+6" {
		t.Errorf("Persuasion = %q, want %q", char.Abilities.Charisma.Skills.Persuasion, "+6")
	}

	// Athletics (not proficient, STR 10) = +0
	if char.Abilities.Strength.Skills.Athletics != "+0" {
		t.Errorf("Athletics = %q, want %q", char.Abilities.Strength.Skills.Athletics, "+0")
	}

	// LevelStr
	if char.LevelStr != "10" {
		t.Errorf("LevelStr = %q, want %q", char.LevelStr, "10")
	}
}

func TestAutoFill_Overrides(t *testing.T) {
	char := Character{
		Level: 5,
		Stats: Stats{
			Proficiency:       "+99",
			Initiative:        "+42",
			PassivePerception: "99",
			PassiveInsight:    "88",
			SpellAttackBonus:  "+77",
			SpellSaveDC:       "66",
		},
		Abilities: Abilities{
			Strength:     Ability{Score: "10"},
			Dexterity:    Ability{Score: "10"},
			Constitution: Ability{Score: "10"},
			Intelligence: Ability{Score: "10"},
			Wisdom:       Ability{Score: "10"},
			Charisma:     Ability{Score: "10"},
		},
	}

	autoFill(&char)

	checks := map[string]string{
		"Proficiency":       char.Stats.Proficiency,
		"Initiative":        char.Stats.Initiative,
		"PassivePerception": char.Stats.PassivePerception,
		"PassiveInsight":    char.Stats.PassiveInsight,
		"SpellAttackBonus":  char.Stats.SpellAttackBonus,
		"SpellSaveDC":       char.Stats.SpellSaveDC,
	}
	expected := map[string]string{
		"Proficiency":       "+99",
		"Initiative":        "+42",
		"PassivePerception": "99",
		"PassiveInsight":    "88",
		"SpellAttackBonus":  "+77",
		"SpellSaveDC":       "66",
	}
	for field, want := range expected {
		if checks[field] != want {
			t.Errorf("%s override not preserved: got %q, want %q", field, checks[field], want)
		}
	}
}

func TestAutoFill_LowScores(t *testing.T) {
	// Level 1, all 8s — verify negative modifiers work
	char := Character{
		Level: 1,
		Abilities: Abilities{
			Strength:     Ability{Score: "8"},
			Dexterity:    Ability{Score: "8"},
			Constitution: Ability{Score: "8"},
			Intelligence: Ability{Score: "8"},
			Wisdom:       Ability{Score: "8"},
			Charisma:     Ability{Score: "8"},
		},
	}

	autoFill(&char)

	// Prof at level 1 = +2
	if char.Stats.Proficiency != "+2" {
		t.Errorf("Proficiency = %q, want %q", char.Stats.Proficiency, "+2")
	}

	// All modifiers should be -1
	for _, ab := range []struct {
		name string
		a    Ability
	}{
		{"STR", char.Abilities.Strength},
		{"DEX", char.Abilities.Dexterity},
		{"CON", char.Abilities.Constitution},
		{"INT", char.Abilities.Intelligence},
		{"WIS", char.Abilities.Wisdom},
		{"CHA", char.Abilities.Charisma},
	} {
		if ab.a.Modifier != "-1" {
			t.Errorf("%s Modifier = %q, want %q", ab.name, ab.a.Modifier, "-1")
		}
	}

	// Initiative = DEX mod = -1
	if char.Stats.Initiative != "-1" {
		t.Errorf("Initiative = %q, want %q", char.Stats.Initiative, "-1")
	}

	// Passive Perception = 10 + (-1) = 9
	if char.Stats.PassivePerception != "9" {
		t.Errorf("PassivePerception = %q, want %q", char.Stats.PassivePerception, "9")
	}

	// Spell Attack = prof(2) + INT mod(-1) = +1
	if char.Stats.SpellAttackBonus != "+1" {
		t.Errorf("SpellAttackBonus = %q, want %q", char.Stats.SpellAttackBonus, "+1")
	}

	// Spell Save DC = 8 + 2 + (-1) = 9
	if char.Stats.SpellSaveDC != "9" {
		t.Errorf("SpellSaveDC = %q, want %q", char.Stats.SpellSaveDC, "9")
	}
}

// ===== Spell Slot Dots =====

func TestMakeDots(t *testing.T) {
	// 3 slots out of 5 max: first 3 empty (available), last 2 filled (no slot)
	dots := makeDots(3, 5)
	if len(dots) != 5 {
		t.Fatalf("len = %d, want 5", len(dots))
	}
	expected := []bool{false, false, false, true, true}
	for i, v := range expected {
		if dots[i] != v {
			t.Errorf("dots[%d] = %v, want %v", i, dots[i], v)
		}
	}
}

func TestMakeDotsZero(t *testing.T) {
	// 0 slots out of 3: all filled (no slots available)
	dots := makeDots(0, 3)
	for i, v := range dots {
		if !v {
			t.Errorf("dots[%d] should be true (no slot)", i)
		}
	}
}

func TestMakeDotsFull(t *testing.T) {
	// 4 slots out of 4: all empty (all available)
	dots := makeDots(4, 4)
	for i, v := range dots {
		if v {
			t.Errorf("dots[%d] should be false (available)", i)
		}
	}
}

func TestBuildSpellSlotDots(t *testing.T) {
	ss := SpellSlots{Level1: 4, Level2: 3, Level9: 0}
	dots := buildSpellSlotDots(ss)

	// Level 1: 4 slots, max(4,3) = 4 dots, all empty (available)
	if len(dots.Level1) != 4 {
		t.Errorf("Level1 dots len = %d, want 4", len(dots.Level1))
	}
	for i, v := range dots.Level1 {
		if v {
			t.Errorf("Level1 dot %d should be empty (available)", i)
		}
	}

	// Level 9: 0 slots, max(0,1) = 1 dot, filled (no slot)
	if len(dots.Level9) != 1 {
		t.Errorf("Level9 dots len = %d, want 1", len(dots.Level9))
	}
	if !dots.Level9[0] {
		t.Error("Level9 dot should be filled (no slot available)")
	}
}

// ===== Integration: TOML parse + autoFill + template =====

func TestFullPipeline(t *testing.T) {
	tomlPath := filepath.Join(".", "character.toml")
	if _, err := os.Stat(tomlPath); os.IsNotExist(err) {
		t.Skip("character.toml not found, skipping integration test")
	}

	var char Character
	if _, err := toml.DecodeFile(tomlPath, &char); err != nil {
		t.Fatalf("TOML parse error: %v", err)
	}

	autoFill(&char)

	// Verify Gandalf's known values
	if char.Stats.Proficiency != "+4" {
		t.Errorf("Proficiency = %q, want +4", char.Stats.Proficiency)
	}
	if char.Stats.SpellSaveDC != "17" {
		t.Errorf("SpellSaveDC = %q, want 17", char.Stats.SpellSaveDC)
	}

	// Parse and execute template (hoisting now done by autoFill)
	tmplPath := filepath.Join(".", "Character_Sheet.tmpl")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		t.Fatalf("Template parse error: %v", err)
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, char); err != nil {
		t.Fatalf("Template execute error: %v", err)
	}

	html := buf.String()

	// Spot-check output contains expected values
	checks := []string{
		"Gandalf the Grey",
		"Wizard",
		`value="10"`,      // Level
		`value="50000"`,   // XP
		"Arcane Recovery", // Level feature name
	}
	for _, check := range checks {
		if !strings.Contains(html, check) {
			t.Errorf("HTML output missing %q", check)
		}
	}

	// Verify it's valid-ish HTML
	if !strings.Contains(html, "<!DOCTYPE html>") {
		t.Error("Missing DOCTYPE")
	}
	if !strings.Contains(html, "</html>") {
		t.Error("Missing closing </html>")
	}

	// Check proficiency dots rendered
	filledCount := strings.Count(html, `class="dot filled"`)
	if filledCount < 1 {
		t.Error("Expected at least one filled proficiency dot")
	}

	// Check spell concentration dots
	if !strings.Contains(html, `spell-conc filled`) {
		t.Error("Expected at least one filled concentration dot")
	}

	t.Logf("Integration test: rendered %d bytes of HTML", len(html))
}

// ===== safeName Tests =====

func TestSafeName(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"Gandalf the Grey", "gandalf_the_grey"},
		{"Drizzt Do'Urden", "drizzt_dourden"},
		{"", "character"},
		{"!!!???", "character"},
		{"Bob 123", "bob_123"},
	}
	for _, tt := range tests {
		got := safeName(tt.input)
		if got != tt.want {
			t.Errorf("safeName(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ===== Spellcasting Ability Tests =====

func TestSpellcastingMod_Intelligence(t *testing.T) {
	char := &Character{
		Abilities: Abilities{Intelligence: Ability{Score: "20"}},
	}
	if got := spellcastingMod(char); got != 5 {
		t.Errorf("spellcastingMod (INT 20) = %d, want 5", got)
	}
}

func TestSpellcastingMod_Wisdom(t *testing.T) {
	char := &Character{
		SpellcastingAbility: "wisdom",
		Abilities:           Abilities{Wisdom: Ability{Score: "18"}},
	}
	if got := spellcastingMod(char); got != 4 {
		t.Errorf("spellcastingMod (WIS 18) = %d, want 4", got)
	}
}

func TestSpellcastingMod_Charisma(t *testing.T) {
	char := &Character{
		SpellcastingAbility: "cha",
		Abilities:           Abilities{Charisma: Ability{Score: "16"}},
	}
	if got := spellcastingMod(char); got != 3 {
		t.Errorf("spellcastingMod (CHA 16) = %d, want 3", got)
	}
}

func TestAutoFill_WisdomCaster(t *testing.T) {
	char := Character{
		Level:               5,
		SpellcastingAbility: "wisdom",
		Abilities: Abilities{
			Strength:     Ability{Score: "10"},
			Dexterity:    Ability{Score: "10"},
			Constitution: Ability{Score: "10"},
			Intelligence: Ability{Score: "10"},
			Wisdom:       Ability{Score: "18"},
			Charisma:     Ability{Score: "10"},
		},
	}
	autoFill(&char)

	// Spell Attack = prof(3) + WIS mod(4) = +7
	if char.Stats.SpellAttackBonus != "+7" {
		t.Errorf("SpellAttackBonus = %q, want %q", char.Stats.SpellAttackBonus, "+7")
	}
	// Spell Save DC = 8 + 3 + 4 = 15
	if char.Stats.SpellSaveDC != "15" {
		t.Errorf("SpellSaveDC = %q, want %q", char.Stats.SpellSaveDC, "15")
	}
}

// ===== Level Validation =====

func TestAutoFill_ZeroLevel(t *testing.T) {
	char := Character{
		Level: 0,
		Abilities: Abilities{
			Strength: Ability{Score: "10"}, Dexterity: Ability{Score: "10"},
			Constitution: Ability{Score: "10"}, Intelligence: Ability{Score: "10"},
			Wisdom: Ability{Score: "10"}, Charisma: Ability{Score: "10"},
		},
	}
	autoFill(&char)
	// Should clamp to level 1
	if char.Level != 1 {
		t.Errorf("Level = %d, want 1 (clamped)", char.Level)
	}
	if char.Stats.Proficiency != "+2" {
		t.Errorf("Proficiency = %q, want +2", char.Stats.Proficiency)
	}
}

// ===== autoFill Hoisting =====

func TestAutoFill_HoistsData(t *testing.T) {
	char := Character{
		Level: 1,
		Abilities: Abilities{
			Strength: Ability{Score: "10"}, Dexterity: Ability{Score: "10"},
			Constitution: Ability{Score: "10"}, Intelligence: Ability{Score: "10"},
			Wisdom: Ability{Score: "10"}, Charisma: Ability{Score: "10"},
		},
		Proficiencies: Proficiencies{
			Languages:    []string{"Common", "Elvish"},
			Tools:        []string{"Herbalism Kit"},
			RacialTraits: []string{"Versatile"},
		},
		SpellSlots: SpellSlots{Level1: 2},
	}
	autoFill(&char)

	if len(char.Languages) != 2 {
		t.Errorf("Languages not hoisted: got %d, want 2", len(char.Languages))
	}
	if len(char.Tools) != 1 {
		t.Errorf("Tools not hoisted: got %d, want 1", len(char.Tools))
	}
	if len(char.RacialTraits) != 1 {
		t.Errorf("RacialTraits not hoisted: got %d, want 1", len(char.RacialTraits))
	}
	if len(char.SpellSlotDots.Level1) == 0 {
		t.Error("SpellSlotDots not built")
	}
}

// ===== SpellCards =====

func TestAutoFill_SpellCards(t *testing.T) {
	char := Character{
		Level: 1,
		Abilities: Abilities{
			Strength: Ability{Score: "10"}, Dexterity: Ability{Score: "10"},
			Constitution: Ability{Score: "10"}, Intelligence: Ability{Score: "10"},
			Wisdom: Ability{Score: "10"}, Charisma: Ability{Score: "10"},
		},
		Spells: []Spell{
			{Name: "Fireball"},
			{Name: "Shield"},
		},
	}
	autoFill(&char)

	if char.SpellCards[0].Name != "Fireball" {
		t.Errorf("SpellCards[0] = %q, want Fireball", char.SpellCards[0].Name)
	}
	if char.SpellCards[1].Name != "Shield" {
		t.Errorf("SpellCards[1] = %q, want Shield", char.SpellCards[1].Name)
	}
	if char.SpellCards[2].Name != "" {
		t.Errorf("SpellCards[2] should be empty, got %q", char.SpellCards[2].Name)
	}
}

// ===== LevelCards =====

func TestAutoFill_LevelCards(t *testing.T) {
	char := Character{
		Level: 1,
		Abilities: Abilities{
			Strength: Ability{Score: "10"}, Dexterity: Ability{Score: "10"},
			Constitution: Ability{Score: "10"}, Intelligence: Ability{Score: "10"},
			Wisdom: Ability{Score: "10"}, Charisma: Ability{Score: "10"},
		},
		Levels: []Level{
			{Title: "Wizard 1", Features: []Feature{{Name: "Spellcasting"}}},
			{Title: "Wizard 2", Features: []Feature{{Name: "Evocation"}}},
		},
	}
	autoFill(&char)

	if char.LevelCards[0].Title != "Wizard 1" {
		t.Errorf("LevelCards[0].Title = %q, want Wizard 1", char.LevelCards[0].Title)
	}
	if len(char.LevelCards[0].Features) != 1 || char.LevelCards[0].Features[0].Name != "Spellcasting" {
		t.Errorf("LevelCards[0].Features unexpected: %+v", char.LevelCards[0].Features)
	}
	if char.LevelCards[1].Title != "Wizard 2" {
		t.Errorf("LevelCards[1].Title = %q, want Wizard 2", char.LevelCards[1].Title)
	}
	if char.LevelCards[2].Title != "" {
		t.Errorf("LevelCards[2] should be empty, got %q", char.LevelCards[2].Title)
	}
}

// ===== Feature Parsing Tests =====

func TestFeatureParsing(t *testing.T) {
	tomlData := `
[[levels]]
title = "Wizard 1"
[[levels.features]]
name = "Arcane Recovery"
description = ""
[[levels.features]]
name = "Spellcasting"
description = "You can cast spells."

[[levels]]
title = "Wizard 2"
[[levels.features]]
name = "School of Evocation"
description = ""
`
	var char Character
	if _, err := toml.Decode(tomlData, &char); err != nil {
		t.Fatalf("TOML parse error: %v", err)
	}

	if len(char.Levels) != 2 {
		t.Fatalf("Expected 2 levels, got %d", len(char.Levels))
	}

	// Level 1: two features
	if len(char.Levels[0].Features) != 2 {
		t.Fatalf("Level 1: expected 2 features, got %d", len(char.Levels[0].Features))
	}
	if char.Levels[0].Features[0].Name != "Arcane Recovery" {
		t.Errorf("Feature 0 name = %q, want Arcane Recovery", char.Levels[0].Features[0].Name)
	}
	if char.Levels[0].Features[1].Description != "You can cast spells." {
		t.Errorf("Feature 1 desc = %q, want 'You can cast spells.'", char.Levels[0].Features[1].Description)
	}

	// Level 2: one feature
	if len(char.Levels[1].Features) != 1 {
		t.Fatalf("Level 2: expected 1 feature, got %d", len(char.Levels[1].Features))
	}
	if char.Levels[1].Features[0].Name != "School of Evocation" {
		t.Errorf("Feature name = %q, want School of Evocation", char.Levels[1].Features[0].Name)
	}
}

func TestFullPipeline_Barath(t *testing.T) {
	tomlPath := filepath.Join(".", "barath.toml")
	if _, err := os.Stat(tomlPath); os.IsNotExist(err) {
		t.Skip("barath.toml not found, skipping integration test")
	}

	var char Character
	if _, err := toml.DecodeFile(tomlPath, &char); err != nil {
		t.Fatalf("TOML parse error: %v", err)
	}

	autoFill(&char)

	// Barath is level 1, CHA caster
	if char.Stats.Proficiency != "+2" {
		t.Errorf("Proficiency = %q, want +2", char.Stats.Proficiency)
	}
	// Spell Attack = prof(2) + CHA mod(2) = +4
	if char.Stats.SpellAttackBonus != "+4" {
		t.Errorf("SpellAttackBonus = %q, want +4", char.Stats.SpellAttackBonus)
	}
	// Spell Save DC = 8 + 2 + 2 = 12
	if char.Stats.SpellSaveDC != "12" {
		t.Errorf("SpellSaveDC = %q, want 12", char.Stats.SpellSaveDC)
	}

	// Verify structured features parsed
	if len(char.Levels) != 1 {
		t.Fatalf("Expected 1 level, got %d", len(char.Levels))
	}
	if len(char.Levels[0].Features) != 2 {
		t.Fatalf("Expected 2 features, got %d", len(char.Levels[0].Features))
	}
	if char.Levels[0].Features[0].Name != "Hexblade's Curse" {
		t.Errorf("Feature 0 name = %q, want Hexblade's Curse", char.Levels[0].Features[0].Name)
	}
	if char.Levels[0].Features[1].Name != "Hex Warrior" {
		t.Errorf("Feature 1 name = %q, want Hex Warrior", char.Levels[0].Features[1].Name)
	}

	// Verify racial traits hoisted (5 Loxodon traits)
	if len(char.RacialTraits) != 5 {
		t.Errorf("Expected 5 racial traits, got %d", len(char.RacialTraits))
	}

	// Render template
	tmplPath := filepath.Join(".", "Character_Sheet.tmpl")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		t.Fatalf("Template parse error: %v", err)
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, char); err != nil {
		t.Fatalf("Template execute error: %v", err)
	}

	html := buf.String()
	checks := []string{
		"Barath Ironvow",
		"Hexblade",
		"Hexblade&#39;s Curse",
		"Hex Warrior",
		"racial-trait",
	}
	for _, check := range checks {
		if !strings.Contains(html, check) {
			t.Errorf("HTML output missing %q", check)
		}
	}

	t.Logf("Barath integration test: rendered %d bytes of HTML", len(html))
}
