package main

// Reading caches.
//
// Two layers, both transparent to the rest of the program:
//
//  1. innerCache keeps the decompressed bytes of a package nested inside a big outer .zip, so
//     flipping through the songs of a 2 GB archive does not re-inflate the same 3 MB member.
//  2. decCache stores decrypted entries under %LOCALAPPDATA%\RBManager\dec, which is what "keep
//     the decrypted state" means here: the first read of a song pays for Blowfish, every later
//     read (this session or the next one) is a plain file read.
//
// Neither layer ever touches the package itself: the .rb keeps whatever encryption it shipped
// with, and edits are written back in that same form, so the game keeps accepting the file.

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	decCacheBudget = 512 << 20 // keep the decrypted store under half a gigabyte
	decCacheMaxEnt = 1 << 21   // entries larger than 2 MB (the bgm) live in the audio cache instead
	innerCacheMax  = 6         // packages kept decompressed in memory
)

// ---- statistics (reported once per session in the log) ----

var decStat struct {
	hits   int64
	misses int64
	writes int64
	inner  int64
}

func decStatsLine() string {
	return fmt.Sprintf("dec cache: hits=%d misses=%d writes=%d innerHits=%d",
		atomic.LoadInt64(&decStat.hits), atomic.LoadInt64(&decStat.misses),
		atomic.LoadInt64(&decStat.writes), atomic.LoadInt64(&decStat.inner))
}

func decCacheDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "RBManager", "dec")
}

// pkgStamp describes the archive as it is on disk right now, not as the index remembers it, so a
// save (ours or an outside edit) invalidates every cached entry of that package at once.
func pkgStamp(ref pkgRef) (string, bool) {
	st, err := os.Stat(ref.Path)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%s|%d|%d|%s", ref.Path, st.Size(), st.ModTime().UnixNano(), ref.Inner), true
}

func decEntryPath(stamp, name string) string {
	h := sha1.Sum([]byte(stamp + "\x00" + name))
	return filepath.Join(decCacheDir(), hex.EncodeToString(h[:])+".bin")
}

// cacheable says which entries are worth keeping on disk. Audio is skipped on purpose: it has its
// own extracted-file cache, and it is by far the largest thing in a package.
func cacheable(name string) bool {
	switch name {
	case "bgm", "pre":
		return false
	}
	return true
}

func decCacheGet(ref pkgRef, name string) ([]byte, bool) {
	if !cacheable(name) {
		return nil, false
	}
	stamp, ok := pkgStamp(ref)
	if !ok {
		return nil, false
	}
	p := decEntryPath(stamp, name)
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		atomic.AddInt64(&decStat.misses, 1)
		return nil, false
	}
	// Touch the file so the size trimmer sees it as recently used.
	now := time.Now()
	_ = os.Chtimes(p, now, now)
	atomic.AddInt64(&decStat.hits, 1)
	return data, true
}

func decCachePut(ref pkgRef, name string, data []byte) {
	if !cacheable(name) || len(data) == 0 || len(data) > decCacheMaxEnt {
		return
	}
	enqueueDecWrite(ref, name, data)
}

// Writes are queued: a song must appear as soon as its bytes are decrypted, not after the cache
// has been flushed to disk.
type decWrite struct {
	ref  pkgRef
	name string
	data []byte
}

var (
	decWriteCh   = make(chan decWrite, 256)
	decWriteOnce sync.Once
)

func enqueueDecWrite(ref pkgRef, name string, data []byte) {
	decWriteOnce.Do(func() { go decWriteLoop() })
	select {
	case decWriteCh <- decWrite{ref: ref, name: name, data: data}:
	default: // a full queue only means this entry stays uncached
	}
}

func decWriteLoop() {
	for w := range decWriteCh {
		writeDecEntry(w.ref, w.name, w.data)
	}
}

func writeDecEntry(ref pkgRef, name string, data []byte) {
	stamp, ok := pkgStamp(ref)
	if !ok {
		return
	}
	dir := decCacheDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	p := decEntryPath(stamp, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return
	}
	n := atomic.AddInt64(&decStat.writes, 1)
	if n%64 == 0 {
		go trimDecCache()
	}
}

// trimDecCache drops the least recently used files until the store is back under 3/4 of its budget.
func trimDecCache() {
	dir := decCacheDir()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path string
		size int64
		at   time.Time
	}
	items := make([]item, 0, len(ents))
	var total int64
	for _, d := range ents {
		if d.IsDir() {
			continue
		}
		st, err := d.Info()
		if err != nil {
			continue
		}
		items = append(items, item{filepath.Join(dir, d.Name()), st.Size(), st.ModTime()})
		total += st.Size()
	}
	if total <= decCacheBudget {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	target := int64(decCacheBudget * 3 / 4)
	for _, it := range items {
		if total <= target {
			break
		}
		if err := os.Remove(it.path); err == nil {
			total -= it.size
		}
	}
}

// ---- decompressed inner packages ----

type innerItem struct {
	data []byte
	at   int64
}

var (
	innerMu    sync.Mutex
	innerStore = map[string]*innerItem{}
	innerClock int64
)

func innerGet(key string) ([]byte, bool) {
	innerMu.Lock()
	defer innerMu.Unlock()
	it, ok := innerStore[key]
	if !ok {
		return nil, false
	}
	innerClock++
	it.at = innerClock
	atomic.AddInt64(&decStat.inner, 1)
	return it.data, true
}

func innerPut(key string, data []byte) {
	innerMu.Lock()
	defer innerMu.Unlock()
	innerClock++
	innerStore[key] = &innerItem{data: data, at: innerClock}
	if len(innerStore) <= innerCacheMax {
		return
	}
	var oldest string
	var oldestAt int64 = 1 << 62
	for k, v := range innerStore {
		if v.at < oldestAt {
			oldest, oldestAt = k, v.at
		}
	}
	delete(innerStore, oldest)
}

// ---- encryption labels for the UI ----

// encLabel names the state a package is read in: plaintext, or which passphrase it needs.
func encLabel(keyIdx int) string {
	switch {
	case keyIdx < 0:
		return "明文"
	case keyIdx == 0:
		return "加密 · iOS 口令"
	case keyIdx == 1:
		return "加密 · plus 口令"
	default:
		return "加密"
	}
}
