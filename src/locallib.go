package main

// The phone's song list and both switches (one per category, one per song)
// live on this computer. The phone is written only when the user presses 同步:
// that is the single moment a pack is renamed or a manifest is rewritten, so a
// stray click can never hide a song behind the game's back.
//
// A local library is seeded from the phone the first time it connects, and is
// then the manager's own copy: it survives unplugging, keeps the switches, and
// is merged (never replaced) the next time the phone shows up.

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const localLibVersion = 1

// localSong is one pack as the manager remembers it. Metadata is filled in as
// packs are read; the switches and the group names are authoritative here.
type localSong struct {
	Key         string `json:"key"`
	Remote      string `json:"remote"`
	Rel         string `json:"rel"`
	DirPack     bool   `json:"dirPack,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Mod         int64  `json:"mod,omitempty"`
	ID          int    `json:"id,omitempty"`
	Title       string `json:"title,omitempty"`
	Kana        string `json:"kana,omitempty"`
	Roman       string `json:"roman,omitempty"`
	Artist      string `json:"artist,omitempty"`
	ArtistKana  string `json:"artistKana,omitempty"`
	ArtistRoman string `json:"artistRoman,omitempty"`
	BPM         int    `json:"bpm,omitempty"`
	BPMMax      int    `json:"bpmMax,omitempty"`
	Basic       int    `json:"basic,omitempty"`
	Medium      int    `json:"medium,omitempty"`
	Hard        int    `json:"hard,omitempty"`
	PackGroup   string `json:"packGroup,omitempty"`
	OrigGroup   string `json:"origGroup,omitempty"`
	CoverRemote string `json:"coverRemote,omitempty"`
	AudioRemote string `json:"audioRemote,omitempty"`
	Visible     bool   `json:"visible"`
	OnPhone     bool   `json:"onPhone"`
}

type localLibrary struct {
	Version int          `json:"version"`
	Serial  string       `json:"serial"`
	Model   string       `json:"model"`
	Root    string       `json:"root"`
	Saved   int64        `json:"saved"`
	Pending int          `json:"pending"`
	Cats    categoryFile `json:"cats"`
	Songs   []localSong  `json:"songs"`

	byKey map[string]*localSong
}

func localLibDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "RBManager", "library")
}

func localLibPath(serial string) string {
	return filepath.Join(localLibDir(), sanitizePathPart(serial)+".json")
}

// packIdentity names a pack the way the hidden marker cannot change: the
// marker lives in the file name, the identity does not.
func packIdentity(remote string, dirPack bool) string {
	if remote == "" {
		return ""
	}
	if dirPack {
		dir := strings.TrimSuffix(path.Dir(remote), "/")
		base := strings.TrimPrefix(path.Base(dir), "hidden-")
		return path.Join(path.Dir(dir), base)
	}
	return strings.TrimSuffix(remote, ".hidden")
}

// packHiddenNow reports what the phone currently does with this pack.
func packHiddenNow(remote string, dirPack bool) bool {
	if remote == "" {
		return false
	}
	if dirPack {
		return strings.HasPrefix(path.Base(path.Dir(remote)), "hidden-")
	}
	return strings.HasSuffix(remote, ".hidden")
}

// packPathFor is the path a pack must have to be shown or hidden.
func packPathFor(remote string, dirPack, hidden bool) string {
	if remote == "" {
		return ""
	}
	if dirPack {
		dir := path.Dir(remote)
		base := path.Base(dir)
		if hidden {
			if strings.HasPrefix(base, "hidden-") {
				return remote
			}
			return path.Join(path.Dir(dir), "hidden-"+base, path.Base(remote))
		}
		return path.Join(path.Dir(dir), strings.TrimPrefix(base, "hidden-"), path.Base(remote))
	}
	if hidden {
		if strings.HasSuffix(remote, ".hidden") {
			return remote
		}
		return remote + ".hidden"
	}
	return strings.TrimSuffix(remote, ".hidden")
}

func (l *localLibrary) reindex() {
	l.byKey = make(map[string]*localSong, len(l.Songs))
	for i := range l.Songs {
		rec := &l.Songs[i]
		if rec.Key == "" {
			rec.Key = packIdentity(rec.Remote, rec.DirPack)
		}
		l.byKey[rec.Key] = rec
	}
}

func (l *localLibrary) song(key string) *localSong {
	if l == nil {
		return nil
	}
	if l.byKey == nil {
		l.reindex()
	}
	return l.byKey[key]
}

func (l *localLibrary) songByRemote(remote string, dirPack bool) *localSong {
	if l == nil || remote == "" {
		return nil
	}
	return l.song(packIdentity(remote, dirPack))
}

// categoryOf reports the category a pack belongs to. Numeric song ids are the
// normal key; packs whose id could not be read fall back to their packGroup,
// exactly like the category rail does.
func (l *localLibrary) categoryOf(rec *localSong) *SongCategory {
	if l == nil || rec == nil {
		return nil
	}
	if rec.ID > 0 {
		if cid := l.Cats.Assign[fmt.Sprint(rec.ID)]; cid != "" {
			return l.Cats.byID(cid)
		}
	}
	if rec.PackGroup == "" {
		return nil
	}
	for i := range l.Cats.Categories {
		if strings.EqualFold(l.Cats.Categories[i].Name, rec.PackGroup) {
			return &l.Cats.Categories[i]
		}
	}
	return nil
}

// shown is what the game should display for this pack: the song switch and the
// category switch both have to be on.
func (l *localLibrary) shown(rec *localSong) bool {
	if rec == nil {
		return true
	}
	if !rec.Visible {
		return false
	}
	if cat := l.categoryOf(rec); cat != nil && !cat.Visible {
		return false
	}
	return true
}

func (l *localLibrary) save() error {
	if l == nil {
		return nil
	}
	l.Version = localLibVersion
	l.Saved = time.Now().Unix()
	l.Cats.ensure()
	sort.SliceStable(l.Songs, func(i, j int) bool {
		return strings.ToLower(l.Songs[i].Rel) < strings.ToLower(l.Songs[j].Rel)
	})
	data, err := json.MarshalIndent(l, "", " ")
	if err != nil {
		return err
	}
	p := localLibPath(l.Serial)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func loadLocalLibrary(serial string) *localLibrary {
	data, err := os.ReadFile(localLibPath(serial))
	if err != nil {
		return nil
	}
	var l localLibrary
	if json.Unmarshal(data, &l) != nil {
		return nil
	}
	l.Cats.ensure()
	l.reindex()
	return &l
}

// loadNewestLocalLibrary finds the library this computer used last, so the
// song list is there before the phone is plugged in.
func loadNewestLocalLibrary() *localLibrary {
	dir := localLibDir()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var best *localLibrary
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var l localLibrary
		if json.Unmarshal(data, &l) != nil || len(l.Songs) == 0 {
			continue
		}
		l.Cats.ensure()
		l.reindex()
		if best == nil || l.Saved > best.Saved {
			best = &l
		}
	}
	return best
}

// ---- merging the phone scan into the local copy ----

// ensureLocalLibrary seeds the local copy from the phone the first time, and
// afterwards merges what the phone has (new packs, new sizes) without touching
// the switches. added is the number of packs the local copy did not know.
func (a *App) ensureLocalLibrary(serial, model, root string, tree *phoneNode, phoneCats categoryFile) (*localLibrary, bool, int) {
	lib := loadLocalLibrary(serial)
	seeded := false
	if lib == nil || len(lib.Songs) == 0 {
		seeded = true
		lib = &localLibrary{Serial: serial, Cats: phoneCats}
		lib.Cats.ensure()
	}
	lib.Serial = serial
	lib.Model = model
	lib.Root = root
	if !lib.Cats.Initialized && phoneCats.Initialized {
		lib.Cats = phoneCats
	}
	lib.Cats.ensure()
	lib.reindex()

	added := 0
	seen := map[string]bool{}
	var fresh []localSong
	for _, ps := range allPhoneSongs(tree) {
		key := packIdentity(ps.Remote, ps.DirPack)
		if key == "" {
			continue
		}
		seen[key] = true
		rec := lib.byKey[key]
		if rec == nil {
			// Appending while a byKey entry pointed into Songs would dangle
			// once the slice grows; keep new rows aside until the end.
			rec = &localSong{Key: key, Visible: true}
			fresh = append(fresh, *rec)
			rec = &fresh[len(fresh)-1]
			added++
		}
		rec.Remote = ps.Remote
		rec.Rel = ps.Rel
		rec.DirPack = ps.DirPack
		rec.Size = ps.Size
		rec.Mod = ps.Mod
		rec.OnPhone = true
		if ps.Song != nil {
			fillLocalSong(rec, ps.Song)
		}
	}
	lib.Songs = append(lib.Songs, fresh...)
	lib.reindex()
	for i := range lib.Songs {
		if !seen[lib.Songs[i].Key] {
			lib.Songs[i].OnPhone = false
		}
	}
	_ = lib.save()
	return lib, seeded, added
}

// fillLocalSong copies what a read pack knows into its local record.
func fillLocalSong(rec *localSong, s *Song) {
	if rec == nil || s == nil {
		return
	}
	if s.ID > 0 {
		rec.ID = s.ID
	}
	if s.Title != "" {
		rec.Title = s.Title
	}
	if s.Kana != "" {
		rec.Kana = s.Kana
	}
	if s.Roman != "" {
		rec.Roman = s.Roman
	}
	if s.Artist != "" {
		rec.Artist = s.Artist
	}
	if s.ArtistKana != "" {
		rec.ArtistKana = s.ArtistKana
	}
	if s.ArtistRoman != "" {
		rec.ArtistRoman = s.ArtistRoman
	}
	if s.BPM > 0 {
		rec.BPM = s.BPM
	}
	if s.BPMMax > 0 {
		rec.BPMMax = s.BPMMax
	}
	if s.Basic > 0 {
		rec.Basic = s.Basic
	}
	if s.Medium > 0 {
		rec.Medium = s.Medium
	}
	if s.Hard > 0 {
		rec.Hard = s.Hard
	}
	if s.CoverRemote != "" {
		rec.CoverRemote = s.CoverRemote
	}
	if s.AudioRemote != "" {
		rec.AudioRemote = s.AudioRemote
	}
	if s.PackGroup != "" && rec.PackGroup == "" {
		rec.PackGroup = s.PackGroup
	}
	if rec.OrigGroup == "" && s.PackGroup != "" {
		rec.OrigGroup = s.PackGroup
	}
}

// songFromLocal turns a record back into the row model. Cached covers and
// audio are addressed the same way the puller stored them, so offline rows
// still show their jacket.
func songFromLocal(rec *localSong, serial string) Song {
	dir := phoneCacheDir(serial)
	cache := phoneCacheFile(dir, rec.Remote, rec.Size, rec.Mod)
	s := Song{
		Key:         "phone:" + rec.Remote,
		Path:        cache,
		Remote:      rec.Remote,
		Phone:       true,
		DirPack:     rec.DirPack,
		Size:        rec.Size,
		Mod:         rec.Mod,
		PackGroup:   rec.PackGroup,
		ID:          rec.ID,
		Title:       rec.Title,
		Kana:        rec.Kana,
		Roman:       rec.Roman,
		Artist:      rec.Artist,
		ArtistKana:  rec.ArtistKana,
		ArtistRoman: rec.ArtistRoman,
		BPM:         rec.BPM,
		BPMMax:      rec.BPMMax,
		Basic:       rec.Basic,
		Medium:      rec.Medium,
		Hard:        rec.Hard,
	}
	if rec.DirPack {
		s.FileName = path.Base(path.Dir(rec.Remote))
		if s.Title == "" {
			s.Title = s.FileName
		}
		if rec.CoverRemote != "" {
			s.CoverRemote = rec.CoverRemote
			s.CoverPath = phoneCacheFile(dir, rec.CoverRemote, 0, 0)
		}
		if rec.AudioRemote != "" {
			s.AudioRemote = rec.AudioRemote
			s.AudioPath = phoneCacheFile(dir, rec.AudioRemote, 0, 0)
		}
	} else {
		s.FileName = path.Base(rec.Remote)
		if s.Title == "" {
			s.Title = strings.TrimSuffix(s.FileName, path.Ext(s.FileName))
		}
	}
	s.Pack = s.PackGroup
	if s.Pack == "" {
		s.Pack = "全部曲目"
	}
	if s.ID <= 0 {
		s.ID = scoreIDFromText(strings.TrimSuffix(path.Base(s.FileName), path.Ext(s.FileName)))
	}
	return s
}

// localPhoneTree rebuilds the folder tree from the local copy; it is what the
// manager shows while the phone is unplugged.
func (a *App) localPhoneTree(lib *localLibrary) *phoneNode {
	if lib == nil || len(lib.Songs) == 0 {
		return nil
	}
	tree := &phoneNode{Rel: "", Name: "全部曲目"}
	dir := phoneCacheDir(lib.Serial)
	for i := range lib.Songs {
		rec := &lib.Songs[i]
		if !rec.OnPhone {
			continue
		}
		rel := strings.TrimSuffix(rec.Rel, "/")
		dirRel := path.Dir(rel)
		if dirRel == "." {
			dirRel = ""
		}
		node := tree
		if dirRel != "" {
			for _, part := range strings.Split(dirRel, "/") {
				node = node.ensureDir(part)
			}
		}
		s := songFromLocal(rec, lib.Serial)
		ps := &phoneSong{
			Remote:  rec.Remote,
			Rel:     rel,
			Size:    rec.Size,
			Mod:     rec.Mod,
			Serial:  lib.Serial,
			Cache:   phoneCacheFile(dir, rec.Remote, rec.Size, rec.Mod),
			DirPack: rec.DirPack,
			Song:    &s,
		}
		node.Songs = append(node.Songs, ps)
	}
	tree.sortTree()
	return tree
}

// ---- app helpers ----

func (a *App) localLibraryCount() int {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	lib := a.phone.lib
	if lib == nil {
		return 0
	}
	n := 0
	for i := range lib.Songs {
		if lib.Songs[i].OnPhone {
			n++
		}
	}
	return n
}

// phoneListReady says the library rail can be drawn: either the phone is
// connected, or the local copy has songs to show.
func (a *App) phoneListReady() bool {
	if a.phoneConnected() {
		return true
	}
	return a.phoneMode && a.localLibraryCount() > 0
}

func (a *App) libraryPending() int {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.lib == nil {
		return 0
	}
	return a.phone.lib.Pending
}

// touchLibrary copies the runtime categories into the local copy and writes it.
// pending changes are counted so the 同步 pill can show there is work to do.
func (a *App) touchLibrary(pending bool) {
	a.phone.mu.Lock()
	lib := a.phone.lib
	if lib == nil {
		a.phone.mu.Unlock()
		return
	}
	lib.Cats = a.phone.cats
	if pending {
		lib.Pending++
	}
	_ = lib.save()
	a.phone.mu.Unlock()
}

// setSongVisible is the per-song switch. It never touches the phone; 同步 does.
func (a *App) setSongVisible(remote string, dirPack, visible bool) {
	a.phone.mu.Lock()
	lib := a.phone.lib
	if lib == nil {
		a.phone.mu.Unlock()
		return
	}
	rec := lib.songByRemote(remote, dirPack)
	if rec == nil {
		a.phone.mu.Unlock()
		return
	}
	rec.Visible = visible
	title := rec.Title
	lib.Cats = a.phone.cats
	lib.Pending++
	_ = lib.save()
	a.phone.mu.Unlock()

	name := title
	if name == "" {
		name = path.Base(remote)
	}
	if visible {
		a.setStatus("「"+name+"」将在游戏里显示，点「同步」写入手机", false)
	} else {
		a.setStatus("「"+name+"」已隐藏（只在本地），点「同步」写入手机", false)
	}
	a.invalidate()
}

// phoneSongByKey finds a row model by its key.
func (a *App) phoneSongByKey(key string) (Song, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.songs {
		if s.Key == key {
			return s, true
		}
	}
	return Song{}, false
}

// songVisibleNow is the song switch on its own, without the category's vote.
func (a *App) songVisibleNow(s Song) bool {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	lib := a.phone.lib
	if lib == nil {
		return true
	}
	rec := lib.songByRemote(s.Remote, s.DirPack)
	if rec == nil {
		return true
	}
	return rec.Visible
}

// rowSwitches reports both switches for a row in one lock. The library is
// mutated by the pack puller in the background, so no pointer may escape the
// lock: reading it unlocked once crashed the app while scrolling.
func (a *App) rowSwitches(s Song) (songOn, shown bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	lib := a.phone.lib
	if lib == nil {
		return true, true
	}
	rec := lib.songByRemote(s.Remote, s.DirPack)
	if rec == nil {
		return true, true
	}
	return rec.Visible, lib.shown(rec)
}

// hiddenInLocal reports whether the local copy hides this row, for dimming.
func (a *App) hiddenInLocal(s Song) bool {
	_, shown := a.rowSwitches(s)
	return !shown
}

// ---- sync ----

// phoneReachable makes sure the device really answers right now. It retries
// the wireless connect once, because the phone closes the socket when it sleeps.
func phoneReachable(exe, serial string) (bool, string) {
	check := func() bool {
		list, err := adbDevices(exe)
		if err != nil {
			return false
		}
		for _, d := range list {
			if d.Serial == serial && d.State == "device" {
				return true
			}
		}
		return false
	}
	if check() {
		return true, ""
	}
	msg, err := adbConnect(exe, serial)
	if err != nil && msg == "" {
		msg = err.Error()
	}
	if check() {
		return true, ""
	}
	if msg == "" {
		msg = "手机没有回应"
	}
	return false, msg
}

// renameScript builds the sh snippet that performs one batch of renames. Every
// step is guarded: the source has to exist, a directory pack has to still hold
// its manifest, and the destination must be free. A guard that fails leaves the
// phone alone instead of half-moving a pack.
func renameScript(moves []libMove) string {
	var b strings.Builder
	for _, m := range moves {
		b.WriteString("if [ -e " + shellQuote(m.From) + " ]")
		if m.Dir {
			// Never touch a directory that is not a pack.
			b.WriteString(" && [ -e " + shellQuote(m.From+"/manifest.json") + " ]")
		}
		b.WriteString(" && [ ! -e " + shellQuote(m.To) + " ]; then mv -f ")
		b.WriteString(shellQuote(m.From) + " " + shellQuote(m.To) + "; fi; ")
	}
	return b.String()
}

// libMove is one rename the phone needs: a pack directory or a single .rb.
type libMove struct {
	Key    string
	Dir    bool
	From   string
	To     string
	Remote string // manifest/.rb path after the rename
}

type libGroupWrite struct {
	Key   string
	Pack  string
	Group string
}

// planLibrarySync compares the local switches with what the phone has and
// produces the renames and manifest group writes that close the gap.
func planLibrarySync(lib *localLibrary) ([]libMove, []libGroupWrite) {
	var moves []libMove
	var groups []libGroupWrite
	if lib == nil {
		return nil, nil
	}
	for i := range lib.Songs {
		rec := &lib.Songs[i]
		if !rec.OnPhone || rec.Remote == "" {
			continue
		}
		cat := lib.categoryOf(rec)
		hidden := !rec.Visible || (cat != nil && !cat.Visible)
		want := packPathFor(rec.Remote, rec.DirPack, hidden)
		if want != rec.Remote {
			m := libMove{Key: rec.Key, Dir: rec.DirPack, Remote: want}
			if rec.DirPack {
				// A directory pack is hidden by renaming its folder; the
				// manifest inside keeps its name.
				m.From = path.Dir(rec.Remote)
				m.To = path.Dir(want)
			} else {
				m.From = rec.Remote
				m.To = want
			}
			moves = append(moves, m)
		}
		group := rec.OrigGroup
		if cat != nil {
			group = cat.Name
		}
		if rec.DirPack && group != rec.PackGroup {
			groups = append(groups, libGroupWrite{Key: rec.Key, Pack: path.Dir(want), Group: group})
		}
	}
	return moves, groups
}

// syncLibraryToPhone is the 同步 button: it makes the phone match the local
// switches in one pass, then drops the game's pack index so it rescans.
func (a *App) syncLibraryToPhone() {
	exe := findAdb()
	a.phone.mu.Lock()
	connected := a.phone.connected
	busy := a.phone.busy
	serial := a.phone.serial
	root := a.phone.root
	lib := a.phone.lib
	if lib != nil {
		lib.Cats = a.phone.cats
	}
	a.phone.mu.Unlock()

	if !connected {
		a.setStatus("先连接手机，再点「同步」", true)
		return
	}
	if busy {
		a.setStatus("还有任务在跑，稍等一下再同步", true)
		return
	}
	if exe == "" {
		a.setStatus("未找到 adb.exe", true)
		return
	}

	// Plan against a snapshot so the UI thread stays free while adb works.
	seq := 0

	a.phone.mu.Lock()
	lib = a.phone.lib
	if lib == nil {
		a.phone.mu.Unlock()
		a.setStatus("本地还没有曲库，先连接手机同步一次", true)
		return
	}
	seq = lib.Pending
	moves, groups := planLibrarySync(lib)
	_ = root
	a.phone.mu.Unlock()

	if len(moves) == 0 && len(groups) == 0 && seq == 0 {
		a.setStatus("本地和手机已经一致，没有要同步的改动", false)
		return
	}

	a.setStatus(fmt.Sprintf("正在同步：%d 个显示开关，%d 个分组…", len(moves), len(groups)), false)
	go func() {
		// The phone drops off Wi-Fi when it sleeps, so the click's idea of
		// "connected" can be stale: confirm the device answers before writing.
		if ok, why := phoneReachable(exe, serial); !ok {
			a.setStatus("手机没连上（"+why+"），唤醒手机后再点「同步」", true)
			a.post(wmAppPhone)
			return
		}
		failed := 0
		moved := 0
		lastErr := ""
		// Per item outcome: a batch can fail on its own and must not be
		// recorded as if the phone had taken it.
		okMove := make([]bool, len(moves))
		okGroup := make([]bool, len(groups))
		// Renames go out in batches: one adb round trip per 40 packs.
		for start := 0; start < len(moves); start += 40 {
			end := start + 40
			if end > len(moves) {
				end = len(moves)
			}
			if _, err := adbShell(exe, serial, renameScript(moves[start:end]), 90*time.Second); err != nil {
				failed += end - start
				if lastErr == "" {
					lastErr = err.Error()
				}
			} else {
				moved += end - start
				for i := start; i < end; i++ {
					okMove[i] = true
				}
			}
			a.setStatus(fmt.Sprintf("正在同步显示开关 %d/%d…", end, len(moves)), false)
		}
		for i, g := range groups {
			if err := setPackGroup(exe, serial, g.Pack, g.Group); err != nil {
				failed++
				if lastErr == "" {
					lastErr = err.Error()
				}
				continue
			}
			okGroup[i] = true
		}
		if len(moves) > 0 || len(groups) > 0 {
			clearPackIndex(exe, serial)
		}
		// The phone keeps its own copy of the category file for the manager
		// running on another machine; the game itself only needs the renames.
		a.phone.mu.Lock()
		cats := a.phone.cats
		a.phone.mu.Unlock()
		_ = saveCategories(exe, serial, cats)

		a.phone.mu.Lock()
		if lib := a.phone.lib; lib != nil {
			for i, m := range moves {
				if !okMove[i] {
					continue
				}
				if rec := lib.song(m.Key); rec != nil {
					old := path.Dir(rec.Remote)
					rec.Remote = m.Remote
					if root != "" {
						rec.Rel = strings.TrimPrefix(strings.TrimPrefix(m.Remote, strings.TrimSuffix(root, "/")), "/")
					}
					if m.Dir {
						newDir := path.Dir(m.Remote)
						if rec.CoverRemote != "" {
							rec.CoverRemote = newDir + "/" + strings.TrimPrefix(rec.CoverRemote, old+"/")
						}
						if rec.AudioRemote != "" {
							rec.AudioRemote = newDir + "/" + strings.TrimPrefix(rec.AudioRemote, old+"/")
						}
					}
				}
			}
			for i, g := range groups {
				if !okGroup[i] {
					continue
				}
				if rec := lib.song(g.Key); rec != nil {
					rec.PackGroup = g.Group
				}
			}
			lib.Cats = cats
			// Only a clean pass clears the dot; a failed one keeps it lit so the
			// next click still knows the phone is behind.
			if failed == 0 && lib.Pending == seq {
				lib.Pending = 0
			}
			_ = lib.save()
		}
		a.phone.mu.Unlock()

		if failed > 0 {
			msg := fmt.Sprintf("同步有 %d 项没成功", failed)
			if lastErr != "" {
				msg += "：" + lastErr
			}
			a.setStatus(msg, true)
		} else {
			a.setStatus(fmt.Sprintf("已同步到手机：%d 个开关，%d 个分组", moved, len(groups)), false)
		}
		a.post(wmAppPhone)
		// Names on the phone have changed; read the tree again in the background.
		if moved > 0 || len(groups) > 0 {
			a.startPhoneScan()
		}
	}()
}
