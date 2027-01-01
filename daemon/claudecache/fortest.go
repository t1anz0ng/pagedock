package claudecache

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
)

// WriteForTest adds a made-up entry to a cache folder, in the layout that the Claude app uses.
func WriteForTest(dir, key, body string) (string, error) {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	var b bytes.Buffer
	put := func(v ...any) {
		for _, x := range v {
			_ = binary.Write(&b, binary.LittleEndian, x)
		}
	}
	headers := []byte("\x00\x00HTTP/1.1 200\x00content-type:text/plain\x00content-encoding:gzip\x00\x00")
	hash := sha256.Sum256([]byte(key))
	put(uint64(initialMagic), uint32(5), uint32(len(key)), uint32(0), uint32(0), []byte(key), z.Bytes())
	put(uint64(finalMagic), uint32(hasCRC), crc32.ChecksumIEEE(z.Bytes()), uint32(0), uint32(0), headers, hash[:])
	put(uint64(finalMagic), uint32(hasCRC|hasKeyHash), crc32.ChecksumIEEE(headers), uint32(len(headers)), uint32(0))
	name := sha1.Sum([]byte(key))
	file := filepath.Join(dir, fmt.Sprintf("%016x_0", binary.LittleEndian.Uint64(name[:])))
	return file, os.WriteFile(file, b.Bytes(), 0o600)
}
