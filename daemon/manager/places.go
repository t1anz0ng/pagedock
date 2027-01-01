package manager

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/library"
)

// Agents keep writing to the paths they know. This file remembers where categories and folders were in the Vault
// before they were renamed or moved, and brings what is written there to where they are now.

const maxFormerPlaces = 500 // old paths of categories and folders that are remembered

const sep = string(filepath.Separator)

// below reports whether a path is inside a folder. Like most Mac disks, it ignores upper and lower case.
func below(rel, dir string) bool {
	return strings.HasPrefix(strings.ToLower(rel), strings.ToLower(dir)+sep)
}

// places maps the id of every category and folder to its path in the Vault, without those that have none.
func places(l *library.Library) map[string]string {
	out := map[string]string{}
	for _, c := range l.Categories {
		if p := placePath(l, c.ID, ""); p != "" {
			out[c.ID] = p
		}
	}
	for _, f := range l.Folders {
		if p := placePath(l, f.CategoryID, f.ID); p != "" {
			out[f.ID] = p
		}
	}
	return out
}

// placeAt finds the category or folder that has a path in the Vault, or "".
func placeAt(l *library.Library, rel string) string {
	for id, p := range places(l) {
		if strings.EqualFold(p, rel) {
			return id
		}
	}
	return ""
}

// rememberPlaces updates the old paths after the library changed from old to next. A category or folder that
// really uses a path again always wins over what was there before.
func rememberPlaces(old, next *library.Library) {
	owner := map[string]string{} // whose file is at a path now
	for _, p := range next.Pages {
		if p.DropPath != "" {
			owner[strings.ToLower(p.DropPath)] = p.ID
		}
	}
	for i := range next.Pages {
		p := &next.Pages[i]
		p.DropFormer = slices.DeleteFunc(p.DropFormer, func(f string) bool {
			id := owner[strings.ToLower(f)]
			return id != "" && id != p.ID
		})
	}
	if slices.Equal(old.Categories, next.Categories) && slices.Equal(old.Folders, next.Folders) {
		return
	}
	was, now := places(old), places(next)
	for id, path := range now {
		if strings.EqualFold(was[id], path) {
			continue
		}
		// It is new at this path. Unless it came back, folders that were below the path belonged to something else.
		back := slices.ContainsFunc(next.FormerPlaces, func(f library.FormerPlace) bool { return f.ID == id && strings.EqualFold(f.Path, path) })
		next.FormerPlaces = slices.DeleteFunc(next.FormerPlaces, func(f library.FormerPlace) bool {
			return !back && below(f.Path, path)
		})
	}
	var left []library.FormerPlace
	for id, path := range was {
		if now[id] != "" && !strings.EqualFold(now[id], path) {
			left = append(left, library.FormerPlace{Path: path, ID: id})
		}
	}
	slices.SortFunc(left, func(a, b library.FormerPlace) int { return strings.Compare(a.Path, b.Path) })
	for _, f := range left {
		next.FormerPlaces = append(slices.DeleteFunc(next.FormerPlaces, func(o library.FormerPlace) bool { return strings.EqualFold(o.Path, f.Path) }), f)
	}
	used := map[string]bool{}
	for _, path := range now {
		used[strings.ToLower(path)] = true
	}
	next.FormerPlaces = slices.DeleteFunc(next.FormerPlaces, func(f library.FormerPlace) bool { return now[f.ID] == "" || used[strings.ToLower(f.Path)] })
	if n := len(next.FormerPlaces) - maxFormerPlaces; n > 0 {
		next.FormerPlaces = slices.Delete(next.FormerPlaces, 0, n)
	}
}

// placeNow says where a folder in the Vault is now, if it or one around it was renamed or moved.
func placeNow(l *library.Library, place []string) (now []string, moved bool) {
	all := places(l)
	used := map[string]bool{}
	for _, p := range all {
		used[strings.ToLower(p)] = true
	}
	now = place
next:
	for range 20 { // what it leads to may have moved as well
		for n := len(now); n > 0; n-- {
			path := filepath.Join(now[:n]...)
			if used[strings.ToLower(path)] {
				return now, moved
			}
			for _, f := range l.FormerPlaces {
				if strings.EqualFold(f.Path, path) && all[f.ID] != "" {
					now, moved = append(strings.Split(all[f.ID], sep), now[n:]...), true
					continue next
				}
			}
		}
		break
	}
	return now, moved
}

// renamed is a folder that someone renamed or moved by hand.
type renamed struct{ id, from, to string }

// findRenamed works out which categories and folders were renamed or moved by hand: their folder is gone, and
// its pages are all in one other folder that isn't a category or folder yet.
func findRenamed(l *library.Library, items []dropItem, known map[string]library.Page, gone []library.Page) []renamed {
	dir := l.Settings.DropDir
	ids := map[string]string{}
	for id, path := range places(l) {
		ids[strings.ToLower(path)] = id
	}
	votes := map[string]renamed{}
	split := map[string]bool{}
	for _, it := range items {
		if _, seen := known[it.rel]; seen {
			continue
		}
		p := l.Page(movedPage(it, gone))
		if p == nil || p.DropMove || filepath.Dir(p.DropPath) == "." {
			continue
		}
		from := strings.Split(filepath.Dir(p.DropPath), sep)
		for n := 1; n <= len(from); n++ {
			path, rest := filepath.Join(from[:n]...), from[n:]
			id, k := ids[strings.ToLower(path)], len(it.place)-len(rest)
			if id == "" || there(filepath.Join(dir, path)) || k < 1 || !slices.Equal(it.place[k:], rest) {
				continue
			}
			to := filepath.Join(it.place[:k]...)
			if v, ok := votes[id]; ok && v.to != to {
				split[id] = true
			}
			votes[id] = renamed{id, path, to}
			break
		}
	}
	var out []renamed
	for id, v := range votes {
		if !split[id] && ids[strings.ToLower(v.to)] == "" && !strings.EqualFold(strings.Split(v.to, sep)[0], library.InboxSlug) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b renamed) int { return strings.Compare(a.from, b.from) })
	return out
}

// followFolder does in the library what was done to a folder by hand, so that it keeps its pages and details.
func (m *Manager) followFolder(r renamed) error {
	parts := strings.Split(r.to, sep)
	name, around := parts[len(parts)-1], parts[:len(parts)-1]
	cat, parent, err := m.ensurePlace(around)
	if err != nil {
		return err
	}
	return m.Update(func(l *library.Library) error {
		c, f := l.Category(r.id), l.Folder(r.id)
		switch {
		case c == nil && f == nil || placeAt(l, r.to) != "":
			return nil
		case c != nil && len(around) == 0:
			return l.RenameCategory(r.id, name)
		case f != nil && len(around) > 0:
			return l.UpdateFolder(r.id, name, cat, parent)
		}
		// A category became a folder, or the other way round. What is in it goes along.
		id, toCat, toFolder := newID(), cat, ""
		if c != nil {
			if _, err := l.AddFolder(id, name, cat, parent); err != nil {
				return err
			}
			toFolder = id
		} else {
			if _, err := l.AddCategory(id, name, "", ""); err != nil {
				return err
			}
			toCat = id
		}
		inside := func(categoryID, folderID string) bool {
			return c != nil && categoryID == r.id && folderID == "" || f != nil && folderID == r.id
		}
		for _, s := range slices.Clone(l.Folders) {
			if inside(s.CategoryID, s.ParentID) {
				if err := l.UpdateFolder(s.ID, s.Name, toCat, toFolder); err != nil {
					return err
				}
			}
		}
		for i := range l.Pages {
			if p := &l.Pages[i]; inside(p.CategoryID, p.FolderID) {
				if err := l.PlacePage(p, p.Name, toCat, toFolder); err != nil {
					return err
				}
			}
		}
		l.Categories = slices.DeleteFunc(l.Categories, func(o library.Category) bool { return o.ID == r.id })
		l.Folders = slices.DeleteFunc(l.Folders, func(o library.Folder) bool { return o.ID == r.id })
		for i := range l.FormerPlaces {
			if l.FormerPlaces[i].ID == r.id {
				l.FormerPlaces[i].ID = id
			}
		}
		l.FormerPlaces = append(l.FormerPlaces, library.FormerPlace{Path: r.from, ID: id})
		return nil
	})
}

// pageIn finds the page that an item was before the folder around it was renamed or moved by hand.
func pageIn(list []renamed, it dropItem, gone []library.Page) string {
	for _, r := range list {
		if rest, ok := strings.CutPrefix(it.rel, r.to+sep); ok {
			for _, p := range gone {
				if p.DropPath == filepath.Join(r.from, rest) {
					return p.ID
				}
			}
		}
	}
	return ""
}

// bringFiles moves files that were saved to the old path of a page with its own folder into the folder it has now.
// Agents often write only some of the files. Those that are replaced go to Removed. waiting holds old paths that
// can't be handled yet. The caller holds scan.
func (m *Manager) bringFiles(settle time.Duration) (waiting map[string]bool, problems map[string]error) {
	waiting, problems = map[string]bool{}, map[string]error{}
	l := m.snapshot()
	dir := l.Settings.DropDir
	for i := range l.Pages {
		p := &l.Pages[i]
		if p.DropPath == "" || len(p.DropFormer) == 0 {
			continue
		}
		now := filepath.Join(dir, p.DropPath)
		if st, err := os.Stat(now); err != nil || !st.IsDir() {
			continue
		}
		for _, old := range p.DropFormer {
			from := filepath.Join(dir, old)
			st, err := os.Lstat(from)
			if err != nil || !st.IsDir() || sameDir(from, now) || below(p.DropPath, old) || below(old, p.DropPath) {
				continue
			}
			if slices.ContainsFunc(l.Pages, func(o library.Page) bool { return below(o.DropPath, old) }) {
				continue // it holds other pages now
			}
			list, err := files(from)
			if err != nil || len(list) == 0 {
				continue
			}
			if !isPage(from, p.CurrentVersion().Entry) {
				other := placeAt(&l, old) != ""
				for rel := range list {
					switch strings.ToLower(filepath.Ext(rel)) {
					case ".html", ".htm", ".zip": // a page of its own, unless this page has that file
						other = other || !there(filepath.Join(now, rel))
					}
				}
				if other {
					continue
				}
			}
			if _, last, err := fingerprint(from); err != nil || settle > 0 && time.Since(last) < settle || unread(now, p) {
				waiting[old] = true
				continue
			}
			for rel := range list {
				if err := m.bringFile(filepath.Join(from, rel), filepath.Join(now, rel), p.ID); err != nil {
					waiting[old], problems[old] = true, err
					break
				}
			}
			if problems[old] == nil {
				removeEmpty(from)
				m.removeLeft(filepath.Dir(old))
			}
			break // the page has changes to read now
		}
	}
	return waiting, problems
}

func (m *Manager) bringFile(from, to, id string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if there(to) {
		if err := moveAway(to, filepath.Join(m.dir, "Removed", id+" "+newID()+" "+filepath.Base(to))); err != nil {
			return err
		}
	}
	return os.Rename(from, to)
}

// removeEmpty removes the empty folders in a folder, and the folder itself if nothing is left.
func removeEmpty(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, d := range slices.Backward(dirs) {
		_ = os.Remove(d)
	}
}

// removeLeft leaves no empty folder behind, unless it stands for a category or folder that still exists.
func (m *Manager) removeLeft(rel string) {
	l := m.snapshot()
	kept := map[string]bool{}
	for _, path := range places(&l) {
		kept[strings.ToLower(path)] = true
	}
	for d := rel; d != "." && !kept[strings.ToLower(d)]; d = filepath.Dir(d) {
		if os.Remove(filepath.Join(l.Settings.DropDir, d)) != nil {
			break
		}
	}
}
