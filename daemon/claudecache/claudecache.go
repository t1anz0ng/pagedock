// Package claudecache finds artifacts that the Claude desktop app keeps in its web cache.
// The format is Chromium's "simple cache". It is not documented for other programs, so
// anything unexpected is skipped and counted instead of failing.
package claudecache

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"io"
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

// Find lists the artifacts in a cache folder, newest first. It reads the key of every entry,
// and nothing else of entries that aren't artifacts.
func Find(dir string) ([]Artifact, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	found := map[string]Artifact{}
	blobs := map[string]map[string]string{} // uploads belong to every version
	var denied error
	for _, e := range list {
		if !entryName.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		file := filepath.Join(dir, e.Name())
		key, err := readKey(file)
		if errors.Is(err, os.ErrPermission) {
			denied = err
		}
		m := pageKey.FindStringSubmatch(key)
		if err != nil || m == nil {
			continue
		}
		if m[4] != "" {
			if blobs[m[1]] == nil {
				blobs[m[1]] = map[string]string{}
			}
			blobs[m[1]][m[4]] = file
			continue
		}
		name, err := url.PathUnescape(m[3])
		if err != nil || !filepath.IsLocal(name) || path.Clean(name) != name {
			continue
		}
		a := Artifact{ID: m[1], version: m[2], Files: map[string]string{}}
		if s := seconds.FindString(m[2]); s != "" {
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
		a.Files[name] = file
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
	if len(out) == 0 && denied != nil {
		return nil, denied
	}
	return out, nil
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
		b := Artifact{ID: a.ID, Board: path.Base(board), Updated: a.Updated, version: a.version, Files: map[string]string{"index.html": file}}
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

func readKey(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return keyFrom(f)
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
