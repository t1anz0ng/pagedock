package manager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/ingest"
	"github.com/t1anz0ng/pagedock/daemon/library"
)

// The Vault is the folder that holds a file for every page, except for linked ones. The library keeps its own
// copy of every version and serves pages from there, so the file in the Vault is never the only copy.

const (
	vaultMeta      = ".pagedock" // in the Vault; scans leave it out because it is hidden
	fillBatch      = 20          // pages that are put in the Vault before the library is saved
	maxFormerPaths = 20          // old paths that are remembered for a page
)

// VaultState tells the app how the Vault is doing.
type VaultState struct {
	Pending int    `json:"pending"` // pages that aren't in it yet
	Error   string `json:"error"`   // why they can't be put there
	Gone    bool   `json:"gone"`    // the whole folder is away, such as on a disk that isn't connected
	Create  bool   `json:"create"`  // it is away, but its parent folder is there, so it can be made again
	News    bool   `json:"news"`    // the pages of an older library were put there, and the person hasn't been told
}

// vaultFile is .pagedock/vault.json. With it, a copied Vault can be read on another Mac.
type vaultFile struct {
	Format     int                `json:"format"`
	Categories []library.Category `json:"categories"`
	Folders    []library.Folder   `json:"folders"`
	Pages      []vaultPage        `json:"pages"`
}

type vaultPage struct {
	ID         string    `json:"id"`
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	CategoryID string    `json:"categoryId"`
	FolderID   string    `json:"folderId"`
	Source     string    `json:"source"`
	SourceURL  string    `json:"sourceUrl"`
	Tags       []string  `json:"tags"`
	Notes      string    `json:"notes"`
	Favorite   bool      `json:"favorite"`
	Off        bool      `json:"off"`
	SPA        bool      `json:"spa"`
	Browse     bool      `json:"browse"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`

	// Sum is the content of the file at Path. Ready says that the page looks different from that file, and that
	// .pagedock/ready/<id> holds it as it is shown. Older says that an older version is shown.
	Sum   string `json:"sum"`
	Ready bool   `json:"ready"`
	Older bool   `json:"older"`
	// State is what Sum and Ready were worked out from.
	State string `json:"state"`
}

// pageID keeps ids from a file that anyone can edit from naming other folders.
var pageID = regexp.MustCompile(`^[a-z0-9]{6,32}$`)

func metaDir(vault string, more ...string) string {
	return filepath.Join(append([]string{vault, vaultMeta}, more...)...)
}

func readVault(vault string) vaultFile {
	var v vaultFile
	if data, err := os.ReadFile(metaDir(vault, "vault.json")); err == nil {
		if err := json.Unmarshal(data, &v); err != nil {
			log.Printf("vault.json can't be read: %v", err)
		}
	}
	v.Pages = slices.DeleteFunc(v.Pages, func(p vaultPage) bool {
		return !pageID.MatchString(p.ID) || !filepath.IsLocal(filepath.FromSlash(p.Path))
	})
	return v
}

func isVault(dir string) bool { return exists(metaDir(dir, "vault.json")) }

func (m *Manager) vaultDir() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lib.Settings.DropDir
}

func (m *Manager) snapshot() library.Library {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return clone(m.lib)
}

// vaultGone reports whether the whole Vault is away. Then no file counts as deleted.
func vaultGone(l *library.Library) bool {
	dir, tied := l.Settings.DropDir, 0
	if isVault(dir) {
		return false
	}
	for _, p := range l.Pages {
		if p.DropPath != "" {
			if tied++; there(filepath.Join(dir, p.DropPath)) {
				return false
			}
		}
	}
	return tied > 0
}

// noteAway tells the app when a page's file, or the whole Vault, disappeared or came back.
func (m *Manager) noteAway() {
	s := m.State()
	now := fmt.Sprint(s.Vault.Gone, s.Vault.Create)
	for _, p := range s.Pages {
		if p.NotInVault {
			now += " " + p.ID
		}
	}
	m.mu.Lock()
	changed := m.away != now
	m.away = now
	m.mu.Unlock()
	if changed {
		m.publish(Event{Type: "changed"})
	}
}

// canCreate reports whether the Vault's parent folder is there. If it isn't, a disk may be away.
func canCreate(dir string) bool {
	up := filepath.Dir(filepath.Clean(dir))
	st, err := os.Stat(up)
	return err == nil && st.IsDir() && up != "/Volumes"
}

// makeVault creates the Vault's folder, unless the one with the pages is away.
func (m *Manager) makeVault() error {
	l := m.snapshot()
	if !exists(l.Settings.DropDir) && vaultGone(&l) {
		return errDropGone
	}
	return os.MkdirAll(l.Settings.DropDir, 0o755)
}

// CreateVault makes a missing Vault again and puts all pages in it. Only the person can ask for that,
// because a Vault that is away may come back.
func (m *Manager) CreateVault() error {
	m.scan.Lock()
	defer m.scan.Unlock()
	l := m.snapshot()
	dir := l.Settings.DropDir
	if !vaultGone(&l) {
		return nil
	}
	if !canCreate(dir) {
		return library.Errorf("The folder around the Vault isn't there. Connect its disk, or choose another folder.")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return library.Errorf("The Vault can't be created. %s", vaultMessage(err))
	}
	if err := m.Update(func(l *library.Library) error {
		for i := range l.Pages {
			untie(&l.Pages[i])
		}
		return nil
	}); err != nil {
		return err
	}
	m.allowPutting()
	select { // the watcher waits while the folder is away
	case m.watch <- struct{}{}:
	default:
	}
	return nil
}

func there(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func (m *Manager) vaultState(l *library.Library) VaultState {
	s := VaultState{Error: m.vaultErr, Gone: vaultGone(l), News: l.VaultNews}
	s.Create = s.Gone && canCreate(l.Settings.DropDir)
	for _, p := range l.Pages {
		if p.LinkPath == "" && p.DropPath == "" {
			s.Pending++
		}
	}
	return s
}

// tidyVault asks for the Vault to be brought in line with the library soon.
func (m *Manager) tidyVault() {
	select {
	case m.vault <- struct{}{}:
	default:
	}
}

// keepVault puts pages in the Vault and keeps it in line with the library until ctx ends.
func (m *Manager) keepVault(ctx context.Context) {
	read := ""
	for {
		if dir := m.vaultDir(); dir != read { // a Vault from another Mac is read before its list is written again
			m.Scan(ctx, "file", settle)
			read = dir
		}
		m.updateVault(ctx)
		select {
		case <-ctx.Done():
			return
		case <-m.vault:
		}
		select { // changes often come in groups
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
		select {
		case <-m.vault:
		default:
		}
	}
}

func (m *Manager) updateVault(ctx context.Context) {
	if l := m.snapshot(); vaultGone(&l) {
		return
	}
	for ctx.Err() == nil && m.fillVault() {
	}
	m.scan.Lock()
	defer m.scan.Unlock()
	m.moveFiles()
	m.renewFiles()
	if err := m.writeVault(); err != nil {
		log.Printf("vault.json: %v", err)
	}
}

// fullStop reports whether an error would be the same for every page.
func fullStop(err error) bool {
	for _, e := range []error{syscall.ENOSPC, syscall.EDQUOT, syscall.EROFS, fs.ErrPermission} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func vaultMessage(err error) string {
	switch {
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return "The disk is full."
	case errors.Is(err, syscall.EROFS), errors.Is(err, fs.ErrPermission):
		return "PageDock may not write to this folder."
	}
	return err.Error()
}

// fillVault puts some pages that have no file yet in the Vault, and reports whether there may be more.
// Nothing in the library is moved or deleted. Stopping at any point is safe: a page counts as done once the library
// says so, and a file that was placed just before is recognised by its path and content.
func (m *Manager) fillVault() bool {
	m.scan.Lock()
	defer m.scan.Unlock()
	l := m.snapshot()
	dir := l.Settings.DropDir
	m.mu.RLock()
	stopped := m.vaultStop
	m.mu.RUnlock()
	if stopped {
		return false
	}
	type put struct {
		id, rel, hash, place string
		version              int
		isNew                bool
	}
	var done []put
	more, failed := false, error(nil)
	for i := range l.Pages {
		p := &l.Pages[i]
		if p.LinkPath != "" || p.DropPath != "" || m.cantPut[p.ID] {
			continue
		}
		if len(done) == fillBatch {
			more = true
			break
		}
		rel, hash, isNew, err := m.putFile(&l, p)
		if err != nil {
			log.Printf("putting %s in the Vault: %v", p.ID, err)
			failed = err
			if fullStop(err) {
				break
			}
			m.cantPut[p.ID] = true
			continue
		}
		p.DropPath = rel // the next page must not take this name
		done = append(done, put{p.ID, rel, hash, placeOf(&l, p), p.Current, isNew})
	}
	first := l.Vault == 0 && !more && failed == nil && len(m.cantPut) == 0
	if len(done) > 0 || first {
		err := m.Update(func(l *library.Library) error {
			for _, d := range done {
				if p := l.Page(d.id); p != nil && p.DropPath == "" {
					p.DropPath, p.DropHash, p.DropVersion, p.DropOwn = d.rel, d.hash, d.version, true
					former(p, "")                         // its own path isn't an old one
					p.DropMove = placeOf(l, p) != d.place // filed elsewhere in the meantime
				}
			}
			if first {
				l.Vault = 1
				l.VaultNews = slices.ContainsFunc(l.Pages, func(p library.Page) bool { return p.DropPath != "" })
			}
			return nil
		})
		if err != nil {
			for _, d := range done {
				if d.isNew {
					_ = os.RemoveAll(filepath.Join(dir, d.rel))
				}
			}
			failed, more = err, false
			if !fullStop(err) { // the library can't be saved, so the next pages would fail too
				m.stopVault(err)
			}
		}
	}
	switch {
	case failed != nil && fullStop(failed):
		m.stopVault(failed)
		return false
	case failed != nil:
		m.setVaultErr(vaultMessage(failed))
	}
	return more
}

func (m *Manager) setVaultErr(msg string) {
	m.mu.Lock()
	changed := m.vaultErr != msg
	m.vaultErr = msg
	m.mu.Unlock()
	if changed {
		m.publish(Event{Type: "changed"})
	}
}

func (m *Manager) stopVault(err error) {
	m.mu.Lock()
	m.vaultStop = true
	m.mu.Unlock()
	m.setVaultErr(vaultMessage(err))
}

// RetryVault tries again to put the remaining pages in the Vault.
func (m *Manager) RetryVault() {
	m.scan.Lock()
	defer m.scan.Unlock()
	m.allowPutting()
}

// allowPutting forgets earlier failures. The caller holds scan.
func (m *Manager) allowPutting() {
	clear(m.cantPut)
	m.mu.Lock()
	m.vaultStop, m.vaultErr = false, ""
	m.mu.Unlock()
	m.tidyVault()
}

// PutBack puts a page whose file was deleted by hand in the Vault again.
func (m *Manager) PutBack(id string) error {
	m.scan.Lock()
	defer m.scan.Unlock()
	p := m.Page(id)
	switch {
	case p == nil:
		return library.ErrNotFound
	case !p.NotInVault:
		return nil
	}
	_, _, err := m.handOver(p, m.vaultDir(), "")
	if err != nil && fullStop(err) {
		return library.Errorf("%s", vaultMessage(err))
	}
	return err
}

// dirName is how a category or folder is called on disk, where some characters aren't allowed.
func dirName(name string) string { return strings.NewReplacer("/", "-", ":", "-").Replace(name) }

// placeOf is the folder in the Vault that matches where a page is filed. It is empty for the Inbox, and for
// names that a scan would not read as a place.
func placeOf(l *library.Library, p *library.Page) string {
	return placePath(l, p.CategoryID, p.FolderID)
}

func placePath(l *library.Library, categoryID, folderID string) string {
	var names []string
	for f := l.Folder(folderID); f != nil; f = l.Folder(f.ParentID) {
		names = append(names, dirName(f.Name))
	}
	if c := l.Category(categoryID); c != nil {
		names = append(names, dirName(c.Name))
	}
	slices.Reverse(names)
	if len(names) > maxDepth || len(names) > 0 && strings.EqualFold(names[0], library.InboxSlug) {
		return ""
	}
	for _, n := range names {
		if len(n) > 200 || hidden(n) || n == ".." || strings.HasSuffix(n, "_files") {
			return ""
		}
	}
	return filepath.Join(names...)
}

// usablePlace is placeOf, or the top of the Vault when one of the folders on the way is itself a page.
func usablePlace(l *library.Library, p *library.Page) string {
	place := placeOf(l, p)
	for d := place; d != "" && d != "."; d = filepath.Dir(d) {
		if full := filepath.Join(l.Settings.DropDir, d); exists(full) && isPage(full, "") {
			return ""
		}
	}
	return place
}

// taken reports whether a path in the Vault belongs to something else than the page.
func taken(l *library.Library, self, rel string) bool {
	return there(filepath.Join(l.Settings.DropDir, rel)) || reserved(l, self, rel)
}

func reserved(l *library.Library, self, rel string) bool {
	same := func(o string) bool { return strings.EqualFold(o, rel) }
	return slices.ContainsFunc(l.Pages, func(o library.Page) bool {
		return o.ID != self && (same(o.DropPath) || slices.ContainsFunc(o.DropFormer, same))
	})
}

// numbered adds a number to a file name: page.html becomes page-2.html.
func numbered(rel string, n int) string {
	if n < 2 {
		return rel
	}
	ext := ""
	switch e := filepath.Ext(rel); strings.ToLower(e) {
	case ".html", ".htm", ".zip":
		ext = e
	}
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(rel, ext), n, ext)
}

func single(info ingest.Info) bool { return info.Files == 1 && info.Entry == "index.html" }

// earlier is where the page's file was last, or "".
func earlier(p *library.Page) string {
	if n := len(p.DropFormer); p.DropPath == "" && n > 0 {
		return p.DropFormer[n-1]
	}
	return p.DropPath
}

// earlierName splits that path into what putFile needs: the path without an extension, and whether it was a folder.
// A page that was filed elsewhere since then only keeps the name.
func earlierName(l *library.Library, p *library.Page) (stem string, folder bool) {
	rel := earlier(p)
	if rel == "" {
		return "", false
	}
	place := filepath.Dir(rel)
	if p.DropMove {
		place = usablePlace(l, p)
	}
	for d := place; d != "" && d != "."; d = filepath.Dir(d) {
		if full := filepath.Join(l.Settings.DropDir, d); exists(full) && isPage(full, "") {
			return "", false
		}
	}
	name, ext := filepath.Base(rel), filepath.Ext(rel)
	switch strings.ToLower(ext) {
	case ".html", ".htm":
		return filepath.Join(place, strings.TrimSuffix(name, ext)), false
	case ".zip":
		return filepath.Join(place, strings.TrimSuffix(name, ext)), true
	}
	return filepath.Join(place, name), true
}

// putFile copies the version being shown into the Vault, under the name its file had before or a free one. When the same copy is already at the
// path it would use, left by an attempt that was interrupted, it takes that one, and isNew is false.
// The caller holds scan.
func (m *Manager) putFile(l *library.Library, p *library.Page) (rel, hash string, isNew bool, err error) {
	dir := l.Settings.DropDir
	info, err := ingest.Inspect(m.versionDir(p.ID, p.Current))
	if err != nil {
		return "", "", false, err
	}
	base := filepath.Join(usablePlace(l, p), p.Slug)
	before, folder := earlierName(l, p)
	n := 1
	if before != "" {
		n = 0
	}
	asFile := false
	for ; ; n++ {
		stem := base
		asFile = single(info)
		switch {
		case n == 0:
			stem, asFile = before, asFile && !folder
		case n > 1:
			stem = fmt.Sprintf("%s-%d", base, n)
		}
		rel = stem
		if asFile {
			if rel += ".html"; n == 0 {
				rel = stem + filepath.Ext(earlier(p))
			}
		}
		if full := filepath.Join(dir, rel); there(full) && !reserved(l, p.ID, rel) && shows(full, info.Root, info.Entry, true) {
			hash, _, err = fingerprint(full)
			return rel, hash, false, err
		}
		if !taken(l, p.ID, stem) && !taken(l, p.ID, stem+".html") && !taken(l, p.ID, stem+".htm") && !taken(l, p.ID, stem+"_files") {
			break
		}
	}
	from, clean, err := m.stage(dir, info, asFile)
	defer clean()
	if err != nil {
		return "", "", false, err
	}
	if hash, _, err = fingerprint(from); err != nil {
		return "", "", false, err
	}
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", "", false, err
	}
	return rel, hash, true, os.Rename(from, full)
}

// stage copies a stored version into the Vault's hidden folder and compares it with the original. The result is
// one file or a folder, and only has to be renamed into place.
func (m *Manager) stage(dir string, info ingest.Info, asFile bool) (from string, clean func(), err error) {
	tmp := metaDir(dir, "tmp", newID())
	clean = func() { _ = os.RemoveAll(tmp) }
	if err := copyTree(info.Root, tmp); err != nil {
		return "", clean, err
	}
	if !shows(tmp, info.Root, info.Entry, true) {
		return "", clean, errors.New("the copy differs from the original")
	}
	if asFile {
		return filepath.Join(tmp, info.Entry), clean, nil
	}
	return tmp, clean, nil
}

// copyTree copies a file or folder. to must not exist.
func copyTree(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.Mkdir(dst, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		case !d.Type().IsRegular():
			return nil
		}
		return copyFile(p, dst)
	})
}

func copyFile(from, to string) error {
	if cloneFile(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chtimes(to, st.ModTime(), st.ModTime())
	}
	return err
}

func sameFile(a, b string) bool {
	x, err := os.Open(a)
	if err != nil {
		return false
	}
	defer x.Close()
	y, err := os.Open(b)
	if err != nil {
		return false
	}
	defer y.Close()
	if s, err := x.Stat(); err != nil || !s.Mode().IsRegular() {
		return false
	} else if t, err := y.Stat(); err != nil || s.Size() != t.Size() {
		return false
	}
	p, q := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(x, p)
		k, _ := io.ReadFull(y, q)
		if n != k || !bytes.Equal(p[:n], q[:k]) {
			return false
		}
		if err != nil {
			return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		}
	}
}

// files lists what a page folder holds, as paths inside it.
func files(root string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != root && hidden(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out[rel] = true
		}
		return nil
	})
	return out, err
}

// shows reports whether an item in the Vault holds a stored version as it is. The item may hold more files, such as
// the source of a built page, unless exact is set.
func shows(item, version, entry string, exact bool) bool {
	want, err := files(version)
	if err != nil || len(want) == 0 {
		return false
	}
	st, err := os.Stat(item)
	if err != nil {
		return false
	}
	if !st.IsDir() {
		// A file is stored as index.html, with the folder of its assets beside it.
		for rel := range want {
			from := filepath.Join(filepath.Dir(item), rel)
			if rel == entry {
				from = item
			}
			if !sameFile(from, filepath.Join(version, rel)) {
				return false
			}
		}
		return !exact || len(want) == 1
	}
	root := item
	if !exact {
		info, err := ingest.Inspect(item)
		if err != nil || info.Entry != entry {
			return false
		}
		root = info.Root
	}
	if exact {
		if have, err := files(root); err != nil || len(have) != len(want) {
			return false
		}
	}
	for rel := range want {
		if !sameFile(filepath.Join(root, rel), filepath.Join(version, rel)) {
			return false
		}
	}
	return true
}

// contentSum is the same on every Mac, unlike fingerprint, which looks at the times of files in folders.
func contentSum(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		sum, _, err := fingerprint(path)
		return sum, err
	}
	all, err := files(path)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(all))
	for rel := range all {
		names = append(names, rel)
	}
	slices.Sort(names)
	h := sha256.New()
	for _, rel := range names {
		sum, _, err := fingerprint(filepath.Join(path, rel))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%s\n", filepath.ToSlash(rel), sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sidecar is the folder that browsers save beside page.html, or "".
func sidecar(full string) string {
	switch ext := filepath.Ext(full); strings.ToLower(ext) {
	case ".html", ".htm":
		if d := strings.TrimSuffix(full, ext) + "_files"; exists(d) {
			return d
		}
	}
	return ""
}

// unread reports whether the page's file holds changes that haven't been read yet.
func unread(full string, p *library.Page) bool {
	hash, _, err := fingerprint(full)
	return err != nil || hash != p.DropHash
}

// setAside moves an item of the Vault to Removed, which the app empties into the Trash.
func (m *Manager) setAside(full, id string) error {
	side := sidecar(full)
	if err := moveAway(full, filepath.Join(m.dir, "Removed", id+" "+newID()+" "+filepath.Base(full))); err != nil {
		return err
	}
	if side != "" {
		return moveAway(side, filepath.Join(m.dir, "Removed", id+" "+newID()+" "+filepath.Base(side)))
	}
	return nil
}

// markMoves notes which files must follow their pages after the library changed from old to next.
func markMoves(old, next *library.Library) {
	for i := range next.Pages {
		p := &next.Pages[i]
		if earlier(p) == "" || p.DropMove {
			continue
		}
		if o := old.Page(p.ID); o != nil && o.DropPath == p.DropPath && placeOf(old, o) != placeOf(next, p) {
			p.DropMove = true
		}
	}
}

// former remembers a path that agents may still write to.
func former(p *library.Page, rel string) {
	p.DropFormer = slices.DeleteFunc(p.DropFormer, func(f string) bool { return f == rel || f == p.DropPath })
	if rel != "" && rel != p.DropPath {
		p.DropFormer = append(p.DropFormer, rel)
	}
	if n := len(p.DropFormer) - maxFormerPaths; n > 0 {
		p.DropFormer = slices.Delete(p.DropFormer, 0, n)
	}
}

// moveFiles moves the files of pages that were filed elsewhere in PageDock. The caller holds scan.
func (m *Manager) moveFiles() {
	l := m.snapshot()
	if vaultGone(&l) {
		return
	}
	for i := range l.Pages {
		if p := &l.Pages[i]; p.DropMove && p.DropPath != "" {
			if err := m.moveFile(&l, p); err != nil {
				log.Printf("moving %s in the Vault: %v", p.DropPath, err)
			}
		}
	}
}

func (m *Manager) moveFile(l *library.Library, p *library.Page) error {
	dir, old := l.Settings.DropDir, p.DropPath
	full := filepath.Join(dir, old)
	place := usablePlace(l, p)
	rel := filepath.Join(place, filepath.Base(old))
	save := func() error {
		p.DropPath, p.DropMove = rel, false
		return m.Update(func(l *library.Library) error {
			lp := l.Page(p.ID)
			if lp == nil {
				return library.ErrNotFound
			}
			lp.DropMove = placeOf(l, lp) != placeOf(l, p)
			if lp.DropPath = rel; rel != old {
				former(lp, old)
			}
			return nil
		})
	}
	if !there(full) { // deleted by hand
		rel = old
		return save()
	}
	if unread(full, p) {
		return nil // it is moved after the change is read
	}
	if rel == old {
		return save()
	}
	if from := filepath.Dir(old); strings.EqualFold(from, place) { // only upper and lower case differ
		a, b := strings.Split(from, string(filepath.Separator)), strings.Split(place, string(filepath.Separator))
		for i := range a {
			at := filepath.Join(append([]string{dir}, b[:i]...)...)
			if a[i] != b[i] && exists(filepath.Join(at, a[i])) && sameDir(filepath.Join(at, a[i]), filepath.Join(at, b[i])) {
				if err := os.Rename(filepath.Join(at, a[i]), filepath.Join(at, b[i])); err != nil {
					return err
				}
			}
		}
		if there(filepath.Join(dir, rel)) {
			return save()
		}
	}
	side := sidecar(full)
	for n := 2; taken(l, p.ID, rel) || side != "" && there(filepath.Join(dir, place, filepath.Base(side))); n++ {
		if side != "" { // the page names that folder, so neither can get another name
			rel = old
			return save()
		}
		rel = numbered(filepath.Join(place, filepath.Base(old)), n)
	}
	to := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if side != "" {
		if err := os.Rename(side, filepath.Join(filepath.Dir(to), filepath.Base(side))); err != nil {
			return err
		}
	}
	if err := os.Rename(full, to); err != nil {
		return err
	}
	if err := save(); err != nil {
		return err
	}
	// Leave no empty folder behind, unless it stands for a category or folder that still exists.
	kept := map[string]bool{}
	for _, c := range l.Categories {
		kept[strings.ToLower(placePath(l, c.ID, ""))] = true
	}
	for _, f := range l.Folders {
		kept[strings.ToLower(placePath(l, f.CategoryID, f.ID))] = true
	}
	for d := filepath.Dir(old); d != "." && !kept[strings.ToLower(d)]; d = filepath.Dir(d) {
		if os.Remove(filepath.Join(dir, d)) != nil {
			break
		}
	}
	return nil
}

func sameDir(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// renewFiles replaces files that PageDock wrote itself when the page shows another version now. Files that an
// agent or the person wrote are left alone. The caller holds scan.
func (m *Manager) renewFiles() {
	l := m.snapshot()
	for i := range l.Pages {
		p := &l.Pages[i]
		if !p.DropOwn || p.DropMove || p.DropPath == "" || p.DropVersion == p.Current {
			continue
		}
		if full := filepath.Join(l.Settings.DropDir, p.DropPath); there(full) && !unread(full, p) {
			if err := m.renewFile(&l, p, full); err != nil {
				log.Printf("updating %s in the Vault: %v", p.DropPath, err)
			}
		}
	}
}

func (m *Manager) renewFile(l *library.Library, p *library.Page, full string) error {
	info, err := ingest.Inspect(m.versionDir(p.ID, p.Current))
	if err != nil {
		return err
	}
	rel, hash := p.DropPath, ""
	st, err := os.Stat(full)
	if err != nil {
		return err
	}
	if st.IsDir() == single(info) { // a file becomes a folder, or the other way round
		if err := m.setAside(full, p.ID); err != nil {
			return err
		}
		fresh := *p
		fresh.DropPath, fresh.DropFormer = "", nil
		if rel, hash, _, err = m.putFile(l, &fresh); err != nil {
			return err
		}
	} else {
		from, clean, err := m.stage(l.Settings.DropDir, info, single(info))
		defer clean()
		if err != nil {
			return err
		}
		if hash, _, err = fingerprint(from); err != nil {
			return err
		}
		if st.IsDir() {
			if err := m.setAside(full, p.ID); err != nil {
				return err
			}
		}
		if err := os.Rename(from, full); err != nil {
			return err
		}
	}
	old, version := p.DropPath, p.Current
	p.DropPath = rel
	return m.Update(func(l *library.Library) error {
		lp := l.Page(p.ID)
		if lp == nil {
			return library.ErrNotFound
		}
		lp.DropPath, lp.DropHash, lp.DropVersion = rel, hash, version
		former(lp, old)
		return nil
	})
}

// writeVault writes vault.json, and the ready copies of pages that look different from their files. The caller holds scan.
func (m *Manager) writeVault() error {
	l := m.snapshot()
	dir := l.Settings.DropDir
	old := readVault(dir)
	before := map[string]vaultPage{}
	for _, p := range old.Pages {
		before[p.ID] = p
	}
	_ = os.RemoveAll(metaDir(dir, "tmp")) // only this function and others that hold scan use it
	v := vaultFile{Format: 1, Categories: append([]library.Category{}, l.Categories...), Folders: append([]library.Folder{}, l.Folders...), Pages: []vaultPage{}}
	tied := map[string]bool{}
	for i := range l.Pages {
		p := &l.Pages[i]
		if p.DropPath == "" || p.LinkPath != "" {
			continue
		}
		tied[filepath.ToSlash(p.DropPath)] = true
		e, err := m.vaultEntry(dir, p, before[p.ID])
		if err != nil {
			return err
		}
		v.Pages = append(v.Pages, e)
	}
	for _, p := range old.Pages { // pages that couldn't be read yet keep their details
		if l.Page(p.ID) == nil && !tied[p.Path] && there(filepath.Join(dir, filepath.FromSlash(p.Path))) {
			v.Pages = append(v.Pages, p)
		}
	}
	list, _ := os.ReadDir(metaDir(dir, "ready"))
	for _, d := range list {
		if !slices.ContainsFunc(v.Pages, func(p vaultPage) bool { return p.Ready && p.ID == d.Name() }) {
			_ = os.RemoveAll(metaDir(dir, "ready", d.Name()))
		}
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	file := metaDir(dir, "vault.json")
	if now, err := os.ReadFile(file); err == nil && bytes.Equal(now, data) {
		return nil
	}
	if err := os.MkdirAll(metaDir(dir), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

func (m *Manager) vaultEntry(dir string, p *library.Page, old vaultPage) (vaultPage, error) {
	e := vaultPage{
		ID: p.ID, Path: filepath.ToSlash(p.DropPath), Name: p.Name, CategoryID: p.CategoryID, FolderID: p.FolderID,
		Source: p.Source, SourceURL: p.SourceURL, Tags: append([]string{}, p.Tags...), Notes: p.Notes, Favorite: p.Favorite,
		Off: !p.Enabled, SPA: p.SPA, Browse: p.Browse, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	full, c := filepath.Join(dir, p.DropPath), p.CurrentVersion()
	if !there(full) {
		return e, nil
	}
	ready := metaDir(dir, "ready", p.ID)
	state := fmt.Sprintf("%s %d %d %d %d %d", p.DropHash, p.Current, c.UpdatedAt.UnixNano(), c.Files, c.Bytes, len(c.Externals))
	if old.State == state && old.Sum != "" && (!old.Ready || exists(ready)) || unread(full, p) {
		e.Sum, e.Ready, e.Older, e.State = old.Sum, old.Ready, old.Older, old.State
		return e, nil
	}
	sum, err := contentSum(full)
	if err != nil {
		return e, err
	}
	e.Sum, e.State, e.Older = sum, state, p.DropVersion != 0 && p.DropVersion != p.Current
	version := m.versionDir(p.ID, p.Current)
	if !exists(version) || shows(full, version, c.Entry, false) {
		return e, nil
	}
	tmp := metaDir(dir, "tmp", newID())
	defer os.RemoveAll(tmp)
	if err := copyTree(version, tmp); err != nil {
		return e, err
	}
	if err := os.MkdirAll(filepath.Dir(ready), 0o755); err != nil {
		return e, err
	}
	if err := os.RemoveAll(ready); err != nil {
		return e, err
	}
	e.Ready = true
	return e, os.Rename(tmp, ready)
}

// saved prepares an item for reading when the Vault's list knows it from another library. placed says that it
// also found where the page is filed.
func (m *Manager) saved(dir string, it dropItem, v *vaultFile, r *Publish) (placed bool, err error) {
	i := slices.IndexFunc(v.Pages, func(p vaultPage) bool { return filepath.FromSlash(p.Path) == it.rel })
	if i < 0 {
		return false, nil
	}
	e := v.Pages[i]
	m.mu.RLock()
	known := m.lib.Page(e.ID) != nil
	m.mu.RUnlock()
	if known {
		return false, nil
	}
	if r.CategoryID, r.FolderID, placed, err = m.savedPlace(v, e); err != nil {
		return false, err
	}
	r.saved, r.Name, r.Source, r.SourceURL = &e, e.Name, e.Source, e.SourceURL
	if ready := metaDir(dir, "ready", e.ID); e.Ready && exists(ready) {
		if sum, err := contentSum(filepath.Join(dir, it.rel)); err == nil && sum == e.Sum {
			r.Path = ready
		} else {
			e.Ready = false // the file was changed since
		}
	}
	return placed, nil
}

// savedPlace adds the category and folders of a saved page with their names, colors and order. ok is false when the
// list doesn't say where the page belongs.
func (m *Manager) savedPlace(v *vaultFile, e vaultPage) (categoryID, folderID string, ok bool, err error) {
	if e.CategoryID == "" {
		return "", "", true, nil
	}
	old := library.Library{Categories: v.Categories, Folders: v.Folders}
	c := old.Category(e.CategoryID)
	if c == nil {
		return "", "", false, nil
	}
	var chain []library.Folder
	for id := e.FolderID; id != ""; {
		f := old.Folder(id)
		if f == nil || len(chain) > maxDepth {
			return "", "", false, nil
		}
		chain = append(chain, *f)
		id = f.ParentID
	}
	slices.Reverse(chain)
	find := func(l *library.Library, add bool) (bool, error) {
		categoryID, folderID = "", ""
		for _, h := range l.Categories {
			if h.ID == c.ID || categoryID == "" && strings.EqualFold(h.Name, c.Name) {
				categoryID = h.ID
			}
		}
		if categoryID == "" {
			if !add {
				return false, nil
			}
			n, err := l.AddCategory(newID(), c.Name, c.Symbol, c.Color)
			if err != nil {
				return false, err
			}
			categoryID = n.ID
		}
		for _, f := range chain {
			next := ""
			for _, h := range l.Folders {
				if h.CategoryID == categoryID && h.ParentID == folderID && strings.EqualFold(h.Name, f.Name) {
					next = h.ID
				}
			}
			if next == "" {
				if !add {
					return false, nil
				}
				n, err := l.AddFolder(newID(), f.Name, categoryID, folderID)
				if err != nil {
					return false, err
				}
				next = n.ID
			}
			folderID = next
		}
		return true, nil
	}
	l := m.snapshot()
	if done, _ := find(&l, false); done {
		return categoryID, folderID, true, nil
	}
	err = m.Update(func(l *library.Library) error {
		if len(l.Categories) == 0 && len(l.Folders) == 0 { // a new library takes them all over, in the same order
			for _, c := range v.Categories {
				if pageID.MatchString(c.ID) && l.Category(c.ID) == nil {
					if _, err := l.AddCategory(c.ID, c.Name, c.Symbol, c.Color); err != nil {
						return err
					}
				}
			}
		}
		_, err := find(l, true)
		return err
	})
	return categoryID, folderID, err == nil, err
}

// apply copies what the person said about a page onto it.
func (e *vaultPage) apply(p *library.Page) {
	p.Tags, p.Notes, p.Favorite = library.CleanTags(e.Tags), e.Notes, e.Favorite
	p.Enabled, p.SPA, p.Browse = !e.Off, e.SPA, e.Browse
	if !e.CreatedAt.IsZero() {
		p.CreatedAt = e.CreatedAt
	}
}

// claim ties a page to a copy that was placed in the Vault just before PageDock was stopped.
func (m *Manager) claim(it dropItem) (bool, error) {
	l := m.snapshot()
	full := filepath.Join(l.Settings.DropDir, it.rel)
	stem := strings.TrimSuffix(filepath.Base(it.rel), ".html")
	for i := range l.Pages {
		p := &l.Pages[i]
		if p.DropPath != "" || p.LinkPath != "" {
			continue
		}
		n, ok := strings.CutPrefix(stem, p.Slug)
		ok = ok && (n == "" || regexp.MustCompile(`^-\d+$`).MatchString(n)) && filepath.Join(it.place...) == usablePlace(&l, p)
		if before, _ := earlierName(&l, p); !ok && (before == "" || strings.TrimSuffix(it.rel, filepath.Ext(it.rel)) != before && it.rel != before) {
			continue
		}
		if v := p.CurrentVersion(); shows(full, m.versionDir(p.ID, p.Current), v.Entry, true) {
			return true, m.Update(func(l *library.Library) error {
				if lp := l.Page(p.ID); lp != nil && lp.DropPath == "" {
					lp.DropPath, lp.DropHash, lp.DropVersion, lp.DropOwn, lp.DropMove = it.rel, it.hash, p.Current, true, false
					former(lp, "")
				}
				return nil
			})
		}
	}
	return false, nil
}

// returned finds the page that used to be at a path. An agent that saves there again means that page.
func (m *Manager) returned(rel string) *PageView {
	l := m.snapshot()
	for _, p := range l.Pages {
		if slices.Contains(p.DropFormer, rel) {
			return m.Page(p.ID)
		}
	}
	return nil
}

// changeVault copies the files of all pages to another folder and compares them. The old folder isn't changed.
// apply tells the library where each page's file is now. Then done or undo finishes. The caller holds scan.
func (m *Manager) changeVault(to string) (apply func(*library.Library), done, undo func(), err error) {
	l := m.snapshot()
	from := l.Settings.DropDir
	var placed []string
	type old struct{ id, at, kept string }
	var stale []old // what these pages had in that folder before
	undo = func() {
		for _, p := range placed {
			_ = os.RemoveAll(p)
		}
		for _, o := range stale {
			_ = os.Rename(o.kept, o.at)
		}
	}
	done = func() {
		for _, o := range stale {
			if err := moveAway(o.kept, filepath.Join(m.dir, "Removed", o.id+" "+newID()+" "+filepath.Base(o.at))); err != nil {
				log.Printf("setting %s aside: %v", o.at, err)
			}
		}
	}
	if inside(from, to) || inside(to, from) {
		return nil, done, undo, library.Errorf("Choose a folder that isn't inside the Vault or around it.")
	}
	if vaultGone(&l) { // nothing can be copied
		return m.findAgain(to), done, undo, nil
	}
	theirs := map[string]vaultPage{}
	for _, p := range readVault(to).Pages {
		theirs[p.ID] = p
	}
	target := clone(l)
	target.Settings.DropDir = to
	for i := range target.Pages {
		target.Pages[i].DropPath, target.Pages[i].DropFormer = "", nil
	}
	type put struct{ rel, hash string }
	now := map[string]put{}
	for i := range l.Pages {
		p, t := &l.Pages[i], &target.Pages[i]
		src := filepath.Join(from, p.DropPath)
		if p.DropPath == "" || !there(src) {
			continue
		}
		side := sidecar(src)
		rel := p.DropPath
		if e := theirs[p.ID]; e.Sum != "" && side == "" {
			// The copy of this page from before makes way if nobody has changed it since.
			was := filepath.Join(to, filepath.FromSlash(e.Path))
			now, _ := contentSum(src)
			if sum, err := contentSum(was); err == nil && sum == e.Sum && !reserved(&target, p.ID, filepath.FromSlash(e.Path)) {
				if filepath.Dir(filepath.FromSlash(e.Path)) == filepath.Dir(rel) && filepath.Ext(e.Path) == filepath.Ext(rel) {
					rel = filepath.FromSlash(e.Path)
				}
				if sum != now || rel != filepath.FromSlash(e.Path) {
					kept := metaDir(to, "tmp", newID())
					if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
						return nil, done, undo, err
					}
					if err := os.Rename(was, kept); err != nil {
						return nil, done, undo, err
					}
					stale = append(stale, old{p.ID, was, kept})
				}
			}
		}
		for n := 2; ; n++ {
			dst := filepath.Join(to, rel)
			if there(dst) && !reserved(&target, p.ID, rel) {
				a, aerr := contentSum(src)
				b, berr := contentSum(dst)
				if aerr == nil && berr == nil && a == b && (side == "" || sameTree(side, sidecar(dst))) {
					break // it is there already
				}
			}
			if !taken(&target, p.ID, rel) && (side == "" || !there(filepath.Join(filepath.Dir(dst), filepath.Base(side)))) {
				break
			}
			if side != "" {
				return nil, done, undo, library.Errorf("“%s” is in that folder already. Choose another one.", filepath.Base(rel))
			}
			rel = numbered(p.DropPath, n)
		}
		dst := filepath.Join(to, rel)
		if !there(dst) {
			pairs := [][2]string{{src, dst}}
			if side != "" {
				pairs = append([][2]string{{side, filepath.Join(filepath.Dir(dst), filepath.Base(side))}}, pairs...)
			}
			for _, c := range pairs {
				tmp := metaDir(to, "tmp", newID())
				err := copyTree(c[0], tmp)
				if err == nil && !sameTree(c[0], tmp) {
					err = errors.New("a copy differs from the original")
				}
				if err == nil {
					err = os.MkdirAll(filepath.Dir(c[1]), 0o755)
				}
				if err == nil {
					err = os.Rename(tmp, c[1])
				}
				if err != nil {
					_ = os.RemoveAll(tmp)
					return nil, done, undo, library.Errorf("The Vault couldn't be copied, so it stays where it is. %s", vaultMessage(err))
				}
				placed = append(placed, c[1])
			}
		}
		hash := "" // a change that wasn't read yet is read from the new folder
		if !unread(src, p) {
			if hash, _, err = fingerprint(dst); err != nil {
				return nil, done, undo, err
			}
		}
		t.DropPath = rel
		now[p.ID] = put{rel, hash}
	}
	return func(l *library.Library) {
		for i := range l.Pages {
			if p := &l.Pages[i]; now[p.ID].rel != "" {
				if old := p.DropPath; old != now[p.ID].rel {
					p.DropPath = now[p.ID].rel
					former(p, old)
				}
				p.DropHash = now[p.ID].hash
			}
			// Files that were in the new folder before are pages of their own, not new versions of these.
			p := &l.Pages[i]
			p.DropFormer = slices.DeleteFunc(p.DropFormer, func(f string) bool { return there(filepath.Join(to, f)) })
		}
	}, done, undo, nil
}

// untie leaves a page without a file, so that it gets a new one. Agents may still save to the path it had.
func untie(p *library.Page) {
	old := p.DropPath
	p.DropPath, p.DropHash, p.DropVersion, p.DropOwn = "", "", 0, false
	former(p, old)
}

// findAgain ties pages to their files in a Vault that the person moved in Finder. Pages that aren't there get a new file.
func (m *Manager) findAgain(to string) func(*library.Library) {
	theirs := map[string]vaultPage{}
	for _, p := range readVault(to).Pages {
		theirs[p.ID] = p
	}
	return func(l *library.Library) {
		for i := range l.Pages {
			p := &l.Pages[i]
			e, ok := theirs[p.ID]
			rel := filepath.FromSlash(e.Path)
			full := filepath.Join(to, rel)
			if p.LinkPath != "" {
				continue
			}
			hash, _, err := fingerprint(full)
			if !ok || rel == "" || err != nil || slices.ContainsFunc(l.Pages[:i], func(o library.Page) bool { return strings.EqualFold(o.DropPath, rel) }) {
				untie(p)
				continue
			}
			if hash != p.DropHash {
				// Copying changes the times of files, so their content decides. What was edited is read as a new version.
				if sum, err := contentSum(full); err != nil || sum != e.Sum || p.DropHash == "" || !strings.HasPrefix(e.State, p.DropHash+" ") {
					hash = ""
				}
			}
			old := p.DropPath
			p.DropPath, p.DropHash = rel, hash
			former(p, old)
		}
		for i := range l.Pages { // files that are there and belong to no page are pages of their own
			p := &l.Pages[i]
			p.DropFormer = slices.DeleteFunc(p.DropFormer, func(f string) bool { return there(filepath.Join(to, f)) })
		}
	}
}

// sameTree compares everything in two items, including hidden files.
func sameTree(a, b string) bool {
	count := func(root string) (n int) {
		_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				n++
			}
			return nil
		})
		return n
	}
	if count(a) != count(b) {
		return false
	}
	return filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(a, p)
		if !sameFile(p, filepath.Join(b, rel)) {
			return errors.New("different")
		}
		return nil
	}) == nil
}
