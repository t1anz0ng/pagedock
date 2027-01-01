package manager

import (
	_ "embed"
	"os"
	"path/filepath"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

//go:embed SKILL.md
var skillText string

// MigratePrompt asks an agent to bring existing pages in.
//
//go:embed MIGRATE.md
var MigratePrompt string

// SkillTarget is a place where agents look for skills.
type SkillTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	// Detected means the agent appears to be set up on this computer.
	Detected  bool `json:"detected"`
	Installed bool `json:"installed"`
	Outdated  bool `json:"outdated"`
}

var skillHomes = []struct{ id, name, home string }{
	{"claude", "Claude Code", ".claude"},
	{"agents", "Codex, Cursor, Gemini CLI and others", ".agents"},
}

func (m *Manager) skillFile(home string) string {
	return filepath.Join(m.home, home, "skills", "pagedock", "SKILL.md")
}

// Skill returns the skill text and where it can be installed.
func (m *Manager) Skill() (string, []SkillTarget) {
	out := []SkillTarget{}
	for _, h := range skillHomes {
		t := SkillTarget{ID: h.id, Name: h.name, Path: m.skillFile(h.home), Detected: exists(filepath.Join(m.home, h.home))}
		if data, err := os.ReadFile(t.Path); err == nil {
			t.Installed, t.Outdated = true, string(data) != skillText
		}
		out = append(out, t)
	}
	return skillText, out
}

// SetSkill installs, updates or removes the skill for one target.
func (m *Manager) SetSkill(id string, install bool) error {
	for _, h := range skillHomes {
		if h.id != id {
			continue
		}
		file := m.skillFile(h.home)
		if !install {
			err := os.Remove(file)
			_ = os.Remove(filepath.Dir(file)) // kept if the person added files
			return err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		return os.WriteFile(file, []byte(skillText), 0o644)
	}
	return library.ErrNotFound
}
