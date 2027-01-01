// Package claudecache finds artifacts that the Claude desktop app keeps in its web cache.
// The format is Chromium's "simple cache". It is not documented for other programs, so
// anything unexpected is skipped and counted instead of failing.
package claudecache

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"math/big"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Dirs are the cache folders, relative to the home folder: the app's own, and its built-in browser's.
var Dirs = []string{
	"Library/Application Support/Claude/Cache.noindex/Cache_Data",
	"Library/Application Support/Claude/Partitions/launch-preview-cowork-shared/Cache.noindex/Cache_Data",
}

const (
	headerSize   = 24
	eofSize      = 24
	initialMagic = 0xfcfb6d1ba7725c30
	finalMagic   = 0xf4fa6f45970d41d8
	hasCRC       = 1
	hasKeyHash   = 2
	maxKey       = 4 << 10
	maxFile      = 64 << 20
)

// Artifact is the newest cached version of one artifact, or of one board of a design.
type Artifact struct {
	ID      string
	Board   string // the board's name in a design, empty for a page
	Updated time.Time
	// Files maps a path such as index.html to the cache file that holds it.
	Files map[string]string

	version string
	canvas  string // the cache file with the design's and its boards' titles, if there is one
	file    string // the board's file name in the design
}

// Title is the title of a design's board, such as "Shop · Checkout". It is empty for a page.
func (a Artifact) Title() string {
	if a.Board == "" || a.canvas == "" {
		return a.Board
	}
	var canvas struct {
		Title  string `json:"title"`
		Boards map[string]struct {
			Title string `json:"title"`
		} `json:"boards"`
	}
	data, err := Read(a.canvas)
	if err != nil || json.Unmarshal(data, &canvas) != nil {
		return a.Board
	}
	board := cmp.Or(strings.TrimSpace(canvas.Boards[a.file].Title), a.Board)
	if design := strings.TrimSpace(canvas.Title); design != "" && design != board {
		return design + " · " + board
	}
	return board
}

var (
	entryName = regexp.MustCompile(`^[0-9a-f]{16}_0$`)
	// Keys can start with the sites that the cache is split by, so only the end is matched.
	pageKey = regexp.MustCompile(`(?:^|\s)https://([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\.frame\.claudeusercontent\.com/(?:_f/([^/?#\s]+)/([^?#\s]+)|(_blob/[A-Za-z0-9_-]+))$`)
	seconds = regexp.MustCompile(`^\d{10}`)
)

// Address is the artifact's page on claude.ai.
func (a Artifact) Address() string {
	s := "https://claude.ai/artifact/" + short(a.ID)
	if a.Board != "" {
		s += "#" + url.PathEscape(a.Board)
	}
	return s
}

// short writes an id the way claude.ai does: in base 58, 22 characters long.
func short(id string) string {
	const digits = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil {
		return id
	}
	n, base, rest := new(big.Int).SetBytes(raw), big.NewInt(58), new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, base, rest)
		out = append(out, digits[rest.Int64()])
	}
	for len(out) < 22 {
		out = append(out, digits[0])
	}
	slices.Reverse(out)
	return string(out)
}

// entry is what the key of one cache file says. Only entries that belong to an artifact are kept.
type entry struct {
	id, version, name string // name is empty when the file doesn't belong to an artifact
	blob              bool
	file              string
}

// stamp tells whether a cache file is still the one that was checked before.
type stamp struct {
	size int64
	mod  int64
}

// Scanner looks for artifacts. It remembers which files it has checked, by their cache name,
// size and date, so that looking again is quick. It keeps nothing about files that aren't artifacts.
type Scanner struct {
	mu      sync.Mutex
	checked map[string]stamp
	found   map[string]entry
}

// Progress is how far a scan is.
type Progress struct {
	Checked, Total int
	Artifacts      []Artifact // found so far, newest first
}

// readers is how many files are read at the same time.
const readers = 8

// Scan goes through the cache folders and calls report now and then, and once at the end.
// It stops when ctx ends. Folders that don't exist are left out; if all are missing, or none
// could be read, it returns an error.
func (s *Scanner) Scan(ctx context.Context, dirs []string, report func(Progress)) error {
	var files []string
	var problem error
	seen := false
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err == nil {
			var names []string
			names, err = f.Readdirnames(-1)
			_ = f.Close()
			for _, n := range names {
				if entryName.MatchString(n) {
					files = append(files, filepath.Join(dir, n))
				}
			}
		}
		if err == nil {
			seen = true
		} else if problem == nil || errors.Is(problem, fs.ErrNotExist) {
			problem = err
		}
	}
	if !seen {
		return problem
	}
	s.mu.Lock()
	if s.checked == nil {
		s.checked, s.found = map[string]stamp{}, map[string]entry{}
	}
	before, known := s.checked, s.found
	s.mu.Unlock()

	var done atomic.Int64
	var denied atomic.Bool
	stamps, entries := make([]stamp, len(files)), make([]entry, len(files)) // one slot for each file, so no locks
	ready := make([]atomic.Bool, len(files))
	finish := func(i int) { ready[i].Store(true); done.Add(1) }
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		// Files that were checked before need no reading.
		todo := make([]bool, len(files))
		parallel(ctx, len(files), func(i int, _ []byte) {
			stamps[i] = look(files[i])
			if old, ok := before[files[i]]; ok && old == stamps[i] {
				entries[i] = known[files[i]]
			} else if stamps[i].mod != 0 {
				todo[i] = true
				return
			}
			finish(i)
		})
		// The newest come first, because that is where artifacts are most likely.
		var order []int
		for i, t := range todo {
			if t {
				order = append(order, i)
			}
		}
		slices.SortFunc(order, func(a, b int) int { return cmp.Compare(stamps[b].mod, stamps[a].mod) })
		parallel(ctx, len(order), func(n int, buf []byte) {
			i := order[n]
			key, err := readKey(files[i], buf)
			if errors.Is(err, fs.ErrPermission) {
				denied.Store(true)
				stamps[i] = stamp{} // worth another try next time
			} else if err == nil {
				entries[i] = parse(key, files[i])
			}
			finish(i)
		})
	}()
	list := func() []Artifact {
		var all []entry
		for i := range files {
			if ready[i].Load() && entries[i].name != "" {
				all = append(all, entries[i])
			}
		}
		return group(all)
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for running := true; running; {
		select {
		case <-finished:
			running = false
		case <-tick.C:
			report(Progress{Checked: int(done.Load()), Total: len(files), Artifacts: list()})
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	checked, found := make(map[string]stamp, len(files)), map[string]entry{}
	for i, f := range files {
		if stamps[i].mod != 0 {
			checked[f] = stamps[i]
		}
		if entries[i].name != "" {
			found[f] = entries[i]
		}
	}
	s.mu.Lock()
	s.checked, s.found = checked, found
	s.mu.Unlock()
	out := list()
	if len(out) == 0 && denied.Load() {
		return fs.ErrPermission
	}
	report(Progress{Checked: len(files), Total: len(files), Artifacts: out})
	return nil
}

// parallel calls work for 0 to n-1, several at a time, until ctx ends.
func parallel(ctx context.Context, n int, work func(i int, buf []byte)) {
	var next atomic.Int64
	var all sync.WaitGroup
	for range readers {
		all.Go(func() {
			buf := make([]byte, 1024)
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				work(i, buf)
			}
		})
	}
	all.Wait()
}

// look returns a file's size and date, or nothing if it isn't there any more.
func look(file string) stamp {
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() {
		return stamp{}
	}
	return stamp{st.Size(), st.ModTime().UnixNano()}
}

func parse(key, file string) entry {
	m := pageKey.FindStringSubmatch(key)
	if m == nil {
		return entry{}
	}
	if m[4] != "" {
		return entry{id: m[1], name: m[4], blob: true, file: file}
	}
	name, err := url.PathUnescape(m[3])
	if err != nil || !filepath.IsLocal(name) || path.Clean(name) != name {
		return entry{}
	}
	return entry{id: m[1], version: m[2], name: name, file: file}
}

// group puts the files of each artifact's newest version together.
func group(all []entry) []Artifact {
	found := map[string]Artifact{}
	blobs := map[string]map[string]string{} // uploads belong to every version
	for _, e := range all {
		if e.blob {
			if blobs[e.id] == nil {
				blobs[e.id] = map[string]string{}
			}
			blobs[e.id][e.name] = e.file
			continue
		}
		a := Artifact{ID: e.id, version: e.version, Files: map[string]string{}}
		if s := seconds.FindString(e.version); s != "" {
			n, _ := strconv.ParseInt(s, 10, 64)
			a.Updated = time.Unix(n, 0).UTC()
		}
		old, ok := found[a.ID]
		if ok && old.version != a.version && !a.Updated.After(old.Updated) {
			continue
		}
		if ok && old.version == a.version {
			a = old
		}
		a.Files[e.name] = e.file
		found[a.ID] = a
	}
	out := []Artifact{}
	for _, a := range found {
		for _, b := range a.split() {
			maps.Copy(b.Files, blobs[a.ID])
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b Artifact) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return strings.Compare(a.Address(), b.Address())
	})
	return out
}

// Stamp changes when the artifact does, or when more of its files are found.
func (a Artifact) Stamp() string {
	return a.Address() + " " + a.version + " " + strconv.Itoa(len(a.Files))
}

const (
	boardEnd = ".dc.html"
	runtime  = "artifact-type/dc-runtime.js" // what a design's boards load as support.js
)

// split returns the artifact itself if it is a page, or one page for each board of a design.
func (a Artifact) split() []Artifact {
	if a.Files["index.html"] != "" {
		return []Artifact{a}
	}
	var out []Artifact
	for name, file := range a.Files {
		board, ok := strings.CutSuffix(name, boardEnd)
		if !ok || !strings.HasPrefix(name, "project/") {
			continue
		}
		b := Artifact{ID: a.ID, Board: path.Base(board), Updated: a.Updated, version: a.version, Files: map[string]string{"index.html": file},
			canvas: a.Files["project/canvas.json"], file: strings.TrimPrefix(name, "project/")}
		for other, f := range a.Files {
			if rel, ok := strings.CutPrefix(other, path.Dir(name)+"/"); ok && !strings.HasSuffix(other, boardEnd) && rel != "index.html" {
				b.Files[rel] = f
			}
		}
		if f := a.Files[runtime]; f != "" {
			b.Files["support.js"] = f
		}
		out = append(out, b)
	}
	return out
}

// readKey reads only the header and the key, normally with a single read into buf.
func readKey(file string, buf []byte) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	return keyFrom(io.MultiReader(bytes.NewReader(buf[:n]), f))
}

func keyFrom(r io.Reader) (string, error) {
	head := make([]byte, headerSize)
	if _, err := io.ReadFull(r, head); err != nil {
		return "", err
	}
	n := binary.LittleEndian.Uint32(head[12:])
	if binary.LittleEndian.Uint64(head) != initialMagic || n > maxKey {
		return "", errFormat
	}
	key := make([]byte, n)
	_, err := io.ReadFull(r, key)
	return string(key), err
}

var errFormat = errors.New("the cache entry has an unknown format")

// trailer reads the record that ends a stream.
func trailer(b []byte) (flags, crc, size uint32, err error) {
	if len(b) < eofSize || binary.LittleEndian.Uint64(b) != finalMagic {
		return 0, 0, 0, errFormat
	}
	return binary.LittleEndian.Uint32(b[8:]), binary.LittleEndian.Uint32(b[12:]), binary.LittleEndian.Uint32(b[16:]), nil
}

// Read returns the decoded body of one cache file, after checking it.
// The file holds: header, key, body, trailer, response headers, [hash of the key], trailer.
func Read(file string) ([]byte, error) {
	if st, err := os.Stat(file); err != nil {
		return nil, err
	} else if st.Size() > maxFile {
		return nil, errFormat
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	key, err := keyFrom(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rest := data[headerSize+len(key):]
	if len(rest) < 2*eofSize {
		return nil, errFormat
	}
	flags, _, size, err := trailer(rest[len(rest)-eofSize:])
	if err != nil {
		return nil, err
	}
	end := len(rest) - eofSize - int(size)
	if flags&hasKeyHash != 0 {
		end -= 32
	}
	if int64(size) > int64(len(rest)) || end < eofSize {
		return nil, errFormat
	}
	headers := rest[end : end+int(size)]
	body := rest[:end-eofSize]
	flags, crc, _, err := trailer(rest[end-eofSize:])
	if err != nil {
		return nil, err
	}
	if flags&hasCRC != 0 && crc32.ChecksumIEEE(body) != crc {
		return nil, errors.New("the cache entry is damaged")
	}
	if !bytes.Contains(headers, []byte("HTTP/1.1 200")) && !bytes.Contains(headers, []byte("HTTP/1.0 200")) {
		return nil, errFormat
	}
	return decode(body, headers)
}

func decode(body, headers []byte) ([]byte, error) {
	var r io.Reader
	switch {
	case bytes.HasPrefix(body, []byte{0x1f, 0x8b}):
		z, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r = z
	case bytes.HasPrefix(body, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		z, err := zstd.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	case bytes.Contains(bytes.ReplaceAll(bytes.ToLower(headers), []byte(" "), nil), []byte("content-encoding:br")):
		return nil, errFormat
	default:
		return body, nil
	}
	out, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err == nil && len(out) > maxFile {
		err = errFormat
	}
	return out, err
}
