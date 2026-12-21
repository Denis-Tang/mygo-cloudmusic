package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Only usable pre-icon settings migrate to the classic record, and a save keeps the result on restart.
func TestSettingsIconMigration(t *testing.T) {
	for _, tt := range []struct {
		name, file    string
		classic       bool
		accent, color string
	}{
		{name: "new install", accent: defaultAccentID},
		{name: "legacy stable", file: `{"appearance":"dark","volume":0.35}`, classic: true, accent: defaultAccentID},
		{name: "preview with omitted false", file: `{"accentColor":"sage"}`, accent: "sage"},
		{name: "preview with empty accent", file: `{"accentColor":""}`},
		{name: "preview with natural sign and custom colors", file: `{"accentColor":"sage","iconColor":"blue"}`, accent: "sage", color: "blue"},
		{name: "preview with classic record and custom colors", file: `{"classicIcon":true,"accentColor":"sage","iconColor":"blue"}`, classic: true, accent: "sage", color: "blue"},
		{name: "explicit natural sign without accent", file: `{"classicIcon":false}`, accent: defaultAccentID},
		{name: "explicit icon color without accent", file: `{"iconColor":"blue"}`, accent: defaultAccentID, color: "blue"},
		{name: "truncated", file: `{"volume":0.35,`, accent: defaultAccentID},
		{name: "wrong field type", file: `{"classicIcon":true,"volume":"loud"}`, accent: defaultAccentID},
		{name: "null", file: `null`, accent: defaultAccentID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if tt.file != "" {
				if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			assertChoice := func(stage string, s settings) {
				t.Helper()
				if s.ClassicIcon != tt.classic || s.IconColor != tt.color {
					t.Fatalf("%s: (classic, color) = (%t, %q), want (%t, %q)", stage, s.ClassicIcon, s.IconColor, tt.classic, tt.color)
				}
				if s.AccentColor != tt.accent {
					t.Fatalf("%s: accent = %q, want %q", stage, s.AccentColor, tt.accent)
				}
			}
			s := loadSettingsFile(path)
			assertChoice("first load", s)
			if err := s.save(); err != nil {
				t.Fatal(err)
			}
			assertChoice("restart", loadSettingsFile(path))
		})
	}
}

// Choosing the natural sign after migrating a legacy file prevents a later upgrade from restoring the record.
func TestSettingsIconMigrationPreservesLaterChoice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"volume":0.35}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFile(path)
	if !s.ClassicIcon || s.Volume != 0.35 {
		t.Fatalf("legacy settings loaded as classic = %t, volume = %v", s.ClassicIcon, s.Volume)
	}
	s.ClassicIcon = false
	s.AccentColor = "sage"
	s.IconColor = "blue"
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var choice struct {
		ClassicIcon *bool `json:"classicIcon"`
	}
	if err := json.Unmarshal(b, &choice); err != nil {
		t.Fatal(err)
	}
	if choice.ClassicIcon == nil || *choice.ClassicIcon {
		t.Fatal("the natural sign was not saved as an explicit choice")
	}
	if got := loadSettingsFile(path); got.ClassicIcon || got.AccentColor != "sage" || got.IconColor != "blue" || got.Volume != 0.35 {
		t.Fatalf("later load changed the saved choices: classic = %t, accent = %q, color = %q, volume = %v", got.ClassicIcon, got.AccentColor, got.IconColor, got.Volume)
	}
}
