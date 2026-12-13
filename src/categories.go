package main

// Song categories live beside the library so the manager and the repacked
// game agree on what is hidden. The manager keeps the mapping; the game only
// needs the per-pack .hidden marker written by phoneSetCategoryVisible.

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

const (
	categoryRemote = "/sdcard/rb/categories.json"
	categoryUncat  = "__uncat__"
)

type SongCategory struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
}

type categoryFile struct {
	Categories  []SongCategory    `json:"categories"`
	Assign      map[string]string `json:"assign"`
	Packs       map[string]string `json:"packs"`
	OrigGroups  map[string]string `json:"origGroups"`
	PackGroups  map[string]string `json:"packGroups,omitempty"`
	Titles      map[string]string `json:"titles,omitempty"`
	Initialized bool              `json:"initialized"`
}

func newCategoryFile() categoryFile {
	return categoryFile{Assign: map[string]string{}, Packs: map[string]string{}, OrigGroups: map[string]string{}, PackGroups: map[string]string{}, Titles: map[string]string{}}
}

func (c *categoryFile) ensure() {
	if c.Assign == nil {
		c.Assign = map[string]string{}
	}
	if c.Packs == nil {
		c.Packs = map[string]string{}
	}
	if c.OrigGroups == nil {
		c.OrigGroups = map[string]string{}
	}
	if c.PackGroups == nil {
		c.PackGroups = map[string]string{}
	}
	if c.Titles == nil {
		c.Titles = map[string]string{}
	}
}

func (c *categoryFile) byID(id string) *SongCategory {
	for i := range c.Categories {
		if c.Categories[i].ID == id {
			return &c.Categories[i]
		}
	}
	return nil
}

func (c *categoryFile) count(id string) int {
	if id == "" {
		return 0
	}
	n := 0
	for _, cid := range c.Assign {
		if cid == id {
			n++
		}
	}
	return n
}

func (c *categoryFile) sort() {
	sort.SliceStable(c.Categories, func(i, j int) bool {
		return strings.ToLower(c.Categories[i].Name) < strings.ToLower(c.Categories[j].Name)
	})
}

func loadCategories(exe, serial string) categoryFile {
	c := newCategoryFile()
	data, err := adbCatBytes(exe, serial, categoryRemote, 20*time.Second)
	if err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &c)
	}
	c.ensure()
	return c
}

func saveCategories(exe, serial string, c categoryFile) error {
	c.ensure()
	c.Initialized = true
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "rbcats-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	defer os.Remove(name)
	return adbPush(exe, serial, name, categoryRemote)
}

func (a *App) phoneCategories() categoryFile {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.cats
}

func (a *App) phoneCategorySel() string {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.catSel
}

func (a *App) phoneTreeCount() int {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.tree == nil {
		return 0
	}
	return a.phone.tree.Count
}

type manifestEntry struct {
	Path     string
	Manifest dirPackManifest
}

// adbReadManifests reads every /sdcard/rb/songs/*/manifest.json in one shell
// command. Used once to seed categories from the packGroup values the game
// already shows in its own "曲包分组" screen.
func adbReadManifests(exe, serial string) ([]manifestEntry, error) {
	const sep = "@@RBMANIFEST@@"
	cmd := "for f in /sdcard/rb/songs/*/manifest.json; do [ -f \"$f\" ] || continue; printf '\\n" + sep + "%s\\n' \"$f\"; cat \"$f\"; printf '\\n'; done"
	out, err := adbShell(exe, serial, cmd, 60*time.Second)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}
	var entries []manifestEntry
	for _, chunk := range strings.Split(out, sep) {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		nl := strings.IndexByte(chunk, '\n')
		if nl <= 0 {
			continue
		}
		p := strings.TrimSpace(chunk[:nl])
		body := strings.TrimSpace(chunk[nl+1:])
		if !strings.HasPrefix(p, "/") || !strings.HasPrefix(body, "{") {
			continue
		}
		var m dirPackManifest
		if json.Unmarshal([]byte(body), &m) != nil {
			continue
		}
		entries = append(entries, manifestEntry{Path: p, Manifest: m})
	}
	return entries, nil
}

// importGameGroups seeds the manager category rail with the packGroup names
// already stored in each pack manifest. It never rewrites manifests.
func importGameGroups(exe, serial string, c categoryFile) (categoryFile, []manifestEntry, int, error) {
	c.ensure()
	entries, err := adbReadManifests(exe, serial)
	if err != nil {
		return c, nil, 0, err
	}
	byName := map[string]string{}
	for _, cat := range c.Categories {
		byName[strings.ToLower(cat.Name)] = cat.ID
	}
	added := 0
	for _, e := range entries {
		group := strings.TrimSpace(e.Manifest.PackGroup)
		if group == "" {
			continue
		}
		id := scoreIDFromText(strings.TrimPrefix(strings.ToLower(e.Manifest.SongID), "rbplus_"))
		cid := byName[strings.ToLower(group)]
		if cid == "" {
			h := fnv.New32a()
			_, _ = h.Write([]byte(group))
			cid = fmt.Sprintf("g%08x", h.Sum32())
			for c.byID(cid) != nil {
				cid += "x"
			}
			c.Categories = append(c.Categories, SongCategory{ID: cid, Name: group, Visible: true})
			byName[strings.ToLower(group)] = cid
			added++
		}
		c.PackGroups[path.Dir(e.Path)] = group
		if id <= 0 {
			// Non-numeric song ids (built-in demo packs use names such as
			// cyber_mirage) cannot be keyed by score id. The category still
			// exists, and matching falls back to PackGroup in
			// phoneCategoryMatch.
			continue
		}
		key := fmt.Sprint(id)
		if c.Assign[key] == "" {
			c.Assign[key] = cid
		}
		if c.Packs[key] == "" {
			c.Packs[key] = path.Dir(e.Path)
		}
		if _, ok := c.OrigGroups[key]; !ok {
			c.OrigGroups[key] = group
		}
	}
	c.Initialized = true
	c.sort()
	return c, entries, added, nil
}

// fillLocalGroups records the group each pack already carries, so 同步 knows
// what it does not have to rewrite.
func (a *App) fillLocalGroups(entries []manifestEntry) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.lib == nil {
		return
	}
	fillLocalGroupsOn(a.phone.lib, entries)
	_ = a.phone.lib.save()
}

func fillLocalGroupsOn(lib *localLibrary, entries []manifestEntry) {
	if lib == nil {
		return
	}
	for _, e := range entries {
		rec := lib.songByRemote(e.Path, true)
		if rec == nil {
			continue
		}
		g := strings.TrimSpace(e.Manifest.PackGroup)
		if rec.PackGroup == "" {
			rec.PackGroup = g
		}
		if rec.OrigGroup == "" {
			rec.OrigGroup = g
		}
	}
}

func (a *App) phoneImportGameGroups() {
	exe := findAdb()
	a.phone.mu.Lock()
	serial := a.phone.serial
	cats := a.phone.cats
	a.phone.mu.Unlock()
	if serial == "" {
		return
	}
	a.setStatus("正在读取游戏里的曲包分组…", false)
	out, entries, added, err := importGameGroups(exe, serial, cats)
	if err != nil {
		a.setStatus("读取分组失败："+err.Error(), true)
		return
	}
	a.phone.mu.Lock()
	a.phone.cats = out
	a.phone.mu.Unlock()
	a.fillLocalGroups(entries)
	// The group names are part of the local copy now; 同步 pushes them.
	a.touchLibrary(true)
	a.applyFilter()
	a.invalidate()
	a.setStatus(fmt.Sprintf("已读取游戏分组，新增 %d 个（点「同步」写入手机）", added), false)
}

func (a *App) phoneCategoryMatch(s Song) bool {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	sel := a.phone.catSel
	if sel == "" {
		return true
	}
	cats := a.phone.cats
	key := songCatKey(s)
	if cat, ok := cats.Assign[key]; ok {
		return cat == sel
	}
	if s.Remote != "" {
		if cat, ok := cats.Assign[remoteCatKey(s.Remote)]; ok {
			return cat == sel
		}
	}
	if s.ID <= 0 {
		if cat, ok := cats.Titles[songTitleCatKey(s)]; ok {
			return cat == sel
		}
		// A local loose .rb has no Remote; its phone copy is matched by the
		// pack path recorded when the category was assigned.
		if s.Remote != "" {
			pack := s.Remote
			if s.DirPack {
				pack = path.Dir(s.Remote)
			}
			for k, p := range cats.Packs {
				if p == pack {
					return cats.Assign[k] == sel
				}
			}
		}
	}
	// Songs whose manifest songId is not numeric (built-in demo packs) cannot
	// be keyed by score id; use their packGroup as a fallback. Some of those
	// directory names contain a long digit run and get a bogus numeric ID, so
	// this fallback applies to any unassigned directory pack with a packGroup.
	group := strings.TrimSpace(s.PackGroup)
	if s.DirPack && group != "" {
		if sel == categoryUncat {
			return false
		}
		if c := a.phone.cats.byID(sel); c != nil {
			return strings.EqualFold(group, c.Name)
		}
		return false
	}
	return sel == categoryUncat
}

// phoneUnkeyedGroupCounts counts songs that could not be keyed by score id
// (ID 0) but whose packGroup matches a category name.
func (a *App) phoneUnkeyedGroupCounts(cats categoryFile) (map[string]int, int) {
	counts := map[string]int{}
	assignedPaths := map[string]bool{}
	for _, p := range cats.Packs {
		if p != "" {
			assignedPaths[p] = true
		}
	}
	a.mu.Lock()
	songs := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	matched := 0
	for _, s := range songs {
		group := strings.TrimSpace(s.PackGroup)
		if !s.DirPack || group == "" {
			continue
		}
		if assignedPaths[path.Dir(s.Remote)] {
			continue
		}
		for _, c := range cats.Categories {
			if strings.EqualFold(group, c.Name) {
				counts[c.ID]++
				matched++
				break
			}
		}
	}
	return counts, matched
}

func (a *App) phoneSelectCategory(id string) {
	a.phone.mu.Lock()
	a.phone.catSel = id
	cur := a.phone.cur
	a.phone.mu.Unlock()
	if cur != "" {
		// Categories are global; leave the physical folder so the filter does
		// not silently search only the current subfolder.
		a.phoneEnterFolder("")
		return
	}
	a.applyFilter()
	a.invalidate()
}

func (a *App) phoneCreateCategory(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		a.setStatus("分类名不能为空", true)
		return
	}
	if len([]rune(name)) > 24 {
		a.setStatus("分类名最多 24 个字", true)
		return
	}
	a.phone.mu.Lock()
	cats := a.phone.cats
	a.phone.mu.Unlock()
	cats.ensure()
	for _, c := range cats.Categories {
		if strings.EqualFold(c.Name, name) {
			a.setStatus("已经有同名分类", true)
			return
		}
	}
	id := fmt.Sprintf("c%d", time.Now().UnixNano())
	cats.Categories = append(cats.Categories, SongCategory{ID: id, Name: name, Visible: true})
	cats.sort()
	a.phone.mu.Lock()
	a.phone.cats = cats
	a.phone.catSel = id
	a.phone.mu.Unlock()
	a.touchLibrary(true)
	a.applyFilter()
	a.invalidate()
	a.setStatus("已创建分类「"+name+"」（点「同步」写入手机）", false)
}

func (a *App) phoneDeleteCategory(id string) {
	a.phone.mu.Lock()
	cats := a.phone.cats
	cat := cats.byID(id)
	if cat == nil {
		a.phone.mu.Unlock()
		return
	}
	name := cat.Name
	for key, cid := range cats.Assign {
		if cid == id {
			cats.Assign[key] = ""
			delete(cats.OrigGroups, key)
		}
	}
	for key, cid := range cats.Titles {
		if cid == id {
			delete(cats.Titles, key)
		}
	}
	out := cats.Categories[:0]
	for _, c := range cats.Categories {
		if c.ID != id {
			out = append(out, c)
		}
	}
	cats.Categories = out
	if a.phone.catSel == id {
		a.phone.catSel = ""
	}
	a.phone.cats = cats
	a.phone.mu.Unlock()
	a.touchLibrary(true)
	a.applyFilter()
	a.invalidate()
	a.setStatus("已删除分类「"+name+"」，歌曲回到未归类（点「同步」写入手机）", false)
}

func (a *App) phoneSetCategoryVisible(id string, visible bool) {
	a.phone.mu.Lock()
	cats := a.phone.cats
	cat := cats.byID(id)
	if cat == nil {
		a.phone.mu.Unlock()
		return
	}
	cat.Visible = visible
	name := cat.Name
	a.phone.mu.Unlock()
	a.touchLibrary(true)
	a.invalidate()
	if visible {
		a.setStatus("分类「"+name+"」将在游戏里显示，点「同步」写入手机", false)
	} else {
		a.setStatus("分类「"+name+"」已隐藏（只在本地），点「同步」写入手机", false)
	}
}

// phoneAssignSong moves one song into a category ("" or categoryUncat means
// uncategorized). Like every other switch this is local until 同步.
func (a *App) phoneAssignSong(key, catID string) {
	a.phoneAssignSongs([]string{key}, catID)
}

// phoneAssignSongs is the batch form used by Shift-selection. It updates the
// whole mapping under one lock and filters once, so dragging a range does not
// rebuild the list after every row.
func (a *App) phoneAssignSongs(keys []string, catID string) {
	if len(keys) == 0 {
		return
	}
	if catID == categoryUncat {
		catID = ""
	}
	a.mu.Lock()
	songs := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	byKey := make(map[string]Song, len(songs))
	for _, s := range songs {
		byKey[s.Key] = s
	}

	a.phone.mu.Lock()
	cats := a.phone.cats
	cats.ensure()
	catName := ""
	if catID != "" {
		if cat := cats.byID(catID); cat != nil {
			catName = cat.Name
		}
	}
	changed := 0
	for _, key := range keys {
		song, ok := byKey[key]
		if !ok {
			continue
		}
		idKey := songCatKey(song)
		orig, hasOrig := cats.OrigGroups[idKey]
		if !hasOrig || orig == "" {
			orig = song.PackGroup
		}
		cats.OrigGroups[idKey] = orig
		cats.Assign[idKey] = catID
		if song.Remote != "" {
			// The remote key is only a bridge for files that were just copied
			// to the phone. Once a real song row is assigned, keep one entry
			// per song so the category counter does not double-count it.
			delete(cats.Assign, remoteCatKey(song.Remote))
		}
		if song.ID <= 0 && strings.TrimSpace(song.Title) != "" {
			cats.Titles[songTitleCatKey(song)] = catID
		}
		if song.DirPack && song.Remote != "" {
			cats.Packs[idKey] = path.Dir(song.Remote)
		} else if strings.HasSuffix(strings.ToLower(song.Remote), ".rb") {
			cats.Packs[idKey] = song.Remote
		}
		// Packs whose song id could not be read (built-in demo packs) are
		// matched by their packGroup; keep the local copy in step with the drag.
		if a.phone.lib != nil && song.ID <= 0 {
			if rec := a.phone.lib.songByRemote(song.Remote, song.DirPack); rec != nil {
				if catID != "" {
					rec.PackGroup = catName
				} else {
					rec.PackGroup = orig
				}
			}
		}
		changed++
	}
	a.phone.cats = cats
	a.phone.mu.Unlock()
	if changed == 0 {
		return
	}
	a.touchLibrary(true)
	a.mu.Lock()
	for i := range a.songs {
		song, ok := byKey[a.songs[i].Key]
		if !ok || song.ID > 0 {
			continue
		}
		if catID != "" {
			a.songs[i].PackGroup = catName
		} else {
			idKey := songCatKey(song)
			a.songs[i].PackGroup = cats.OrigGroups[idKey]
		}
	}
	a.mu.Unlock()
	a.applyFilter()
	a.invalidate()
	if len(keys) == 1 {
		song := byKey[keys[0]]
		if catName != "" {
			a.setStatus("已把「"+song.Title+"」放进「"+catName+"」（点「同步」写入手机）", false)
		} else {
			a.setStatus("已把「"+song.Title+"」移出分类（点「同步」写入手机）", false)
		}
		return
	}
	if catName != "" {
		a.setStatus(fmt.Sprintf("已把 %d 首放进「%s」（点「同步」写入手机）", changed, catName), false)
	} else {
		a.setStatus(fmt.Sprintf("已把 %d 首移出分类（点「同步」写入手机）", changed), false)
	}
}

// phoneGroupName is the label shown in the phone detail's 分组 row.
// songCatKey is the category-map key. Songs whose manifest has no numeric id
// (built-in demo packs and some loose .rb files) all report 0, so fall back to
// the pack key; otherwise every one of them would share the same category.
func songCatKey(s Song) string {
	if s.ID > 0 {
		return fmt.Sprint(s.ID)
	}
	return s.Key
}

// songTitleCatKey lets a loose .rb whose id cannot be parsed follow the phone
// copy of the same file. Local scan and phone scan produce different Key
// values, but the displayed title (usually the filename) is stable.
func songTitleCatKey(s Song) string {
	return "title:" + strings.ToLower(strings.TrimSpace(s.Title))
}

// remoteCatKey lets a category survive the gap between "file was just copied
// to the phone" and "the phone scan has not produced a local library row yet".
func remoteCatKey(remote string) string {
	return "remote:" + strings.TrimSuffix(strings.TrimSpace(remote), "/")
}

func (a *App) phoneGroupName(s Song) string {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	cats := a.phone.cats
	if id := cats.Assign[songCatKey(s)]; id != "" {
		if c := cats.byID(id); c != nil {
			return c.Name
		}
	}
	if s.Remote != "" {
		if id := cats.Assign[remoteCatKey(s.Remote)]; id != "" {
			if c := cats.byID(id); c != nil {
				return c.Name
			}
		}
	}
	if s.ID <= 0 {
		if id := cats.Titles[songTitleCatKey(s)]; id != "" {
			if c := cats.byID(id); c != nil {
				return c.Name
			}
		}
	}
	if s.PackGroup != "" {
		return s.PackGroup
	}
	return "未归类"
}

// phoneCycleGroup moves the selected song to the next local category. The
// change is local until 同步, matching drag-and-drop.
func (a *App) phoneCycleGroup(s Song) {
	a.phone.mu.Lock()
	cats := a.phone.cats
	cur := cats.Assign[songCatKey(s)]
	ids := []string{""}
	for _, c := range cats.Categories {
		ids = append(ids, c.ID)
	}
	a.phone.mu.Unlock()
	next := ids[0]
	for i, id := range ids {
		if id == cur {
			next = ids[(i+1)%len(ids)]
			break
		}
	}
	a.phoneAssignSong(s.Key, next)
}

func setPackHidden(exe, serial, pack string, hidden bool) error {
	if pack == "" {
		return nil
	}
	lower := strings.ToLower(pack)
	var cmd string
	if strings.HasSuffix(lower, ".rb") || strings.HasSuffix(lower, ".rb.hidden") {
		visible := strings.TrimSuffix(pack, ".hidden")
		hiddenPath := visible + ".hidden"
		if hidden {
			cmd = "if [ -e " + shellQuote(visible) + " ] && [ ! -e " + shellQuote(hiddenPath) + " ]; then mv -f " + shellQuote(visible) + " " + shellQuote(hiddenPath) + "; fi"
		} else {
			cmd = "if [ -e " + shellQuote(hiddenPath) + " ]; then mv -f " + shellQuote(hiddenPath) + " " + shellQuote(visible) + "; fi"
		}
	} else {
		dir := path.Dir(pack)
		base := path.Base(pack)
		visible := pack
		hiddenPath := path.Join(dir, "hidden-"+base)
		if strings.HasPrefix(base, "hidden-") {
			hiddenPath = pack
			visible = path.Join(dir, strings.TrimPrefix(base, "hidden-"))
		}
		if hidden {
			cmd = "rm -f " + shellQuote(path.Join(visible, ".hidden")) + "; if [ -e " + shellQuote(visible) + " ] && [ ! -e " + shellQuote(hiddenPath) + " ]; then mv -f " + shellQuote(visible) + " " + shellQuote(hiddenPath) + "; fi"
		} else {
			cmd = "rm -f " + shellQuote(path.Join(visible, ".hidden")) + "; if [ -e " + shellQuote(hiddenPath) + " ]; then mv -f " + shellQuote(hiddenPath) + " " + shellQuote(visible) + "; fi"
		}
	}
	// The game keeps its own pack index; callers clear it once after a batch.
	_, err := adbShell(exe, serial, cmd, 20*time.Second)
	return err
}

func clearPackIndex(exe, serial string) {
	_, _ = adbShell(exe, serial, "rm -f /sdcard/rb/packs.idx", 15*time.Second)
}

func readPackGroup(exe, serial, pack string) string {
	if pack == "" {
		return ""
	}
	data, err := adbCatBytes(exe, serial, path.Join(pack, "manifest.json"), 20*time.Second)
	if err != nil {
		return ""
	}
	var m dirPackManifest
	if json.Unmarshal(data, &m) != nil {
		return ""
	}
	return m.PackGroup
}

func setPackGroup(exe, serial, pack, group string) error {
	if pack == "" || !strings.HasPrefix(path.Base(pack), "rb-") && !strings.HasPrefix(path.Base(pack), "hidden-rb-") {
		return nil
	}
	manifest := path.Join(pack, "manifest.json")
	data, err := adbCatBytes(exe, serial, manifest, 20*time.Second)
	if err != nil {
		return err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	old, _ := obj["packGroup"].(string)
	if old == group {
		return nil
	}
	obj["packGroup"] = group
	out, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "rbmanifest-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	defer os.Remove(name)
	return adbPush(exe, serial, name, manifest)
}
