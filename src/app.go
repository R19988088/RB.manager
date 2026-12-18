package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

type Song struct {
	Key         string `json:"key"`
	Path        string `json:"path"`
	Inner       string `json:"inner"`
	Remote      string `json:"remote,omitempty"`
	Phone       bool   `json:"phone,omitempty"`
	UI          bool   `json:"ui,omitempty"`
	DirPack     bool   `json:"dirPack,omitempty"`
	PackGroup   string `json:"packGroup,omitempty"`
	FileName    string `json:"fileName"`
	Pack        string `json:"pack"`
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Kana        string `json:"kana"`
	Roman       string `json:"roman"`
	Artist      string `json:"artist"`
	ArtistKana  string `json:"artistKana"`
	ArtistRoman string `json:"artistRoman"`
	BPM         int    `json:"bpm"`
	BPMMax      int    `json:"bpmMax"`
	Basic       int    `json:"basic"`
	Medium      int    `json:"medium"`
	Hard        int    `json:"hard"`
	Size        int64  `json:"size"`
	Mod         int64  `json:"mod"`
	Err         string `json:"err,omitempty"`

	// Directory-format phone packs keep their jacket and audio beside
	// manifest.json. These are local cache paths filled by pullPhoneSong.
	CoverRemote string `json:"-"`
	CoverPath   string `json:"-"`
	AudioRemote string `json:"-"`
	AudioPath   string `json:"-"`
}

func (s Song) safeKey() string {
	return s.Key
}

type scanState struct {
	mu    sync.Mutex
	phase string
	total int
	done  int
	run   bool
	err   string
}

func (s *scanState) set(phase string, done, total int) {
	s.mu.Lock()
	s.phase = phase
	s.done = done
	s.total = total
	s.mu.Unlock()
}

func (s *scanState) snapshot() (string, int, int, bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.phase, s.done, s.total, s.run, s.err
}

type App struct {
	hwnd  uintptr
	scale float64
	cw    float64
	ch    float64

	mu         sync.Mutex
	songs      []Song
	localSongs []Song

	scan scanState

	filtered []int
	sel      int
	selKey   string

	plist  *Plist
	info   Info
	dirty  bool
	hasBak bool
	enc    string
	title  string

	status      string
	statusBad   bool
	statusUntil time.Time

	cover     *gdipImage
	coverKey  string
	coverBlur *gdipImage
	thumbs    map[string]*gdipImage
	thumbQ    []string
	thumbBusy bool

	chart    *chartData
	chartKey string
	diff     int

	audio        *mciPlayer
	audioPath    string
	audioBusy    bool
	audioPos     int
	audioLen     int
	audioPlaying bool
	audioErr     string
	seekTo       int
	seeking      bool
	pendingPlay  int // >=0: start playback here once the audio finishes unpacking

	detailGen      int32
	chartExportGen int32
	detailBusy     bool
	detailCh       chan detailMsg
	detailCache    map[string]*detail
	detailOrder    []string

	scroll       float64
	scrollTarget float64

	hoverRow int
	hoverID  string
	pressID  string

	searchText string
	sortMode   int

	phone           phoneState
	phoneMode       bool
	phoneLayout     bool
	phoneNavTo      string
	phoneNav        bool
	newFolderMode   bool
	groupMenuOpen   bool
	newCategoryMode bool
	folderMenuOpen  bool
	dragKey         string
	dragKeys        []string
	dragActive      bool
	dragStartX      float64
	dragStartY      float64
	dragCat         string
	selAnchor       int
	dropCat         string
	dropAppend      bool

	pendingCover chan coverMsg
	initialPaths []string

	backdrop       *gdipImage
	backdropKey    string
	backdropBufKey string
	sceneDirty     bool
	filterDue      time.Time

	edits          []*editField
	search         *editField
	phoneWifi      *editField
	phonePairAddr  *editField
	phonePairCode  *editField
	folderName     *editField
	editBrush      uintptr
	editBrushFocus uintptr
	editFont       uintptr

	suppress bool
	layout   layout

	fontReady bool
}

type editField struct {
	hwnd  uintptr
	key   string
	num   bool
	rect  rct
	label string
	font  uintptr
}

const (
	statusInfo = iota
	statusWarn
)

func newApp() *App {
	go trimDecCache()
	a := &App{
		thumbs:       map[string]*gdipImage{},
		hoverRow:     -1,
		sel:          -1,
		selAnchor:    -1,
		scroll:       0,
		scale:        1,
		pendingPlay:  -1,
		pendingCover: make(chan coverMsg, 2),
		detailCh:     make(chan detailMsg, 16),
		detailCache:  map[string]*detail{},
		phone:        newPhoneState(),
	}
	// The phone shelf is local: it is there before any cable is plugged in.
	if lib := loadNewestLocalLibrary(); lib != nil {
		a.phone.mu.Lock()
		a.phone.lib = lib
		a.phone.cats = lib.Cats
		a.phone.mu.Unlock()
	}
	return a
}

type coverMsg struct {
	key string
	img image.Image
}

func (a *App) installCover(m coverMsg) {
	if m.key != a.selKey || m.img == nil {
		return
	}
	if a.cover != nil {
		a.cover.free()
	}
	if a.coverBlur != nil {
		a.coverBlur.free()
	}
	a.cover = newGdipImage(m.img)
	a.coverBlur = newGdipImage(blurImage(m.img, 26))
	a.coverKey = m.key
	a.invalidate()
}

func (a *App) setStatus(msg string, bad bool) {
	a.status = msg
	a.statusBad = bad
	a.statusUntil = time.Now().Add(6 * time.Second)
}

// ---- library ----

func (a *App) openPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	if a.phoneMode {
		a.setPhoneMode(false)
	}
	a.scan.mu.Lock()
	if a.scan.run {
		a.scan.mu.Unlock()
		a.setStatus("正在解析上一批，请稍候", true)
		return
	}
	a.scan.run = true
	a.scan.err = ""
	a.scan.phase = "查找曲包"
	a.scan.done = 0
	a.scan.total = 0
	a.scan.mu.Unlock()

	go func() {
		defer func() {
			a.scan.mu.Lock()
			a.scan.run = false
			a.scan.mu.Unlock()
			a.post(wmApp + 2)
		}()

		var refs []pkgRef
		var errs []string
		for _, p := range paths {
			r, err := collectRefs(p, func(n int) { a.scan.set("查找曲包", n, 0) })
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", filepath.Base(p), err))
				continue
			}
			refs = append(refs, r...)
		}
		// Deduplicate.
		seen := map[string]bool{}
		uniq := refs[:0]
		for _, r := range refs {
			if seen[r.Key()] {
				continue
			}
			seen[r.Key()] = true
			uniq = append(uniq, r)
		}
		refs = uniq
		if len(refs) == 0 {
			a.scan.mu.Lock()
			a.scan.err = "没有找到 .rb 曲包"
			if len(errs) > 0 {
				a.scan.err = strings.Join(errs, "；")
			}
			a.scan.mu.Unlock()
			a.post(wmApp + 2)
			return
		}
		a.scan.set("解析歌曲信息", 0, len(refs))
		songs := scanRefs(refs, &a.scan)
		sort.Slice(songs, func(i, j int) bool {
			if songs[i].ID == songs[j].ID {
				return songs[i].Title < songs[j].Title
			}
			return songs[i].ID < songs[j].ID
		})
		a.mu.Lock()
		if a.dropAppend && len(a.songs) > 0 {
			merged := append([]Song(nil), a.songs...)
			have := map[string]bool{}
			for _, s := range merged {
				have[s.Key] = true
			}
			for _, s := range songs {
				if !have[s.Key] {
					merged = append(merged, s)
					have[s.Key] = true
				}
			}
			songs = merged
		}
		a.songs = songs
		a.localSongs = songs
		a.phoneMode = false
		a.phoneLayout = false
		a.dropAppend = false
		a.mu.Unlock()
		a.scan.mu.Lock()
		a.scan.err = ""
		a.scan.mu.Unlock()
		a.applyFilter()
		if cat := a.dropCat; cat != "" {
			a.dropCat = ""
			for _, s := range songs {
				a.phoneAssignSong(s.Key, cat)
			}
		} else {
			a.dropCat = ""
		}
		a.post(wmApp + 1)

		// 导入完成：后台把这一批曲包里加密的谱面解密出来，另存为明文 .rbff（不碰源包）。
		gen := atomic.AddInt32(&a.chartExportGen, 1)
		go a.autoExportCharts(gen, refs)
	}()
}

func (a *App) post(msg uint32) {
	if a.hwnd != 0 {
		pPostMessageW.Call(a.hwnd, uintptr(msg), 0, 0)
	}
}

func collectRefs(root string, discover func(int)) ([]pkgRef, error) {
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		var refs []pkgRef
		n := 0
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".rb":
				if info, err := d.Info(); err == nil {
					refs = append(refs, pkgRef{Path: p, Size: info.Size(), Mod: info.ModTime().Unix()})
					n++
					if n%40 == 0 {
						discover(n)
					}
				}
			case ".zip":
				inner, err := listRbEntries(p)
				if err != nil || len(inner) == 0 {
					return nil
				}
				if info, err := os.Stat(p); err == nil {
					for i := range inner {
						inner[i].Mod = info.ModTime().Unix()
					}
				}
				refs = append(refs, inner...)
				n += len(inner)
				discover(n)
			}
			return nil
		})
		return refs, err
	}
	switch strings.ToLower(filepath.Ext(root)) {
	case ".rb":
		return []pkgRef{{Path: root, Size: st.Size(), Mod: st.ModTime().Unix()}}, nil
	case ".zip":
		refs, err := listRbEntries(root)
		if err != nil {
			return nil, err
		}
		for i := range refs {
			refs[i].Mod = st.ModTime().Unix()
		}
		if len(refs) == 0 {
			return nil, errors.New("压缩包内没有 .rb 曲包")
		}
		return refs, nil
	}
	return nil, errors.New("只支持文件夹、.rb 和 .zip")
}

func loadSong(ref pkgRef) Song {
	s := Song{
		Key:      ref.Key(),
		Path:     ref.Path,
		Inner:    ref.Inner,
		FileName: filepath.Base(ref.Path),
		Size:     ref.Size,
		Mod:      ref.Mod,
	}
	if ref.Inner != "" {
		s.Pack = filepath.Base(ref.Path)
	} else {
		s.Pack = filepath.Base(filepath.Dir(ref.Path))
	}
	o, err := openPackage(ref)
	if err != nil {
		s.Err = err.Error()
		return s
	}
	defer o.Close()
	_, info, err := o.info()
	if err != nil {
		s.Err = err.Error()
		return s
	}
	s.ID = info.ID
	s.Title = info.Title
	s.Kana = info.Kana
	s.Roman = info.Roman
	s.Artist = info.Artist
	s.ArtistKana = info.ArtistKana
	s.ArtistRoman = info.ArtistRoman
	s.BPM = info.BpmMin
	s.BPMMax = info.BpmMax
	s.Basic = info.Basic
	s.Medium = info.Medium
	s.Hard = info.Hard
	if s.Title == "" {
		s.Title = strings.TrimSuffix(filepath.Base(ref.Path), ".rb")
	}
	return s
}

func scanRefs(refs []pkgRef, st *scanState) []Song {
	cache := loadCache(refs)
	out := make([]Song, 0, len(refs))
	var mu sync.Mutex
	var done int32
	jobs := make(chan pkgRef)
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 2 {
		workers = 2
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ref := range jobs {
				var s Song
				if c, ok := cache[ref.Key()]; ok && c.Size == ref.Size && c.Mod == ref.Mod && c.Err == "" {
					s = c
				} else {
					s = loadSong(ref)
				}
				mu.Lock()
				out = append(out, s)
				mu.Unlock()
				d := atomic.AddInt32(&done, 1)
				st.set("解析歌曲信息", int(d), len(refs))
			}
		}()
	}
	for _, r := range refs {
		jobs <- r
	}
	close(jobs)
	wg.Wait()
	saveCache(out)
	return out
}

func cachePath(refs []pkgRef) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "RBManager")
	_ = os.MkdirAll(dir, 0o755)
	h := sha1.Sum([]byte(fmt.Sprintf("%d-%s", len(refs), refs[0].Path)))
	return filepath.Join(dir, "index_"+hex.EncodeToString(h[:6])+".json")
}

func loadCache(refs []pkgRef) map[string]Song {
	out := map[string]Song{}
	if len(refs) == 0 {
		return out
	}
	data, err := os.ReadFile(cachePath(refs))
	if err != nil {
		return out
	}
	var list []Song
	if err := json.Unmarshal(data, &list); err != nil {
		return out
	}
	for _, s := range list {
		out[s.Key] = s
	}
	return out
}

func saveCache(songs []Song) {
	if len(songs) == 0 {
		return
	}
	refs := make([]pkgRef, 0, len(songs))
	seen := map[string]bool{}
	for _, s := range songs {
		if seen[s.Path] {
			continue
		}
		seen[s.Path] = true
		refs = append(refs, pkgRef{Path: s.Path})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Path < refs[j].Path })
	data, err := json.Marshal(songs)
	if err != nil {
		return
	}
	_ = os.WriteFile(cachePath(refs), data, 0o644)
}

func (a *App) applyFilter() {
	a.mu.Lock()
	songs := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	q := strings.ToLower(strings.TrimSpace(a.searchText))
	a.filtered = a.filtered[:0]
	for i, s := range songs {
		if s.Err != "" {
			continue
		}
		if a.phoneMode && !a.phoneCategoryMatch(s) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(s.Title + " " + s.Kana + " " + s.Roman + " " + s.Artist + " " + s.ArtistKana + " " + s.ArtistRoman + " " + fmt.Sprint(s.ID))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		a.filtered = append(a.filtered, i)
	}
	if a.sel >= len(a.filtered) {
		a.sel = len(a.filtered) - 1
	}
	if a.sel < 0 && len(a.filtered) > 0 {
		a.sel = 0
	}
	a.selAnchor = a.sel
	sort.SliceStable(a.filtered, func(i, j int) bool {
		x, y := songs[a.filtered[i]], songs[a.filtered[j]]
		switch a.sortMode {
		case 1:
			return x.Title < y.Title
		case 2:
			return x.BPM > y.BPM
		case 3:
			return x.Hard > y.Hard
		}
		return x.ID < y.ID
	})
	a.scrollTarget = 0
	a.scroll = 0
	a.loadSelection(true)
}

var _ = io.EOF

// ---- selection / detail ----

func (a *App) currentSong() (Song, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sel < 0 || a.sel >= len(a.filtered) {
		return Song{}, false
	}
	idx := a.filtered[a.sel]
	if idx < 0 || idx >= len(a.songs) {
		return Song{}, false
	}
	return a.songs[idx], true
}

// selectionRange is inclusive. Shift-click keeps the anchor and moves sel, so
// every row between them is selected.
func (a *App) selectionRange() (int, int) {
	lo, hi := a.sel, a.sel
	if a.selAnchor >= 0 && a.selAnchor < len(a.filtered) {
		if a.selAnchor < lo {
			lo = a.selAnchor
		}
		if a.selAnchor > hi {
			hi = a.selAnchor
		}
	}
	if lo < 0 {
		lo = 0
	}
	if hi >= len(a.filtered) {
		hi = len(a.filtered) - 1
	}
	return lo, hi
}

func (a *App) selectedSongKeys() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	lo, hi := a.selectionRange()
	if lo < 0 || hi < lo || hi >= len(a.filtered) {
		return nil
	}
	keys := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		idx := a.filtered[i]
		if idx >= 0 && idx < len(a.songs) {
			keys = append(keys, a.songs[idx].Key)
		}
	}
	return keys
}

func (a *App) songByKey(key string) (Song, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.songs {
		if s.Key == key {
			return s, true
		}
	}
	return Song{}, false
}

func (a *App) loadSelection(force bool) {
	s, ok := a.currentSong()
	if !ok {
		return
	}
	if !force && s.Key == a.selKey {
		// The phone library can be seeded before a directory pack's manifest
		// is read. When the same row is clicked again, fill the panel from
		// the now-complete row instead of leaving the detail blank.
		if s.DirPack && (a.info.Title == "" || a.info.Artist == "") {
			a.info.Title = s.Title
			a.info.Kana = s.Kana
			a.info.Roman = s.Roman
			a.info.Artist = s.Artist
			a.info.ArtistKana = s.ArtistKana
			a.info.ArtistRoman = s.ArtistRoman
			a.syncEdits()
			a.invalidate()
		}
		return
	}
	a.selKey = s.Key
	// The hero and the editor paint instantly from the scanned metadata; the plist,
	// cover, chart and audio arrive right after from loadDetail.
	hydrateDirSong(&s)
	a.info = Info{ID: s.ID, Title: s.Title, Kana: s.Kana, Roman: s.Roman, Artist: s.Artist,
		ArtistKana: s.ArtistKana, ArtistRoman: s.ArtistRoman, Basic: s.Basic, Medium: s.Medium,
		Hard: s.Hard, BpmMin: s.BPM, BpmMax: s.BPMMax}
	a.dirty = false
	a.chart = nil
	a.chartKey = ""
	a.audioStop()
	a.audioPath = ""
	a.audioBusy = false
	a.audioErr = ""
	a.pendingPlay = -1
	a.seeking = false
	a.seekTo = 0
	a.coverSet(nil)
	a.hasBak = false
	a.enc = ""
	a.detailBusy = true
	a.syncEdits()

	if s.DirPack {
		if st, err := os.Stat(s.Path); err != nil || st.Size() == 0 {
			if ps := a.phoneSongByRemote(s.Remote); ps != nil {
				a.enqueuePhoneSong(ps)
			}
			a.setStatus("正在读取曲包信息…", false)
			a.invalidate()
			return
		}
		// Directory packs bring their jacket/audio as separate files; the
		// manifest cache is already a readable local path.
		a.detailBusy = false
		if s.CoverPath != "" {
			if raw, err := os.ReadFile(s.CoverPath); err == nil {
				if img, err := decodeImage(raw); err == nil {
					if im := newGdipImage(squareArt(img)); im != nil {
						a.coverSet(im)
					}
				}
			}
		}
		if s.AudioPath != "" {
			if st, err := os.Stat(s.AudioPath); err == nil && st.Size() > 0 {
				a.audioPath = s.AudioPath
				a.audioLen = m4aDurationMs(s.AudioPath)
				a.audioErr = ""
			} else if s.AudioRemote != "" {
				a.startPhoneAudio(s)
			}
		} else if s.AudioRemote != "" {
			a.startPhoneAudio(s)
		}
		a.invalidate()
		return
	}

	if s.UI {
		// UI-scraped songs have no local .rb to parse; everything the detail
		// panel needs was already carried in the Song record.
		a.detailBusy = false
		a.invalidate()
		return
	}

	if s.Phone && s.Remote != "" {
		if st, err := os.Stat(s.Path); err != nil || st.Size() == 0 {
			if ps := a.phoneSongByRemote(s.Remote); ps != nil {
				a.enqueuePhoneSong(ps)
			}
			a.setStatus("正在从手机读取曲包…", false)
			a.invalidate()
			return
		}
	}

	gen := atomic.AddInt32(&a.detailGen, 1)
	uilog("select %s '%s' gen=%d", s.Key, s.Title, gen)
	start := time.Now()
	if d := a.cacheGet(s.Key); d != nil {
		a.applyDetail(s.Key, d, a.diff)
		uilog("  cached in %v", time.Since(start))
		return
	}
	a.loadDetail(s, gen, a.diff)
	go a.prefetchNeighbour(s)
}

// applyDetail pushes a freshly loaded record into the UI state.
func (a *App) applyDetail(key string, d *detail, diff int) {
	if d == nil || key != a.selKey {
		return
	}
	a.mu.Lock()
	a.plist = d.plist
	a.hasBak = d.hasBak
	a.enc = d.enc
	if !a.dirty && d.info.Title != "" {
		a.info = d.info
	}
	a.audioPath = d.audio
	a.audioLen = d.audioMs
	a.audioPos = 0
	a.audioErr = d.err
	if diff >= 0 && diff < 3 {
		a.chart = d.charts[diff]
		a.chartKey = fmt.Sprintf("%s|%d", key, diff)
	}
	dirty := a.dirty
	a.detailBusy = false
	a.mu.Unlock()
	if d.art != nil {
		a.installCover(coverMsg{key: key, img: d.art})
	}
	if a.pendingPlay >= 0 {
		ms := a.pendingPlay
		a.pendingPlay = -1
		a.seekTo = ms
		a.audioPos = ms
		if a.ensurePlayer() {
			if err := a.audio.PlayFrom(ms); err == nil {
				a.audioPlaying = true
				uilog("pending play from %dms", ms)
			} else {
				uilog("pending play failed: %v", err)
			}
		}
	}
	if !dirty {
		a.syncEdits()
	}
	uilog("apply %s chart=%v audio=%dms", key, a.chart != nil, a.audioLen)
	a.invalidate()
}

// prefetchNeighbour warms the next song so arrow-key browsing feels instant.
func (a *App) prefetchNeighbour(s Song) {
	defer func() { _ = recover() }()
	idx := -1
	for i, idx2 := range a.filtered {
		if idx2 >= 0 && idx2 < len(a.songs) && a.songs[idx2].Key == s.Key {
			idx = i
			break
		}
	}
	if idx < 0 || idx+1 >= len(a.filtered) {
		return
	}
	next := a.songs[a.filtered[idx+1]]
	a.mu.Lock()
	have := a.detailCache[next.Key] != nil
	a.mu.Unlock()
	if have {
		return
	}
	d := a.buildDetail(next)
	a.mu.Lock()
	a.cachePut(next.Key, d)
	a.mu.Unlock()
}

func (a *App) coverSet(im *gdipImage) {
	a.mu.Lock()
	if a.cover != nil {
		a.cover.free()
	}
	if a.coverBlur != nil {
		a.coverBlur.free()
	}
	a.cover = im
	a.coverBlur = nil
	a.coverKey = ""
	a.mu.Unlock()
}

// audioStop drops the device; the next play opens it again for the current song.
func (a *App) audioStop() {
	if a.audio != nil {
		a.audio.Close()
	}
	a.audioPlaying = false
	a.audioPos = 0
	a.audioLen = 0
}

// audioPending reports whether the song's audio is still being unpacked.
func (a *App) audioPending() bool {
	if a.audio != nil && a.audio.open {
		return false
	}
	return a.audioBusy || a.detailBusy
}

// ensurePlayer opens the MCI device for the current song (UI thread only).
func (a *App) ensurePlayer() bool {
	if a.audio != nil && a.audio.open {
		return true
	}
	if a.audioPath == "" {
		if a.audioErr != "" {
			a.setStatus("音频打不开："+a.audioErr, true)
		} else if a.detailBusy {
			a.setStatus("正在准备音频…", false)
		} else {
			a.setStatus("这个曲包里没有可播放的音频", true)
		}
		a.invalidate()
		return false
	}
	if a.audio == nil {
		a.audio = &mciPlayer{alias: "rbmaudio"}
	}
	if err := a.audio.Open(a.audioPath); err != nil {
		a.audioErr = err.Error()
		uilog("mci open failed: %v", err)
		a.setStatus("音频打不开："+err.Error(), true)
		a.invalidate()
		return false
	}
	uilog("mci open ok len=%d", a.audio.Length())
	a.audioErr = ""
	if a.audioLen == 0 {
		a.audioLen = a.audio.Length()
	}
	return true
}

func (a *App) startAudio() {
	if a.audio == nil || !a.audio.open {
		return
	}
	var err error
	if a.audioPos <= 0 {
		err = a.audio.Play()
	} else {
		err = a.audio.Resume()
	}
	if err != nil {
		a.audioErr = err.Error()
		uilog("play failed: %v", err)
		a.setStatus("播放失败："+err.Error(), true)
		a.audioPlaying = false
		return
	}
	a.audioPlaying = true
	uilog("play ok pos=%d len=%d", a.audioPos, a.audioLen)
	a.invalidate()
}

func (a *App) audioToggle() {
	if a.audioPlaying {
		a.audio.Pause()
		a.audioPlaying = false
		a.invalidate()
		return
	}
	if !a.ensurePlayer() {
		return
	}
	if a.audioLen > 0 && a.audioPos >= a.audioLen-120 {
		a.audio.Seek(0)
		a.audioPos = 0
	}
	a.startAudio()
}

// tickAudio keeps the clock in sync with the device and notices the end of the song.
func (a *App) tickAudio() bool {
	if a.audio == nil || !a.audio.open {
		return false
	}
	if a.seeking {
		// The user owns the playhead while dragging; don't fight the thumb.
		return false
	}
	changed := false
	pos := a.audio.Position()
	if pos != a.audioPos {
		a.audioPos = pos
		changed = true
	}
	mode := a.audio.Mode()
	if a.audioPlaying && mode != "playing" {
		a.audioPlaying = false
		changed = true
		// Rewind so the next click starts from the top.
		if a.audioLen > 0 && a.audioPos >= a.audioLen-200 {
			a.audio.Seek(0)
			a.audioPos = 0
		}
	}
	return changed
}

func (a *App) audioSeekFrac(f float64) {
	if a.audioLen <= 0 {
		return
	}
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	a.seekTo = int(f * float64(a.audioLen))
	a.audioPos = a.seekTo
	a.invalidate()
}

// applySeek commits the dragged position. MCI's seek stops the device, so the
// song always starts playing from the new spot instead of falling silent.
func (a *App) applySeek() {
	if a.audioLen <= 0 {
		return
	}
	if !a.ensurePlayer() {
		if a.detailBusy {
			a.pendingPlay = a.seekTo
			uilog("seek %dms queued until audio is ready", a.seekTo)
		}
		return
	}
	ms := a.seekTo
	if err := a.audio.PlayFrom(ms); err != nil {
		a.audio.Seek(ms)
		if err2 := a.audio.Resume(); err2 != nil {
			a.setStatus("定位失败："+err.Error(), true)
			a.audioPlaying = false
			a.invalidate()
			return
		}
	}
	a.audioPos = ms
	a.audioPlaying = true
	uilog("seek -> %dms (playing)", ms)
	a.invalidate()
}

// ---- audio files ----

func extractAudio(ref pkgRef, kind string) (string, error) {
	o, err := openPackage(ref)
	if err != nil {
		return "", err
	}
	defer o.Close()
	return extractAudioFrom(o, ref, kind)
}

// extractAudioFrom writes an already-open package's audio entry to the local cache.
func extractAudioFrom(o *openPkg, ref pkgRef, kind string) (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "RBManager", "audio")
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%s", ref.Key(), ref.Size, ref.Mod, kind)))
	path := filepath.Join(dir, hex.EncodeToString(h[:8])+".m4a")
	if st, err := os.Stat(path); err == nil && st.Size() > 1024 {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	data, err := o.read(kind)
	if err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

// ---- split of selection loading (kept here for clarity) ----

var _ = unsafe.Pointer(nil)
