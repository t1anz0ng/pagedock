package manager

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

//go:embed SKILL.md
var skillText string

// MigratePrompt asks an agent to bring existing pages in.
//
//go:embed MIGRATE.md
var MigratePrompt string

// shippedSkills are the SHA-256 sums of every SKILL.md that a release installed, oldest first. An installed copy with
// another sum was edited by the person. The last one is the current text: change it with SKILL.md, but add
// a line instead when the text before it was in a release.
var shippedSkills = []string{
	"fc31e0bb81d3541f909bbbdb6bcea50fda809ab7187a33cae488be32a491e3ab", // 0.0.1
	"c7f7318b99b2a730199d5c6ea1a1b74aef62819bf8f6e63a28a2ce09e312f9bd", // 0.0.7
	"c953661d4ed40cc070e1e5f379505afe3249b8c8488770a7a76aa76624d92d6b", // 0.0.8
	"c1baacbaaefe47fb97fad78ab3e89e9db9d8ea9c06697f13b14a54f134dee44d", // 0.0.11
}

func skillSum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// editedSkill reports whether an installed copy holds something that PageDock didn't write.
func editedSkill(data []byte) bool {
	return string(data) != skillText && !slices.Contains(shippedSkills, skillSum(data))
}

// SkillTarget is a place where agents look for skills.
type SkillTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	// Detected means the agent appears to be set up on this computer.
	Detected  bool `json:"detected"`
	Installed bool `json:"installed"`
	// Outdated means that the copy is from another version of PageDock, unchanged.
	Outdated bool `json:"outdated"`
	// Edited means that the person changed the copy, so PageDock doesn't offer to update it.
	Edited bool `json:"edited"`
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
			t.Installed, t.Edited = true, editedSkill(data)
			t.Outdated = !t.Edited && string(data) != skillText
		}
		out = append(out, t)
	}
	return skillText, out
}

// keepEdited renames a copy that the person edited, so that neither an update nor a removal loses it.
// Agents only read SKILL.md.
func keepEdited(file string) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !editedSkill(data) {
		return err
	}
	kept := filepath.Join(filepath.Dir(file), "SKILL.edited.md")
	for n := 2; ; n++ {
		if _, err := os.Lstat(kept); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(file, kept)
		} else if err != nil {
			return err
		}
		kept = filepath.Join(filepath.Dir(file), fmt.Sprintf("SKILL.edited %d.md", n))
	}
}

// SetSkill installs, updates or removes the skill for one target. A copy that the person edited is kept beside it.
func (m *Manager) SetSkill(id string, install bool) error {
	for _, h := range skillHomes {
		if h.id != id {
			continue
		}
		file := m.skillFile(h.home)
		if err := keepEdited(file); err != nil {
			return err
		}
		if !install {
			err := os.Remove(file)
			if errors.Is(err, fs.ErrNotExist) {
				err = nil // it was edited, or is gone already
			}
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
