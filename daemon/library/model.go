// Package library holds PageDock's data model and the rules for organising it.
// It knows nothing about HTTP or Caddy.
package library

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// InboxSlug is the URL segment for pages that are not in a category yet.
const InboxSlug = "inbox"

// reserved category slugs are used by PageDock's own routes.
var reserved = []string{InboxSlug, "p"}

type Settings struct {
	Port    int  `json:"port"`
	LAN     bool `json:"lan"`
	Hosting bool `json:"hosting"`
	// Offline saves CDN scripts, styles, fonts and images next to an imported page.
	Offline bool `json:"offline"`
	// DropDir is the folder that agents write pages into.
	DropDir string `json:"dropDir"`
	// KeepVersions is how many versions each page keeps; 0 keeps all.
	KeepVersions int `json:"keepVersions"`
}

type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Symbol string `json:"symbol"`
	// Emoji is shown instead of Symbol; empty shows the symbol. Versions up to 0.0.8 ignore it and show the symbol.
	Emoji string `json:"emoji"`
	Color string `json:"color"`
}

type Folder struct {
	ID         string `json:"id"`
	CategoryID string `json:"categoryId"`
	ParentID   string `json:"parentId"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
}

// Need is one reason why a page isn't fully offline.
type Need struct {
	Kind  string   `json:"kind"`  // "files", "data", "embed", "claude" for parts that only work on claude.ai, or "claude-data" for content kept there
	Hosts []string `json:"hosts"` // the sites involved, when they are known
}

type Version struct {
	Number    int       `json:"number"`
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt is later than CreatedAt when quick saves were merged into this version.
	UpdatedAt time.Time `json:"updatedAt"`
	Entry     string    `json:"entry"`
	Files     int       `json:"files"`
	Bytes     int64     `json:"bytes"`
	Source    string    `json:"source"`
	// Externals are addresses the page still loads from the internet.
	Externals []string `json:"externals"`
	// Loads is what browsers reported that the page asked the internet for while it ran.
	Loads []Need `json:"loads,omitempty"`
	// Dropped says that the version was read from the drop folder.
	Dropped bool `json:"dropped,omitempty"`
}

type Page struct {
	ID         string   `json:"id"`
	CategoryID string   `json:"categoryId"` // empty means Inbox
	FolderID   string   `json:"folderId"`
	Name       string   `json:"name"`
	Slug       string   `json:"slug"`
	Source     string   `json:"source"`
	SourceURL  string   `json:"sourceUrl"`
	Tags       []string `json:"tags"`
	Notes      string   `json:"notes"`
	Favorite   bool     `json:"favorite"`
	Enabled    bool     `json:"enabled"`
	// LinkPath is set when the page is served in place instead of copied in.
	LinkPath string `json:"linkPath"`
	// LinkStamp tells whether the linked folder changed since it was last looked at.
	LinkStamp string `json:"linkStamp,omitempty"`
	SPA       bool   `json:"spa"`
	Browse    bool   `json:"browse"`
	// Port is a port that only this page uses, for other devices on the network and for browsers that
	// can't open the page's name on the shared port. It is 0 until one is needed.
	Port int `json:"port"`
	// OldPort is where the page was before it had a name on the shared port. Links and saved data
	// may still point there.
	OldPort  int       `json:"oldPort,omitempty"`
	Current  int       `json:"current"`
	Versions []Version `json:"versions"`

	// DropPath ties the page to an item in the drop folder, relative to it; DropHash is what was last read.
	DropPath string `json:"dropPath"`
	DropHash string `json:"dropHash"`
	// DropVersion is the version that holds what is in the drop folder, or 0 when that isn't known.
	DropVersion int `json:"dropVersion,omitempty"`
	// DropOwn says that PageDock wrote that item itself, so it may replace it with a newer version.
	DropOwn bool `json:"dropOwn,omitempty"`
	// DropMove says that the item must still be moved to where the page was filed.
	DropMove bool `json:"dropMove,omitempty"`
	// DropFormer lists where the item was before it was moved. Agents may still write there.
	DropFormer []string `json:"dropFormer,omitempty"`

	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	LastOpenedAt *time.Time `json:"lastOpenedAt"`
	Views        int        `json:"views"`
}

// CurrentVersion returns the version being served.
func (p *Page) CurrentVersion() Version {
	for _, v := range p.Versions {
		if v.Number == p.Current {
			return v
		}
	}
	return Version{}
}

// FormerPort is a shared port that is no longer used.
type FormerPort struct {
	Port int       `json:"port"`
	Left time.Time `json:"left"`
}

// FormerPlace is where a category or folder was in the Vault before it was renamed or moved.
type FormerPlace struct {
	Path string `json:"path"`
	ID   string `json:"id"` // of the category or folder
}

type Library struct {
	// Format is 1 when pages have names on the shared port. Before that each had only a port.
	Format int `json:"format,omitempty"`
	// LastPort is the shared port that was really used last, which differs from the one in Settings
	// while another app holds that.
	LastPort int `json:"lastPort,omitempty"`
	// FormerPorts were used before it. Browsers may keep data of the pages there.
	FormerPorts []FormerPort `json:"formerPorts,omitempty"`
	// Secret signs the cookies that remember which saved data was copied.
	Secret string `json:"secret,omitempty"`

	Settings   Settings   `json:"settings"`
	Categories []Category `json:"categories"`
	Folders    []Folder   `json:"folders"`
	Pages      []Page     `json:"pages"`

	// FormerPlaces are old paths of categories and folders in the Vault. Agents may still write there.
	FormerPlaces []FormerPlace `json:"formerPlaces,omitempty"`

	// Vault is 1 once every page was put in the Vault, which is the drop folder. Before that some were only in the library.
	Vault int `json:"vault,omitempty"`
	// VaultNews says that this happened to an older library, and that the person hasn't been told yet.
	VaultNews bool `json:"vaultNews,omitempty"`
}

// Error is a mistake in the request, safe to show to the person.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func Errorf(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

// ErrNotFound means an id does not exist.
var ErrNotFound = errors.New("not found")

func (l *Library) Category(id string) *Category {
	for i := range l.Categories {
		if l.Categories[i].ID == id {
			return &l.Categories[i]
		}
	}
	return nil
}

func (l *Library) Folder(id string) *Folder {
	for i := range l.Folders {
		if l.Folders[i].ID == id {
			return &l.Folders[i]
		}
	}
	return nil
}

func (l *Library) Page(id string) *Page {
	for i := range l.Pages {
		if l.Pages[i].ID == id {
			return &l.Pages[i]
		}
	}
	return nil
}

// Slugify keeps letters and digits of any script, so Chinese names stay readable in URLs.
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			if b.Len() > 80 {
				break
			}
			continue
		}
		dash = true
	}
	if b.Len() == 0 {
		return "page"
	}
	return b.String()
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", Errorf("Enter a name.")
	}
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	return name, nil
}

func unique(name string, taken func(string) bool) string {
	base := Slugify(name)
	slug := base
	for n := 2; taken(slug); n++ {
		slug = fmt.Sprintf("%s-%d", base, n)
	}
	return slug
}

func (l *Library) categorySlug(name, self string) string {
	return unique(name, func(s string) bool {
		return slices.Contains(reserved, s) || slices.ContainsFunc(l.Categories, func(c Category) bool { return c.ID != self && c.Slug == s })
	})
}

// childSlug is unique among the folders and pages that share a container.
func (l *Library) childSlug(name, self, categoryID, folderID string) string {
	return unique(name, func(s string) bool {
		for _, f := range l.Folders {
			if f.ID != self && f.CategoryID == categoryID && f.ParentID == folderID && f.Slug == s {
				return true
			}
		}
		for _, p := range l.Pages {
			if p.ID != self && p.CategoryID == categoryID && p.FolderID == folderID && p.Slug == s {
				return true
			}
		}
		return false
	})
}

func (l *Library) AddCategory(id, name, symbol, color string) (*Category, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	if symbol == "" {
		symbol = "folder.fill"
	}
	if color == "" {
		color = []string{"blue", "orange", "green", "purple", "pink", "teal", "indigo", "red"}[len(l.Categories)%8]
	}
	l.Categories = append(l.Categories, Category{ID: id, Name: name, Slug: l.categorySlug(name, id), Symbol: symbol, Color: color})
	return &l.Categories[len(l.Categories)-1], nil
}

// SetSymbol shows a symbol, and no emoji any more.
func (c *Category) SetSymbol(name string) { c.Symbol, c.Emoji = name, "" }

// SetEmoji shows an emoji in place of the symbol. An empty one brings the symbol back. It keeps text out, and leaves it to
// the app to tell one emoji from two, which takes Unicode's tables.
func (c *Category) SetEmoji(emoji string) error {
	text := func(r rune) bool {
		return r != 'ℹ' && (unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsControl(r))
	}
	picture := func(r rune) bool { return r >= '‼' } // the first one; what comes before is punctuation, and the digits of keycaps
	if emoji != "" && (len([]rune(emoji)) > 12 || strings.ContainsFunc(emoji, text) || !strings.ContainsFunc(emoji, picture)) {
		return Errorf("Choose one emoji.")
	}
	c.Emoji = emoji
	return nil
}

func (l *Library) RenameCategory(id, name string) error {
	c := l.Category(id)
	if c == nil {
		return ErrNotFound
	}
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	c.Name, c.Slug = name, l.categorySlug(name, id)
	return nil
}

func (l *Library) MoveCategory(id string, to int) error {
	i := slices.IndexFunc(l.Categories, func(c Category) bool { return c.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	c := l.Categories[i]
	l.Categories = slices.Delete(l.Categories, i, i+1)
	l.Categories = slices.Insert(l.Categories, min(max(to, 0), len(l.Categories)), c)
	return nil
}

// checkPlace verifies that a category and folder exist and belong together.
func (l *Library) checkPlace(categoryID, folderID string) error {
	if categoryID != "" && l.Category(categoryID) == nil {
		return ErrNotFound
	}
	if folderID != "" {
		f := l.Folder(folderID)
		if f == nil {
			return ErrNotFound
		}
		if f.CategoryID != categoryID {
			return Errorf("That folder is in a different category.")
		}
	}
	return nil
}

func (l *Library) AddFolder(id, name, categoryID, parentID string) (*Folder, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	if categoryID == "" {
		return nil, Errorf("Choose a category for the folder.")
	}
	if err := l.checkPlace(categoryID, parentID); err != nil {
		return nil, err
	}
	l.Folders = append(l.Folders, Folder{ID: id, CategoryID: categoryID, ParentID: parentID, Name: name, Slug: l.childSlug(name, id, categoryID, parentID)})
	return &l.Folders[len(l.Folders)-1], nil
}

// Subtree returns the folder's id and the ids of every folder inside it.
func (l *Library) Subtree(id string) []string {
	ids := []string{id}
	for i := 0; i < len(ids); i++ {
		for _, f := range l.Folders {
			if f.ParentID == ids[i] {
				ids = append(ids, f.ID)
			}
		}
	}
	return ids
}

// UpdateFolder renames and moves a folder, taking its contents along.
func (l *Library) UpdateFolder(id, name, categoryID, parentID string) error {
	f := l.Folder(id)
	if f == nil {
		return ErrNotFound
	}
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if categoryID == "" {
		return Errorf("Choose a category for the folder.")
	}
	if err := l.checkPlace(categoryID, parentID); err != nil {
		return err
	}
	sub := l.Subtree(id)
	if slices.Contains(sub, parentID) {
		return Errorf("A folder can't go inside itself.")
	}
	slug := l.childSlug(name, id, categoryID, parentID)
	f.Name, f.ParentID, f.Slug = name, parentID, slug
	for i := range l.Folders {
		if slices.Contains(sub, l.Folders[i].ID) {
			l.Folders[i].CategoryID = categoryID
		}
	}
	for i := range l.Pages {
		if slices.Contains(sub, l.Pages[i].FolderID) {
			l.Pages[i].CategoryID = categoryID
		}
	}
	return nil
}

// PlacePage names and files a page, recomputing its slug.
func (l *Library) PlacePage(p *Page, name, categoryID, folderID string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if err := l.checkPlace(categoryID, folderID); err != nil {
		return err
	}
	if p.Slug != "" && p.Name == name && p.CategoryID == categoryID && p.FolderID == folderID {
		return nil
	}
	p.Slug = l.childSlug(name, p.ID, categoryID, folderID)
	p.Name, p.CategoryID, p.FolderID = name, categoryID, folderID
	return nil
}

// DeletePage, DeleteFolder and DeleteCategory return the ids of the removed pages.
func (l *Library) DeletePage(id string) ([]string, error) {
	if l.Page(id) == nil {
		return nil, ErrNotFound
	}
	return l.dropPages(func(p Page) bool { return p.ID == id }), nil
}

func (l *Library) DeleteFolder(id string) ([]string, error) {
	if l.Folder(id) == nil {
		return nil, ErrNotFound
	}
	sub := l.Subtree(id)
	l.Folders = slices.DeleteFunc(l.Folders, func(f Folder) bool { return slices.Contains(sub, f.ID) })
	return l.dropPages(func(p Page) bool { return slices.Contains(sub, p.FolderID) }), nil
}

func (l *Library) DeleteCategory(id string) ([]string, error) {
	if l.Category(id) == nil {
		return nil, ErrNotFound
	}
	l.Categories = slices.DeleteFunc(l.Categories, func(c Category) bool { return c.ID == id })
	l.Folders = slices.DeleteFunc(l.Folders, func(f Folder) bool { return f.CategoryID == id })
	return l.dropPages(func(p Page) bool { return p.CategoryID == id }), nil
}

func (l *Library) dropPages(match func(Page) bool) []string {
	var ids []string
	l.Pages = slices.DeleteFunc(l.Pages, func(p Page) bool {
		if match(p) {
			ids = append(ids, p.ID)
			return true
		}
		return false
	})
	return ids
}

// FolderPath returns the decoded URL path of a folder or category, without a trailing slash.
func (l *Library) FolderPath(categoryID, folderID string) string {
	var parts []string
	for id := folderID; id != ""; {
		f := l.Folder(id)
		if f == nil {
			break
		}
		parts = append(parts, f.Slug)
		id = f.ParentID
	}
	if c := l.Category(categoryID); c != nil {
		parts = append(parts, c.Slug)
	} else {
		parts = append(parts, InboxSlug)
	}
	slices.Reverse(parts)
	return "/" + strings.Join(parts, "/")
}

// PagePath returns the decoded URL path of a page, without a trailing slash.
func (l *Library) PagePath(p *Page) string {
	return l.FolderPath(p.CategoryID, p.FolderID) + "/" + p.Slug
}

// CleanTags trims, de-duplicates and drops empty tags.
func CleanTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		t = strings.TrimLeft(strings.TrimSpace(t), "#")
		if t != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, t) }) {
			out = append(out, t)
		}
	}
	return out
}

var sources = []struct{ id, match string }{
	{"claude", "claude"}, {"claude", "anthropic"}, {"chatgpt", "chatgpt"}, {"chatgpt", "openai"}, {"chatgpt", "codex"},
	{"gemini", "gemini"}, {"gemini", "aistudio.google"}, {"gemini", "antigravity"}, {"deepseek", "deepseek"}, {"kimi", "kimi"}, {"kimi", "moonshot"},
	{"qwen", "qwen"}, {"qwen", "tongyi"}, {"doubao", "doubao"}, {"grok", "grok"}, {"grok", "x.ai"}, {"cursor", "cursor"},
	{"v0", "v0.dev"}, {"v0", "v0.app"}, {"lovable", "lovable"}, {"copilot", "copilot"}, {"perplexity", "perplexity"}, {"manus", "manus"},
}

// SourceFrom maps a URL or an AI client's name to a known source, or "" when unknown.
func SourceFrom(s string) string {
	s = strings.ToLower(s)
	for _, k := range sources {
		if strings.Contains(s, k.match) {
			return k.id
		}
	}
	return ""
}
