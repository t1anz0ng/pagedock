package ingest

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// ClaudeDataDir can come with an artifact that keeps its content on claude.ai. It holds one
// file for each collection, such as items.jsonl, with a document on each line: {"id": …, "data": …}.
const ClaudeDataDir = "claude-data"

const claudeDataFile = OfflineDir + "/claude-data.js"

//go:embed claudedata.js
var claudeDataCode string

var (
	headTag = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)
	docType = regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)
)

// BakeData makes the data in ClaudeDataDir available to the page without claude.ai.
func BakeData(root, entry string) error {
	dir := filepath.Join(root, ClaudeDataDir)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil
	}
	docs := map[string]json.RawMessage{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || filepath.Ext(p) != ".jsonl" {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		collection := strings.TrimSuffix(filepath.ToSlash(rel), ".jsonl")
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, 8<<20)
		for n := 1; lines.Scan(); n++ {
			if len(bytes.TrimSpace(lines.Bytes())) == 0 {
				continue
			}
			var line struct {
				ID   string          `json:"id"`
				Data json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(lines.Bytes(), &line); err != nil || line.ID == "" || !bytes.HasPrefix(bytes.TrimSpace(line.Data), []byte("{")) {
				return library.Errorf("Line %d of %s isn't a document with an id and data.", n, path.Join(ClaudeDataDir, filepath.ToSlash(rel)))
			}
			docs[collection+"/"+line.ID] = line.Data
		}
		return lines.Err()
	})
	if err != nil {
		return err
	}
	data, err := json.Marshal(docs)
	if err != nil {
		return err
	}
	out := filepath.Join(root, filepath.FromSlash(claudeDataFile))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, []byte(strings.TrimRight(claudeDataCode, "\n")+"("+string(data)+")\n"), 0o644); err != nil {
		return err
	}
	file := filepath.Join(root, entry)
	page, err := os.ReadFile(file)
	if err != nil || bytes.Contains(page, []byte(claudeDataFile)) {
		return err
	}
	at := 0 // before every other script
	if m := headTag.FindIndex(page); m != nil {
		at = m[1]
	} else if m := docType.FindIndex(page); m != nil {
		at = m[1]
	}
	ours := sealed(page)
	page = bytes.Join([][]byte{page[:at], []byte(`<script src="` + claudeDataFile + `"></script>`), page[at:]}, nil)
	if ours {
		page = seal(page)
	}
	return os.WriteFile(file, page, 0o644)
}
