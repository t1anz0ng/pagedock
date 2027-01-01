package manager

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSkillText(t *testing.T) {
	if sum := skillSum([]byte(skillText)); shippedSkills[len(shippedSkills)-1] != sum {
		t.Errorf("SKILL.md changed. Update the end of shippedSkills as its comment says, with %s", sum)
	}
	// The limits of the Agent Skills format. Some tools skip a skill that breaks them.
	m := regexp.MustCompile(`^---\nname: pagedock\ndescription: ([^\n]+)\n---\n`).FindStringSubmatch(skillText)
	if m == nil || len(m[1]) > 1024 || strings.Contains(m[1], ": ") || strings.Contains(m[1], " #") {
		t.Fatal("the description has to be one plain YAML line of at most 1024 characters")
	}
}

func TestEditedSkillIsKept(t *testing.T) {
	m, home := open(t)
	dir := filepath.Join(home, ".claude", "skills", "pagedock")
	file := filepath.Join(dir, "SKILL.md")
	state := func() SkillTarget { _, l := m.Skill(); return l[0] }
	set := func(on bool) {
		t.Helper()
		if err := m.SetSkill("claude", on); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(path, text string) {
		t.Helper()
		if b, err := os.ReadFile(path); err != nil || string(b) != text {
			t.Fatalf("%s: %v %.60q", path, err, b)
		}
	}
	set(true)
	if s := state(); !s.Installed || s.Outdated || s.Edited {
		t.Fatalf("%+v", s)
	}

	// A copy from an older release is replaced.
	old := "an older skill"
	shippedSkills = append([]string{skillSum([]byte(old))}, shippedSkills...)
	defer func() { shippedSkills = shippedSkills[1:] }()
	write(t, file, old)
	if s := state(); !s.Outdated || s.Edited {
		t.Fatalf("%+v", s)
	}
	set(true)
	holds(file, skillText)
	if exists(filepath.Join(dir, "SKILL.edited.md")) {
		t.Fatal("kept a copy that nobody edited")
	}

	// An edited one isn't offered an update, and is kept when the skill is installed again or removed.
	write(t, file, "mine")
	if s := state(); !s.Installed || s.Outdated || !s.Edited {
		t.Fatalf("%+v", s)
	}
	set(true)
	holds(file, skillText)
	holds(filepath.Join(dir, "SKILL.edited.md"), "mine")
	write(t, file, "mine too")
	set(false)
	holds(filepath.Join(dir, "SKILL.edited.md"), "mine")
	holds(filepath.Join(dir, "SKILL.edited 2.md"), "mine too")
	if state().Installed {
		t.Fatal("still installed")
	}

	// Without edits, nothing is left behind.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	set(true)
	set(false)
	if exists(dir) {
		t.Fatal("the folder is still there")
	}
}
