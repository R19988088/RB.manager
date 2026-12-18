package main

// The phone side of the library: connect over adb, find the game's music root,
// keep a folder index, pull packs on demand and read the score database.

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// rbPackage is the package the manager prefers. The repacked build moves the
// library to /sdcard/rb and uses com.dgbz.reflectbeat; the original package is
// still probed as a fallback so one executable can manage both.
var rbPackage = "com.dgbz.reflectbeat"

func rbPackageCandidates() []string {
	return []string{"com.dgbz.reflectbeat", "com.reflectbeat"}
}

// resolveRbPackage picks the installed package before any path candidates are
// built, so /sdcard/rb and the legacy Android/data paths are both reachable.
func resolveRbPackage(exe, serial string) string {
	for _, p := range rbPackageCandidates() {
		out, _ := adbShell(exe, serial, "pm path "+p, 15*time.Second)
		if strings.Contains(out, "package:") {
			return p
		}
	}
	return rbPackage
}

type phoneSong struct {
	Remote  string
	Rel     string
	Size    int64
	Mod     int64
	Cache   string
	Serial  string
	DirPack bool
	Song    *Song
	Err     string
}

type phoneNode struct {
	Rel    string
	Name   string
	Parent *phoneNode
	Dirs   []*phoneNode
	Songs  []*phoneSong
	Count  int
}

func (n *phoneNode) ensureDir(name string) *phoneNode {
	for _, d := range n.Dirs {
		if d.Name == name {
			return d
		}
	}
	rel := name
	if n.Rel != "" {
		rel = n.Rel + "/" + name
	}
	d := &phoneNode{Rel: rel, Name: name, Parent: n}
	n.Dirs = append(n.Dirs, d)
	return d
}

func (n *phoneNode) sortTree() {
	sort.Slice(n.Dirs, func(i, j int) bool { return strings.ToLower(n.Dirs[i].Name) < strings.ToLower(n.Dirs[j].Name) })
	sort.Slice(n.Songs, func(i, j int) bool { return strings.ToLower(n.Songs[i].Rel) < strings.ToLower(n.Songs[j].Rel) })
	for _, d := range n.Dirs {
		d.sortTree()
	}
	n.Count = len(n.Songs)
	for _, d := range n.Dirs {
		n.Count += d.Count
	}
}

func (n *phoneNode) find(rel string) *phoneNode {
	if rel == "" || rel == n.Rel {
		return n
	}
	for _, d := range n.Dirs {
		if d.Rel == rel {
			return d
		}
		if strings.HasPrefix(rel, d.Rel+"/") {
			return d.find(rel)
		}
	}
	return nil
}

type phoneState struct {
	mu sync.Mutex

	adbPath   string
	serial    string
	model     string
	connected bool
	installed bool
	busy      bool
	status    string
	lastErr   string

	root     string
	cur      string
	catSel   string
	cats     categoryFile
	lib      *localLibrary
	tree     *phoneNode
	byRemote map[string]*phoneSong

	// A drop straight onto a category first copies the packs to the phone,
	// then assigns the uploaded remote paths once the re-scan has indexed
	// them. Without this the new rows have no local key to attach to.
	uploadCat     string
	uploadRemotes []string

	scores      map[int]ScoreSet
	scoreSource string
	scoreErr    string
	scoreBusy   bool

	// favorites mirror favorite_song_ids from the game's own SharedPreferences.
	favs     map[string]bool
	favErr   string
	favBusy  bool
	favReady bool

	uiMode    bool
	uiBusy    bool
	uiStatus  string
	uiFetched int64
	uiLib     *uiLibrary

	audioKey  string
	audioPath string
	audioErr  string
	audioBusy bool

	cacheDir string
	pulling  map[string]bool
	// backfilling guards the one-shot manifest read that fills every local
	// record with its real title, artist and levels.
	backfilling bool
	gen         int
}

func newPhoneState() phoneState {
	return phoneState{
		byRemote: map[string]*phoneSong{},
		scores:   map[int]ScoreSet{},
		favs:     map[string]bool{},
		pulling:  map[string]bool{},
		cats:     newCategoryFile(),
	}
}

func (p *phoneState) setStatus(s string, err error) {
	p.mu.Lock()
	p.status = s
	if err != nil {
		p.lastErr = err.Error()
	} else {
		p.lastErr = ""
	}
	p.mu.Unlock()
}

func sanitizePathPart(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "device"
	}
	return b.String()
}

func phoneCacheDir(serial string) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "RBManager", "phone", sanitizePathPart(serial))
}

func phoneCacheFile(dir, remote string, size, mod int64) string {
	key := fmt.Sprintf("%s|%d|%d", remote, size, mod)
	sum := sha1.Sum([]byte(key))
	base := pathpkg.Base(remote)
	if len(base) > 90 {
		base = base[:90]
	}
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+"_"+sanitizePathPart(base))
}

func (a *App) phoneSnapshot() (connected, busy, installed bool, status, model, root, cur string) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.connected, a.phone.busy, a.phone.installed, a.phone.status, a.phone.model, a.phone.root, a.phone.cur
}

// applyPhoneUpdate runs on the UI thread after a background adb job posts.
func (a *App) applyPhoneUpdate() {
	a.phone.mu.Lock()
	nav, hasNav := a.phoneNavTo, a.phoneNav
	a.phoneNav = false
	connected := a.phone.connected
	a.phone.mu.Unlock()

	if hasNav && a.phoneMode {
		a.phoneEnterFolder(nav)
	}
	if a.phoneMode && connected != a.phoneLayout {
		a.phoneLayout = connected
		a.computeLayout()
		a.syncEditRects()
		a.refreshEditVisibility()
	}
	if s, ok := a.currentSong(); ok && s.DirPack {
		key, path, errMsg, busy := a.phoneAudioStatus()
		if key == s.Key {
			a.audioBusy = busy
			if path != "" && a.audioPath != path {
				a.audioPath = path
				a.audioLen = m4aDurationMs(path)
				a.audioErr = ""
			}
			if errMsg != "" {
				a.audioErr = errMsg
				a.audioBusy = false
			}
		}
	}
	if s, ok := a.currentSong(); ok && s.Phone && a.detailBusy {
		if st, err := os.Stat(s.Path); err == nil && st.Size() > 0 {
			a.loadSelection(true)
		}
	}
	a.invalidate()
}

func (a *App) phoneCurrentNode() *phoneNode {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.tree == nil {
		return nil
	}
	return a.phone.tree.find(a.phone.cur)
}

func (a *App) phoneDirs() []*phoneNode {
	n := a.phoneCurrentNode()
	if n == nil {
		return nil
	}
	out := append([]*phoneNode(nil), n.Dirs...)
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (a *App) phoneCur() string {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.cur
}

func (a *App) phoneHasParent() bool {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.cur != ""
}

func (a *App) phoneParent() string {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.cur == "" {
		return ""
	}
	parent := pathpkg.Dir(a.phone.cur)
	if parent == "." {
		return ""
	}
	return parent
}

func (a *App) phoneScoreFor(id int) (ScoreSet, bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	s, ok := a.phone.scores[id]
	return s, ok
}

func (a *App) phoneSongByRemote(remote string) *phoneSong {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.byRemote[remote]
}

func (a *App) phoneScoreStatus() (source, err string, busy bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.scoreSource, a.phone.scoreErr, a.phone.scoreBusy
}

func (a *App) phoneAudioStatus() (key, path, errMsg string, busy bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.audioKey, a.phone.audioPath, a.phone.audioErr, a.phone.audioBusy
}

// startPhoneAudio lazily copies the full song audio for a directory pack on
// selection. Covers are small enough to pull with metadata, but audio is not.
func (a *App) startPhoneAudio(s Song) {
	if s.AudioRemote == "" || s.AudioPath == "" {
		return
	}
	a.phone.mu.Lock()
	if a.phone.audioBusy && a.phone.audioKey == s.Key {
		a.phone.mu.Unlock()
		return
	}
	serial := a.phone.serial
	a.phone.audioKey = s.Key
	a.phone.audioPath = ""
	a.phone.audioErr = ""
	a.phone.audioBusy = true
	a.phone.mu.Unlock()

	a.audioBusy = true
	a.setStatus("正在读取手机音频…", false)

	go func() {
		exe := findAdb()
		errMsg := ""
		if exe == "" {
			errMsg = "未找到 adb.exe"
		} else if err := phoneCopyFile(exe, serial, s.AudioRemote, s.AudioPath); err != nil {
			errMsg = err.Error()
		}
		a.phone.mu.Lock()
		if a.phone.audioKey == s.Key {
			a.phone.audioBusy = false
			if errMsg == "" {
				a.phone.audioPath = s.AudioPath
				a.phone.audioErr = ""
			} else {
				a.phone.audioErr = errMsg
			}
		}
		a.phone.mu.Unlock()
		a.post(wmAppPhone)
	}()
}

// ---- device selection / connection ----

func (a *App) phoneRefreshDevices() {
	exe := findAdb()
	a.phone.mu.Lock()
	if a.phone.busy {
		a.phone.mu.Unlock()
		return
	}
	a.phone.busy = true
	a.phone.adbPath = exe
	a.phone.status = "正在检测 adb 设备…"
	a.phone.mu.Unlock()
	a.post(wmAppPhone)

	go func() {
		a.phone.mu.Lock()
		a.phone.busy = false
		a.phone.mu.Unlock()
		if exe == "" {
			a.phone.setStatus("未找到 adb.exe：请安装 Android SDK Platform Tools，或把 adb.exe 放到程序目录", fmt.Errorf("adb not found"))
			a.post(wmAppPhone)
			return
		}
		devs, err := adbDevices(exe)
		if err != nil {
			a.phone.setStatus("adb 启动失败："+err.Error(), err)
			a.post(wmAppPhone)
			return
		}
		var chosen *adbDevice
		var unauthorized string
		for i := range devs {
			d := &devs[i]
			if d.State == "device" {
				chosen = d
				break
			}
			if d.State == "unauthorized" {
				unauthorized = d.Serial
			}
		}
		if chosen == nil {
			if unauthorized != "" {
				a.phone.setStatus("手机未授权：请在手机上点「允许 USB 调试」后重试", fmt.Errorf("unauthorized"))
			} else {
				a.phone.setStatus("没有发现手机：请用 USB 连接并打开 USB 调试，或使用下面的无线连接", nil)
			}
			a.post(wmAppPhone)
			return
		}
		a.phone.mu.Lock()
		a.phone.serial = chosen.Serial
		a.phone.model = chosen.label()
		a.phone.busy = false
		a.phone.mu.Unlock()
		a.startPhoneScan()
	}()
}

func (a *App) phoneWirelessConnect(addr string) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		a.setStatus("请输入无线调试地址，例如 192.168.1.20:5555", true)
		return
	}
	if !strings.Contains(addr, ":") {
		a.setStatus("无线地址要带端口，例如 192.168.1.20:5555", true)
		return
	}
	exe := findAdb()
	if exe == "" {
		a.setStatus("未找到 adb.exe", true)
		return
	}
	a.phone.setStatus("正在连接 "+addr+"…", nil)
	a.post(wmAppPhone)
	go func() {
		msg, err := adbConnect(exe, addr)
		if err != nil {
			a.phone.setStatus("无线连接失败："+msg, err)
			a.post(wmAppPhone)
			return
		}
		a.phone.setStatus("已连接 "+addr+"，正在确认设备…", nil)
		a.post(wmAppPhone)
		devs, err := adbDevices(exe)
		if err != nil || len(devs) == 0 {
			a.phone.setStatus("无线连接成功，但设备列表里没有它，请重试", err)
			a.post(wmAppPhone)
			return
		}
		var pick *adbDevice
		for i := range devs {
			if devs[i].State == "device" {
				pick = &devs[i]
				if strings.HasPrefix(devs[i].Serial, addr) || devs[i].Serial == addr {
					break
				}
			}
		}
		if pick == nil {
			a.phone.setStatus("无线设备未授权或离线", fmt.Errorf("no device"))
			a.post(wmAppPhone)
			return
		}
		a.phone.mu.Lock()
		a.phone.serial = pick.Serial
		a.phone.model = pick.label()
		a.phone.mu.Unlock()
		a.startPhoneScan()
	}()
}

func (a *App) phoneWirelessPair(addr, code string) {
	addr = strings.TrimSpace(addr)
	code = strings.TrimSpace(code)
	if addr == "" || code == "" {
		a.setStatus("配对需要「IP:配对端口」和 6 位配对码", true)
		return
	}
	exe := findAdb()
	if exe == "" {
		a.setStatus("未找到 adb.exe", true)
		return
	}
	a.phone.setStatus("正在配对 "+addr+"…", nil)
	a.post(wmAppPhone)
	go func() {
		msg, err := adbPair(exe, addr, code)
		if err != nil {
			a.phone.setStatus("配对失败："+msg, err)
			a.post(wmAppPhone)
			return
		}
		a.phone.setStatus("配对成功。请回到无线调试页，把「IP:端口」填到上面的连接框再点连接", nil)
		a.post(wmAppPhone)
	}()
}

func (a *App) phoneDisconnect() {
	exe := findAdb()
	a.phone.mu.Lock()
	serial := a.phone.serial
	a.phone.mu.Unlock()
	if exe != "" && strings.Contains(serial, ":") {
		go adbRun(exe, 10*time.Second, "disconnect", serial)
	}
	a.phone.mu.Lock()
	a.phone.connected = false
	a.phone.installed = false
	a.phone.serial = ""
	a.phone.model = ""
	a.phone.root = ""
	a.phone.cur = ""
	a.phone.catSel = ""
	a.phone.tree = nil
	a.phone.byRemote = map[string]*phoneSong{}
	a.phone.scores = map[int]ScoreSet{}
	a.phone.scoreSource = ""
	a.phone.scoreErr = ""
	a.phone.busy = false
	a.phone.gen++
	local := a.phone.lib != nil && len(a.phone.lib.Songs) > 0
	if local {
		// The local copy stays: the shelf keeps working without the cable.
		a.phone.cats = a.phone.lib.Cats
		a.phone.status = "已断开 · 正在看本地曲库"
	} else {
		a.phone.cats = newCategoryFile()
		a.phone.status = "已断开。可重新用 USB 或无线连接"
	}
	a.phone.mu.Unlock()
	a.phoneMode = true
	a.rebuildLayout()
	if local {
		a.showLocalLibrary()
	}
	a.invalidate()
}

// showLocalLibrary paints the phone shelf from the local copy, so the list and
// its switches are usable while the phone is unplugged.
func (a *App) showLocalLibrary() {
	a.phone.mu.Lock()
	lib := a.phone.lib
	if lib == nil {
		a.phone.mu.Unlock()
		return
	}
	a.phone.cats = lib.Cats
	tree := a.localPhoneTree(lib)
	a.phone.tree = tree
	a.phone.byRemote = map[string]*phoneSong{}
	for _, ps := range allPhoneSongs(tree) {
		a.phone.byRemote[ps.Remote] = ps
	}
	a.phone.cur = ""
	a.phone.mu.Unlock()
	a.phoneEnterFolder("")
}

// ---- scan library ----

func (a *App) startPhoneScan() {
	exe := findAdb()
	a.phone.mu.Lock()
	if exe == "" {
		a.phone.busy = false
		a.phone.status = "未找到 adb.exe"
		a.phone.mu.Unlock()
		a.post(wmAppPhone)
		return
	}
	serial := a.phone.serial
	model := a.phone.model
	a.phone.busy = true
	a.phone.status = "正在确认游戏与曲库…"
	a.phone.gen++
	gen := a.phone.gen
	a.phone.mu.Unlock()
	a.post(wmAppPhone)

	go func() {
		rbPackage = resolveRbPackage(exe, serial)
		pkgOut, _ := adbShell(exe, serial, "pm path "+rbPackage, 20*time.Second)
		installed := strings.Contains(pkgOut, "package:")
		if model == "" {
			if m, err := adbShell(exe, serial, "getprop ro.product.model", 10*time.Second); err == nil {
				model = strings.TrimSpace(m)
			}
		}
		go a.loadPhoneScores(exe, serial, gen)

		var paths []string
		var root string
		if installed {
			candidates := []string{
				"/sdcard/rb/songs",
				"/sdcard/rb",
				"/sdcard/Android/data/" + rbPackage + "/files",
				"/sdcard/Android/data/" + rbPackage,
				"/storage/emulated/0/Android/data/" + rbPackage + "/files",
				"/storage/emulated/0/Android/data/" + rbPackage,
				"/sdcard/ReflecBeat",
				"/sdcard/reflectbeat",
				"/sdcard/RB",
				"/sdcard/动感弹珠",
				"/sdcard/Games/ReflecBeat",
				"/sdcard/Games/reflectbeat",
			}
			best := 0
			for _, c := range candidates {
				found, err := adbListFiles(exe, serial, c, 45*time.Second)
				if err != nil || len(found) == 0 {
					continue
				}
				if len(found) > best {
					best = len(found)
					root = c
					paths = found
				}
				// The repacked build has one canonical library root. Prefer it
				// over /sdcard/rb, which also contains imported/ and packs.idx.
				if c == "/sdcard/rb/songs" {
					break
				}
			}
		}
		if len(paths) == 0 {
			// The library may live in the app's private data. run-as works for
			// debuggable builds; su covers rooted devices.
			cmd := "run-as " + rbPackage + " sh -c " + shellQuote(`find . -type f -name '*.rb' 2>/dev/null | head -n 4000`)
			out, err := adbShell(exe, serial, cmd, 45*time.Second)
			if err == nil {
				for _, line := range strings.Split(out, "\n") {
					line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
					line = strings.TrimPrefix(line, "./")
					if line != "" && strings.HasSuffix(strings.ToLower(line), ".rb") {
						paths = append(paths, "/data/data/"+rbPackage+"/"+line)
					}
				}
				if len(paths) > 0 {
					root = "/data/data/" + rbPackage
				}
			}
		}
		if len(paths) == 0 {
			// Last resort: a shallow scan of shared storage. This catches builds
			// that put the library in a custom folder.
			out, _ := adbShell(exe, serial, `find /sdcard -maxdepth 4 -type f -name '*.rb' 2>/dev/null | head -n 4000`, 60*time.Second)
			for _, line := range strings.Split(out, "\n") {
				line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
				if strings.HasPrefix(line, "/") {
					paths = append(paths, line)
				}
			}
			if len(paths) > 0 {
				root = commonRoot(paths)
			}
		}

		if len(paths) == 0 {
			a.phone.mu.Lock()
			if a.phone.gen == gen {
				a.phone.busy = false
				a.phone.installed = installed
				a.phone.model = model
				a.phone.connected = true
				if installed {
					a.phone.status = "已连接 · 正在从游戏界面读取曲库与成绩…"
				} else {
					a.phone.status = "手机上没有安装 " + rbPackage
				}
			}
			a.phone.mu.Unlock()
			a.post(wmAppPhone)

			if !installed {
				return
			}
			// Retail builds keep packs.idx / history.idx in the app's private
			// files directory, which plain adb cannot read. Use the last UI
			// snapshot immediately, then refresh it from the game screen.
			if lib := loadUILibrary(serial); lib != nil {
				a.applyUILibrary(lib, model)
			}
			a.startPhoneUIScan()
			return
		}

		var statPaths []string
		for _, p := range paths {
			if !strings.HasPrefix(p, "/data/data/") {
				statPaths = append(statPaths, p)
			}
		}
		stat := adbStatBatch(exe, serial, statPaths)
		dir := phoneCacheDir(serial)
		tree := buildPhoneTree(root, paths, stat, dir, serial)
		// The list, the categories and both switches belong to this computer.
		// The phone only seeds them the first time and then gets merged in.
		phoneCats := categoryFile{}
		if loadLocalLibrary(serial) == nil {
			phoneCats = loadCategories(exe, serial)
		}
		lib, seeded, added := a.ensureLocalLibrary(serial, model, root, tree, phoneCats)
		if !lib.Cats.Initialized {
			// The groups already written in the manifests are the best
			// categories a local copy can start from.
			if seededCats, entries, _, err := importGameGroups(exe, serial, lib.Cats); err == nil {
				lib.Cats = seededCats
				fillLocalGroupsOn(lib, entries)
				_ = lib.save()
			}
		}
		cats := lib.Cats

		a.phone.mu.Lock()
		if a.phone.gen != gen {
			a.phone.mu.Unlock()
			return
		}
		cur := a.phone.cur
		if tree.find(cur) == nil {
			cur = ""
		}
		a.phone.connected = true
		a.phone.installed = installed
		a.phone.model = model
		a.phone.root = root
		a.phone.tree = tree
		a.phone.lib = lib
		a.phone.byRemote = map[string]*phoneSong{}
		for _, ps := range allPhoneSongs(tree) {
			a.phone.byRemote[ps.Remote] = ps
		}
		// Files dropped directly on a category were copied here just before
		// this scan. Attach the freshly indexed remote paths to that category
		// so they do not fall back to 未归类.
		dropCat := a.phone.uploadCat
		dropRemotes := append([]string(nil), a.phone.uploadRemotes...)
		a.phone.uploadCat = ""
		a.phone.uploadRemotes = nil
		if dropCat != "" && len(dropRemotes) > 0 {
			cats.ensure()
			for _, r := range dropRemotes {
				r = strings.TrimSuffix(r, "/")
				cats.Assign[remoteCatKey(r)] = dropCat
				for remote := range a.phone.byRemote {
					if remote == r || strings.HasPrefix(remote, r+"/") {
						cats.Assign[remoteCatKey(remote)] = dropCat
					}
				}
			}
			lib.Cats = cats
			if err := lib.save(); err != nil {
				a.phone.lastErr = err.Error()
			}
		}
		a.phone.cur = cur
		a.phone.catSel = ""
		a.phone.cats = cats
		a.phone.busy = false
		switch {
		case seeded:
			a.phone.status = fmt.Sprintf("已连接 · %s · 本地没有曲库，已从手机取回 %d 首", model, tree.Count)
		case added > 0:
			a.phone.status = fmt.Sprintf("已连接 · %s · 本地曲库 %d 首（新增 %d）", model, tree.Count, added)
		default:
			a.phone.status = fmt.Sprintf("已连接 · %s · 本地曲库 %d 首", model, tree.Count)
		}
		a.phone.cacheDir = dir
		a.phone.mu.Unlock()

		a.post(wmAppPhone)
		a.requestPhoneFolder(cur)
		// Titles and levels live in the manifests; read them once so the local
		// library stays readable after the phone is unplugged.
		go a.backfillPhoneMeta()
	}()
}

func commonRoot(paths []string) string {
	if len(paths) == 0 {
		return "/sdcard"
	}
	dirs := strings.Split(pathpkg.Dir(paths[0]), "/")
	for _, p := range paths[1:] {
		parts := strings.Split(pathpkg.Dir(p), "/")
		n := 0
		for n < len(dirs) && n < len(parts) && dirs[n] == parts[n] {
			n++
		}
		dirs = dirs[:n]
	}
	root := strings.Join(dirs, "/")
	if root == "" {
		root = "/"
	}
	return root
}

func buildPhoneTree(root string, paths []string, stat map[string][2]int64, dir, serial string) *phoneNode {
	tree := &phoneNode{Rel: "", Name: "全部曲目"}
	root = strings.TrimSuffix(root, "/")
	for _, p := range paths {
		rel := strings.TrimPrefix(p, root)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			continue
		}
		dirPack := strings.EqualFold(pathpkg.Base(p), "manifest.json")
		if dirPack {
			// One directory-shaped pack is one song. Keep it directly under
			// the library root instead of exposing manifest.json as a file or
			// every hash directory as a folder.
			rel = pathpkg.Base(pathpkg.Dir(p))
		}
		dirRel := pathpkg.Dir(rel)
		if dirRel == "." {
			dirRel = ""
		}
		node := tree
		if dirRel != "" {
			for _, part := range strings.Split(dirRel, "/") {
				node = node.ensureDir(part)
			}
		}
		size, mod := int64(0), int64(0)
		if v, ok := stat[p]; ok {
			size, mod = v[0], v[1]
		}
		ps := &phoneSong{
			Remote:  p,
			Rel:     rel,
			Size:    size,
			Mod:     mod,
			Serial:  serial,
			Cache:   phoneCacheFile(dir, p, size, mod),
			DirPack: dirPack,
		}
		node.Songs = append(node.Songs, ps)
	}
	tree.sortTree()
	return tree
}

func allPhoneSongs(n *phoneNode) []*phoneSong {
	if n == nil {
		return nil
	}
	out := append([]*phoneSong(nil), n.Songs...)
	for _, d := range n.Dirs {
		out = append(out, allPhoneSongs(d)...)
	}
	return out
}

// ---- folder navigation ----

func (a *App) phoneEnterFolder(rel string) {
	a.phone.mu.Lock()
	if a.phone.tree == nil {
		a.phone.mu.Unlock()
		return
	}
	node := a.phone.tree.find(rel)
	if node == nil {
		node = a.phone.tree
		rel = ""
	}
	a.phone.cur = rel
	packGroups := map[string]string{}
	for k, v := range a.phone.cats.PackGroups {
		packGroups[k] = v
	}
	a.phone.mu.Unlock()

	var songs []Song
	psList := node.Songs
	if rel == "" {
		psList = allPhoneSongs(node)
	}
	for _, ps := range psList {
		s := Song{
			Key:      "phone:" + ps.Remote,
			Path:     ps.Cache,
			Remote:   ps.Remote,
			Phone:    true,
			DirPack:  ps.DirPack,
			FileName: pathpkg.Base(ps.Remote),
			Pack:     node.Name,
			Size:     ps.Size,
			Mod:      ps.Mod,
		}
		if ps.DirPack {
			s.FileName = pathpkg.Base(pathpkg.Dir(ps.Remote))
			s.Title = s.FileName
		}
		if ps.Song != nil {
			s = *ps.Song
		}
		if s.PackGroup == "" && ps.DirPack {
			// The manifest may not have been pulled yet; the category import
			// already recorded this pack's game group by path, so category
			// filtering works before the manifest arrives.
			if g := packGroups[pathpkg.Dir(ps.Remote)]; g != "" {
				s.PackGroup = g
				s.Pack = g
			}
		}
		if ps.Song == nil {
			if !ps.DirPack {
				base := strings.TrimSuffix(pathpkg.Base(ps.Remote), pathpkg.Ext(ps.Remote))
				s.Title = base
				if id := scoreIDFromText(base); id > 0 {
					s.ID = id
				}
			}
			if st, err := os.Stat(ps.Cache); err == nil && st.Size() > 0 {
				s.Size = st.Size()
			}
		}
		songs = append(songs, s)
	}
	sort.SliceStable(songs, func(i, j int) bool {
		if songs[i].ID != songs[j].ID && songs[i].ID > 0 && songs[j].ID > 0 {
			return songs[i].ID < songs[j].ID
		}
		return strings.ToLower(songs[i].FileName) < strings.ToLower(songs[j].FileName)
	})

	a.mu.Lock()
	a.songs = songs
	a.mu.Unlock()
	a.sel = 0
	a.selKey = ""
	a.scroll = 0
	a.scrollTarget = 0
	a.applyFilter()
	a.invalidate()
}

func (a *App) phoneGoUp() {
	if !a.phoneHasParent() {
		return
	}
	a.phoneEnterFolder(a.phoneParent())
}

// requestPhoneFolder asks the UI thread to switch folders; background scan
// goroutines must not touch the library directly.
func (a *App) requestPhoneFolder(rel string) {
	a.phone.mu.Lock()
	a.phoneNavTo = rel
	a.phoneNav = true
	a.phone.mu.Unlock()
	a.post(wmAppPhone)
}

func (a *App) phoneCreateFolder(name string) {
	name = strings.TrimSpace(name)
	if !validFolderName(name) {
		a.setStatus("文件夹名只能包含文字、数字、空格和 - _ . ( )，不能有 / \\ : * ? \" < > |", true)
		return
	}
	a.phone.mu.Lock()
	root, cur, serial := a.phone.root, a.phone.cur, a.phone.serial
	connected := a.phone.connected
	a.phone.mu.Unlock()
	if !connected || root == "" {
		a.setStatus("手机还没有连接", true)
		return
	}
	rel := name
	if cur != "" {
		rel = cur + "/" + name
	}
	remote := strings.TrimSuffix(root, "/") + "/" + rel
	internal := strings.HasPrefix(root, "/data/data/")
	exe := findAdb()
	a.setStatus("正在手机里创建文件夹…", false)
	go func() {
		cmd := "mkdir -p " + shellQuote(remote)
		if internal {
			cmd = "run-as " + rbPackage + " mkdir -p " + shellQuote(rel)
		}
		if _, err := adbShell(exe, serial, cmd, 20*time.Second); err != nil {
			a.setStatus("创建失败："+err.Error(), true)
			a.post(wmAppPhone)
			return
		}
		a.phone.mu.Lock()
		if a.phone.tree != nil {
			node := a.phone.tree
			if cur != "" {
				if n := a.phone.tree.find(cur); n != nil {
					node = n
				}
			}
			if node.find(rel) == nil {
				d := node.ensureDir(name)
				d.Rel = rel
				a.phone.tree.sortTree()
			}
		}
		a.phone.mu.Unlock()
		a.setStatus("已创建文件夹「"+name+"」", false)
		a.post(wmAppPhone)
		a.requestPhoneFolder(rel)
	}()
}

func validFolderName(s string) bool {
	if s == "" || s == "." || s == ".." || len([]rune(s)) > 60 {
		return false
	}
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return false
		}
	}
	return true
}

func phoneImportRoot(root string) string {
	root = strings.TrimSuffix(root, "/")
	if pathpkg.Base(root) == "songs" {
		root = pathpkg.Dir(root)
	}
	return root
}

func phonePackTargetNames(local, hash string) []string {
	switch strings.ToLower(filepath.Ext(local)) {
	case ".rbz":
		return []string{"rbz-" + hash}
	case ".osz":
		return []string{"osz-" + hash}
	case ".zip":
		// A zip containing an RB+ pack becomes rb-*, a zip containing an RBZ
		// pack becomes rbz-*; accept either.
		return []string{"rb-" + hash, "rbz-" + hash}
	default:
		return []string{"rb-" + hash}
	}
}

// phoneBatchImportPacks imports packs in one game launch. The game's
// AutoImport reads loose *.rb files from /sdcard/rb when MainActivity starts,
// so pushing all of them first and restarting once is much cheaper than
// sending one VIEW intent per file and waiting for each conversion.
func phoneBatchImportPacks(exe, serial, root string, locals []string) ([]string, int, string) {
	importRoot := phoneImportRoot(root)
	if _, err := adbShell(exe, serial, "mkdir -p "+shellQuote(importRoot), 20*time.Second); err != nil {
		return nil, len(locals), err.Error()
	}
	type pendingPack struct {
		local   string
		base    string
		targets []string
	}
	var pending []pendingPack
	var done []string
	failed := 0
	lastErr := ""
	seen := map[string]bool{}
	for _, local := range locals {
		hash, err := phonePackHash(local)
		if err != nil {
			failed++
			lastErr = filepath.Base(local) + "：" + err.Error()
			continue
		}
		targetNames := phonePackTargetNames(local, hash)
		target := strings.TrimSuffix(root, "/") + "/" + targetNames[0]
		if seen[target] {
			continue
		}
		seen[target] = true
		found := false
		for _, name := range targetNames {
			probe := strings.TrimSuffix(root, "/") + "/" + name
			if out, _ := adbShell(exe, serial, "test -d "+shellQuote(probe)+" && echo yes", 15*time.Second); strings.Contains(out, "yes") {
				done = append(done, probe)
				found = true
				break
			}
		}
		if found {
			continue
		}
		base := filepath.Base(local)
		if err := adbPush(exe, serial, local, importRoot+"/"+base); err != nil {
			failed++
			lastErr = base + "：" + err.Error()
			continue
		}
		pending = append(pending, pendingPack{local: local, base: base, targets: targetNames})
	}
	if len(pending) == 0 {
		return done, failed, lastErr
	}
	// One restart for the whole batch. AutoImport sends all discovered files
	// through the game's normal converter without any per-file adb call.
	_, _ = adbShell(exe, serial, "am force-stop "+rbPackage, 20*time.Second)
	if _, err := adbShell(exe, serial, "am start -n "+rbPackage+"/com.reflectbeat.MainActivity", 30*time.Second); err != nil {
		return done, failed + len(pending), err.Error()
	}
	deadline := time.Now().Add(6 * time.Minute)
	for time.Now().Before(deadline) && len(pending) > 0 {
		time.Sleep(time.Second)
		set := phonePackDirSet(exe, serial, root)
		var rest []pendingPack
		for _, p := range pending {
			hit := ""
			for _, name := range p.targets {
				if set[name] {
					hit = name
					break
				}
			}
			if hit != "" {
				done = append(done, strings.TrimSuffix(root, "/")+"/"+hit)
				_, _ = adbShell(exe, serial, "rm -f "+shellQuote(importRoot+"/"+p.base), 20*time.Second)
			} else {
				rest = append(rest, p)
			}
		}
		pending = rest
	}
	if len(pending) > 0 {
		failed += len(pending)
		lastErr = fmt.Sprintf("%d 首未在 6 分钟内完成，游戏下次启动会继续导入", len(pending))
	}
	return done, failed, lastErr
}

func phoneIsPackFile(local string) bool {
	switch strings.ToLower(filepath.Ext(local)) {
	case ".rb", ".rbz", ".osz", ".zip":
		return true
	}
	return false
}

func phonePackDirSet(exe, serial, root string) map[string]bool {
	out, _ := adbShell(exe, serial, "ls -1 "+shellQuote(root)+" 2>/dev/null", 20*time.Second)
	set := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(name, "rb-") || strings.HasPrefix(name, "rbz-") || strings.HasPrefix(name, "osz-") {
			set[name] = true
		}
	}
	return set
}

// phonePackHash is also the imported directory name: the game writes
// songs/rb-<sha256 of the source .rb>, so an existing hash means this exact
// pack was imported before and can be skipped.
func phonePackHash(local string) (string, error) {
	f, err := os.Open(local)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// phoneUploadPaths copies dropped files or folders into the phone folder that
// is currently open in the library browser. A dropped folder is pushed as a
// new subfolder; individual files keep their names.
func (a *App) phoneUploadPaths(paths []string) {
	a.phoneUploadPathsToCategory(paths, "")
}

// phoneUploadPathsToCategory copies loose packs to the phone and remembers
// which category they were dropped on. startPhoneScan applies the assignment
// after the new remote paths have been indexed.
func (a *App) phoneUploadPathsToCategory(paths []string, catID string) {
	a.phone.mu.Lock()
	a.phone.uploadCat = ""
	a.phone.uploadRemotes = nil
	root, cur, serial := a.phone.root, a.phone.cur, a.phone.serial
	connected := a.phone.connected
	a.phone.mu.Unlock()
	if !connected || root == "" {
		a.setStatus("手机还没有连接", true)
		return
	}
	if strings.HasPrefix(root, "/data/data/") {
		a.setStatus("当前是应用私有曲库，不能直接拖入；请使用 /sdcard/rb/songs", true)
		return
	}

	remoteDir := strings.TrimSuffix(root, "/")
	if cur != "" {
		remoteDir += "/" + cur
	}
	var items []string
	var skipped int
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && (st.Mode().IsRegular() || st.IsDir()) {
			items = append(items, p)
		} else {
			skipped++
		}
	}
	if len(items) == 0 {
		a.setStatus("没有可上传的文件", true)
		return
	}

	a.setStatus(fmt.Sprintf("正在上传 %d 个文件到手机…", len(items)), false)
	go func() {
		exe := findAdb()
		if exe == "" {
			a.setStatus("未找到 adb.exe", true)
			return
		}
		if _, err := adbShell(exe, serial, "mkdir -p "+shellQuote(remoteDir), 20*time.Second); err != nil {
			a.setStatus("无法创建手机目录："+err.Error(), true)
			return
		}
		ok, imported, failed := 0, 0, 0
		lastErr := ""
		var uploaded []string
		var packs, others []string
		for _, local := range items {
			if st, err := os.Stat(local); err == nil && !st.IsDir() && phoneIsPackFile(local) {
				packs = append(packs, local)
			} else {
				others = append(others, local)
			}
		}
		if len(packs) > 0 {
			newDirs, fail, ierr := phoneBatchImportPacks(exe, serial, root, packs)
			imported += len(newDirs)
			ok += len(newDirs)
			uploaded = append(uploaded, newDirs...)
			failed += fail
			if ierr != "" {
				lastErr = ierr
			}
		}
		for _, local := range others {
			st, err := os.Stat(local)
			base := filepath.Base(local)
			remote := remoteDir + "/" + base
			if err == nil && st.IsDir() {
				// Trailing slash tells adb to create <remoteDir>/<folder>.
				remote = remoteDir + "/"
			}
			if err := adbPush(exe, serial, local, remote); err != nil {
				failed++
				lastErr = err.Error()
				continue
			}
			ok++
			uploaded = append(uploaded, remoteDir+"/"+base)
		}
		msg := fmt.Sprintf("已处理 %d 个文件到手机", ok)
		if imported > 0 {
			msg = fmt.Sprintf("已导入 %d 首到手机曲库", imported)
			if ok > imported {
				msg += fmt.Sprintf("，另上传 %d 个文件", ok-imported)
			}
		}
		if skipped > 0 {
			msg += fmt.Sprintf("，跳过 %d 个", skipped)
		}
		if failed > 0 {
			msg += fmt.Sprintf("，%d 个失败", failed)
			if lastErr != "" {
				msg += "：" + lastErr
			}
			a.setStatus(msg, true)
		} else {
			a.setStatus(msg, false)
		}
		// Re-scan so the dropped packs appear in the current folder without
		// forcing the user to leave and reopen it.
		a.phone.mu.Lock()
		a.phone.uploadCat = catID
		a.phone.uploadRemotes = uploaded
		a.phone.mu.Unlock()
		a.startPhoneScan()
		// 导入到手机曲库的这批曲包，也顺手把解密后的谱面存一份到本地。
		if len(packs) > 0 {
			gen := atomic.AddInt32(&a.chartExportGen, 1)
			go func(list []string, gen int32) {
				var refs []pkgRef
				for _, p := range list {
					if rs, err := collectRefs(p, func(int) {}); err == nil {
						refs = append(refs, rs...)
					}
				}
				if len(refs) > 0 {
					a.autoExportCharts(gen, refs)
				}
			}(packs, gen)
		}
	}()
}

// ---- metadata pull ----

var (
	phonePullCh   = make(chan *phoneSong, 128)
	phonePullOnce sync.Once
)

func (a *App) startPhonePullers() {
	phonePullOnce.Do(func() {
		for i := 0; i < 2; i++ {
			go func() {
				for ps := range phonePullCh {
					a.pullPhoneSong(ps)
				}
			}()
		}
	})
}

func (a *App) enqueuePhoneSong(ps *phoneSong) {
	if ps == nil || ps.Remote == "" {
		return
	}
	a.startPhonePullers()
	a.phone.mu.Lock()
	if ps.Song != nil || a.phone.pulling[ps.Remote] {
		a.phone.mu.Unlock()
		return
	}
	a.phone.pulling[ps.Remote] = true
	a.phone.mu.Unlock()
	select {
	case phonePullCh <- ps:
	default:
		a.phone.mu.Lock()
		delete(a.phone.pulling, ps.Remote)
		a.phone.mu.Unlock()
	}
}

func (a *App) ensurePhoneMetaVisible() {
	a.mu.Lock()
	songs := append([]Song(nil), a.songs...)
	filtered := append([]int(nil), a.filtered...)
	a.mu.Unlock()
	if len(filtered) == 0 {
		return
	}
	start := int(a.scroll / 64)
	end := start + int(a.layout.list.H/64) + 3
	if start < 0 {
		start = 0
	}
	if end > len(filtered) {
		end = len(filtered)
	}

	a.phone.mu.Lock()
	if !a.phone.connected || a.phone.tree == nil {
		a.phone.mu.Unlock()
		return
	}
	var queue []*phoneSong
	for i := start; i < end; i++ {
		idx := filtered[i]
		if idx < 0 || idx >= len(songs) {
			continue
		}
		s := songs[idx]
		if !s.Phone || s.Remote == "" {
			continue
		}
		if ps := a.phone.byRemote[s.Remote]; ps != nil {
			queue = append(queue, ps)
		}
	}
	a.phone.mu.Unlock()
	for _, ps := range queue {
		a.enqueuePhoneSong(ps)
	}
}

func (a *App) pullPhoneSong(ps *phoneSong) {
	exe := findAdb()
	errMsg := ""
	if exe == "" {
		errMsg = "未找到 adb.exe"
	} else {
		if st, err := os.Stat(ps.Cache); err != nil || st.Size() == 0 {
			if err := phoneCopyFile(exe, ps.Serial, ps.Remote, ps.Cache); err != nil {
				errMsg = err.Error()
			}
		}
	}
	var song *Song
	if errMsg == "" {
		if ps.DirPack {
			s, err := songFromDirManifest(ps)
			if err != nil {
				errMsg = err.Error()
			} else {
				song = &s
			}
		} else {
			ref := pkgRef{Path: ps.Cache, Size: ps.Size, Mod: ps.Mod}
			s := loadSong(ref)
			s.Key = "phone:" + ps.Remote
			s.Path = ps.Cache
			s.Remote = ps.Remote
			s.Phone = true
			s.Pack = pathpkg.Base(pathpkg.Dir(ps.Rel))
			if s.Pack == "." || s.Pack == "" {
				s.Pack = "全部曲目"
			}
			if s.Title == "" {
				s.Title = strings.TrimSuffix(pathpkg.Base(ps.Remote), pathpkg.Ext(ps.Remote))
			}
			if s.Err != "" {
				errMsg = s.Err
			}
			song = &s
		}
	}
	if song != nil && song.CoverRemote != "" && exe != "" {
		if st, err := os.Stat(song.CoverPath); err != nil || st.Size() == 0 {
			// A missing jacket only costs the thumbnail; metadata and scores
			// remain usable.
			_ = phoneCopyFile(exe, ps.Serial, song.CoverRemote, song.CoverPath)
		}
	}
	a.phone.mu.Lock()
	ps.Song = song
	ps.Err = errMsg
	delete(a.phone.pulling, ps.Remote)
	// Whatever the pack told us is worth keeping on this computer: the local
	// copy is what the list shows when the phone is not around.
	if song != nil && errMsg == "" {
		if lib := a.phone.lib; lib != nil {
			if rec := lib.songByRemote(song.Remote, song.DirPack); rec != nil {
				fillLocalSong(rec, song)
				if rec.OrigGroup == "" && rec.PackGroup != "" {
					rec.OrigGroup = rec.PackGroup
				}
				_ = lib.save()
			}
		}
	}
	a.phone.mu.Unlock()

	if song != nil {
		a.mu.Lock()
		for i := range a.songs {
			if a.songs[i].Key == song.Key {
				a.songs[i] = *song
				break
			}
		}
		a.mu.Unlock()
	}
	a.post(wmAppPhone)
}

// dirPackManifest is the subset of manifest.json the manager needs. The
// repacked game stores imported songs as directories, not .rb archives.
type dirPackManifest struct {
	Artist      string `json:"artist"`
	Title       string `json:"title"`
	Kana        string `json:"titleKana"`
	Roman       string `json:"titleRoman"`
	ArtistKana  string `json:"artistKana"`
	ArtistRoman string `json:"artistRoman"`
	BaseBPM     int    `json:"baseBpm"`
	SongID      string `json:"songId"`
	PackGroup   string `json:"packGroup"`
	AudioFile   string `json:"audioFile"`
	Jacket      string `json:"jacketFile"`
	Charts      []struct {
		Difficulty string `json:"difficulty"`
		Level      int    `json:"level"`
		AudioFile  string `json:"audioFile"`
	} `json:"charts"`
}

// metaBlock is one manifest read back from the phone.
type metaBlock struct {
	remote string
	data   []byte
}

// splitMetaBlocks cuts the "@@F:path ... @@E" stream back into manifests.
func splitMetaBlocks(out string) []metaBlock {
	var blocks []metaBlock
	var cur *metaBlock
	var buf strings.Builder
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(line, "@@F:"):
			cur = &metaBlock{remote: strings.TrimPrefix(line, "@@F:")}
			buf.Reset()
		case line == "@@E":
			if cur != nil {
				cur.data = []byte(buf.String())
				blocks = append(blocks, *cur)
				cur = nil
			}
		default:
			if cur != nil {
				buf.WriteString(line)
				buf.WriteString("\n")
			}
		}
	}
	return blocks
}

// backfillPhoneMeta reads every pack manifest in a single adb round trip and
// stores it in the local library, so the list keeps real titles, artists and
// levels once the phone is unplugged. Jackets stay on the lazy puller.
func (a *App) backfillPhoneMeta() {
	a.phone.mu.Lock()
	if a.phone.backfilling || !a.phone.connected || a.phone.root == "" {
		a.phone.mu.Unlock()
		return
	}
	lib := a.phone.lib
	if lib == nil {
		a.phone.mu.Unlock()
		return
	}
	need := 0
	for i := range lib.Songs {
		rec := &lib.Songs[i]
		if rec.OnPhone && rec.DirPack && rec.Title == "" {
			need++
		}
	}
	if need == 0 {
		a.phone.mu.Unlock()
		return
	}
	a.phone.backfilling = true
	serial, root, gen := a.phone.serial, a.phone.root, a.phone.gen
	a.phone.mu.Unlock()
	defer func() {
		a.phone.mu.Lock()
		a.phone.backfilling = false
		a.phone.mu.Unlock()
	}()

	exe := findAdb()
	if exe == "" {
		return
	}
	root = strings.TrimSuffix(root, "/")
	// The glob has to stay unquoted, otherwise the shell hands us the literal
	// pattern instead of the 350 manifests. Device paths never contain spaces.
	cmd := "for f in " + root + "/*/manifest.json " + root + "/hidden-*/manifest.json" +
		"; do [ -f \"$f\" ] || continue; echo @@F:$f; cat \"$f\"; echo; echo @@E; done"
	out, err := adbShell(exe, serial, cmd, 120*time.Second)
	if err != nil {
		return
	}
	blocks := splitMetaBlocks(out)
	if len(blocks) == 0 {
		return
	}

	dir := phoneCacheDir(serial)
	filled := 0
	updated := map[string]Song{}
	a.phone.mu.Lock()
	if a.phone.gen != gen || a.phone.lib == nil {
		a.phone.mu.Unlock()
		return
	}
	lib = a.phone.lib
	for _, b := range blocks {
		rec := lib.songByRemote(b.remote, true)
		if rec == nil || rec.Title != "" {
			continue
		}
		cache := phoneCacheFile(dir, rec.Remote, rec.Size, rec.Mod)
		if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
			continue
		}
		if err := os.WriteFile(cache, b.data, 0o644); err != nil {
			continue
		}
		ps := &phoneSong{Remote: rec.Remote, Rel: rec.Rel, Size: rec.Size, Mod: rec.Mod,
			Serial: serial, Cache: cache, DirPack: true}
		s, err := songFromDirManifest(ps)
		if err != nil {
			continue
		}
		fillLocalSong(rec, &s)
		if ps2 := a.phone.byRemote[rec.Remote]; ps2 != nil {
			ps2.Song = &s
			ps2.Err = ""
		}
		updated["phone:"+rec.Remote] = s
		filled++
	}
	_ = lib.save()
	a.phone.mu.Unlock()

	if filled == 0 {
		return
	}
	a.mu.Lock()
	for i := range a.songs {
		if s, ok := updated[a.songs[i].Key]; ok {
			a.songs[i] = s
		}
	}
	a.mu.Unlock()
	a.post(wmAppPhone)
}

// hydrateDirSong repairs a row that was seeded from a stale local record (or
// from the pack folder name) by reading the cached manifest next to it.
func hydrateDirSong(s *Song) {
	if s == nil || !s.DirPack || s.Path == "" {
		return
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return
	}
	var m dirPackManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return
	}
	if v := strings.TrimSpace(m.Title); v != "" {
		s.Title = v
	}
	if v := strings.TrimSpace(m.Kana); v != "" {
		s.Kana = v
	}
	if v := strings.TrimSpace(m.Roman); v != "" {
		s.Roman = v
	}
	if v := strings.TrimSpace(m.Artist); v != "" {
		s.Artist = v
	}
	if v := strings.TrimSpace(m.ArtistKana); v != "" {
		s.ArtistKana = v
	}
	if v := strings.TrimSpace(m.ArtistRoman); v != "" {
		s.ArtistRoman = v
	}
	if m.BaseBPM > 0 {
		s.BPM, s.BPMMax = m.BaseBPM, m.BaseBPM
	}
}

func songFromDirManifest(ps *phoneSong) (Song, error) {
	data, err := os.ReadFile(ps.Cache)
	if err != nil {
		return Song{}, err
	}
	var m dirPackManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Song{}, fmt.Errorf("manifest.json 解析失败: %w", err)
	}
	s := Song{
		Key:         "phone:" + ps.Remote,
		Path:        ps.Cache,
		Remote:      ps.Remote,
		Phone:       true,
		DirPack:     true,
		FileName:    pathpkg.Base(pathpkg.Dir(ps.Remote)),
		Pack:        m.PackGroup,
		PackGroup:   m.PackGroup,
		ID:          scoreIDFromText(strings.TrimPrefix(strings.ToLower(m.SongID), "rbplus_")),
		Title:       strings.TrimSpace(m.Title),
		Kana:        strings.TrimSpace(m.Kana),
		Roman:       strings.TrimSpace(m.Roman),
		Artist:      strings.TrimSpace(m.Artist),
		ArtistKana:  strings.TrimSpace(m.ArtistKana),
		ArtistRoman: strings.TrimSpace(m.ArtistRoman),
		BPM:         m.BaseBPM,
		BPMMax:      m.BaseBPM,
	}
	if s.Pack == "" {
		s.Pack = "全部曲目"
	}
	if s.Title == "" {
		s.Title = s.FileName
	}
	for _, c := range m.Charts {
		switch strings.ToUpper(strings.TrimSpace(c.Difficulty)) {
		case "BASIC":
			s.Basic = c.Level
		case "MEDIUM":
			s.Medium = c.Level
		case "HARD":
			s.Hard = c.Level
		}
	}
	if s.ID <= 0 {
		s.ID = scoreIDFromText(s.FileName)
	}

	dir := pathpkg.Dir(ps.Remote)
	cacheDir := filepath.Dir(ps.Cache)
	jacket := strings.TrimSpace(m.Jacket)
	if jacket == "" {
		jacket = "media/jacket.png"
	}
	s.CoverRemote = dir + "/" + strings.TrimPrefix(jacket, "/")
	s.CoverPath = phoneCacheFile(cacheDir, s.CoverRemote, 0, 0)

	audio := strings.TrimSpace(m.AudioFile)
	for _, c := range m.Charts {
		if a := strings.TrimSpace(c.AudioFile); a != "" {
			audio = a
			break
		}
	}
	if audio != "" {
		s.AudioRemote = dir + "/" + strings.TrimPrefix(audio, "/")
		s.AudioPath = phoneCacheFile(cacheDir, s.AudioRemote, 0, 0)
	}
	return s, nil
}

// ---- editable metadata ----

// readPhoneMeta reads the four metadata fields from the native edit controls.
func (a *App) readPhoneMeta() map[string]string {
	get := func(key string) string {
		for _, f := range a.edits {
			if f.key == key {
				return strings.TrimSpace(a.editText(f))
			}
		}
		return ""
	}
	return map[string]string{
		"title":      get("MusicName"),
		"titleKana":  get("MusicNameHira"),
		"titleRoman": get("MusicNameRoman"),
		"artist":     get("ArtistName"),
		"artistKana": get("ArtistNameHira"),
	}
}

// writeManifestFields rewrites one cached manifest.json without touching the
// fields the game needs (charts, media paths, packGroup, ...).
func writeManifestFields(file string, fields map[string]string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	for k, v := range fields {
		obj[k] = v
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	return os.WriteFile(file, out, 0o644)
}

// setPackMeta pushes metadata fields to /sdcard/rb/songs/<pack>/manifest.json.
// It reads the manifest first so unknown fields survive the round trip.
func setPackMeta(exe, serial, pack string, fields map[string]string) error {
	if pack == "" {
		return fmt.Errorf("曲包路径为空")
	}
	manifest := pathpkg.Join(pack, "manifest.json")
	data, err := adbCatBytes(exe, serial, manifest, 20*time.Second)
	if err != nil {
		return err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	changed := false
	for k, v := range fields {
		if old, _ := obj[k].(string); old != v {
			obj[k] = v
			changed = true
		}
	}
	if !changed {
		return nil
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	tmp, err := os.CreateTemp("", "rbmeta-*.json")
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

// writeLoosePackInfo edits a single .rb package (no manifest.json). It pulls
// the live file first so the rewrite is based on the phone copy, updates the
// embedded info plist, writes the local cache and pushes the result back.
func writeLoosePackInfo(exe, serial, remote, cache string, info Info) error {
	if remote == "" {
		return fmt.Errorf("曲包路径为空")
	}
	tmp, err := os.CreateTemp("", "rbmeta-*.rb")
	if err != nil {
		return err
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)

	if exe != "" && serial != "" {
		if err := phoneCopyFile(exe, serial, remote, name); err != nil {
			return err
		}
	} else {
		data, err := os.ReadFile(cache)
		if err != nil {
			return fmt.Errorf("本地缓存不可读：%w", err)
		}
		if err := os.WriteFile(name, data, 0o644); err != nil {
			return err
		}
	}

	ref := pkgRef{Path: name}
	o, err := openPackage(ref)
	if err != nil {
		return err
	}
	pl, _, err := o.info()
	o.Close()
	if err != nil {
		return err
	}
	cur := infoFromPlist(pl)
	// The phone panel edits the five text fields only. Keep BPM and chart
	// levels from the live pack when the list row did not carry them.
	if info.BpmMin <= 0 {
		info.BpmMin = cur.BpmMin
	}
	if info.BpmMax <= 0 {
		info.BpmMax = cur.BpmMax
	}
	if info.BpmMax < info.BpmMin {
		info.BpmMax = info.BpmMin
	}
	if info.Basic == 0 && cur.Basic > 0 {
		info.Basic = cur.Basic
	}
	if info.Medium == 0 && cur.Medium > 0 {
		info.Medium = cur.Medium
	}
	if info.Hard == 0 && cur.Hard > 0 {
		info.Hard = cur.Hard
	}
	info.applyTo(pl)
	if _, err := savePackageInfo(ref, pl.Bytes(), backupStamp()); err != nil {
		return err
	}

	out, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if cache != "" {
		if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(cache, out, 0o644); err != nil {
			return err
		}
	}
	if exe == "" || serial == "" {
		return nil
	}
	// Keep one rollback copy next to the live pack before replacing it.
	_, _ = adbShell(exe, serial, "cp -f "+shellQuote(remote)+" "+shellQuote(remote+".bak"), 20*time.Second)
	return adbPush(exe, serial, name, remote)
}

// phoneSaveMeta persists the four editable fields to the local cache, the
// manager's library and the phone's manifest. Scores are never touched.
func (a *App) phoneSaveMeta() {
	s, ok := a.currentSong()
	if !ok {
		return
	}
	fields := a.readPhoneMeta()
	if strings.TrimSpace(fields["title"]) == "" {
		a.setStatus("曲名不能为空", true)
		a.invalidate()
		return
	}
	a.info.Title = fields["title"]
	a.info.Kana = fields["titleKana"]
	a.info.Roman = fields["titleRoman"]
	a.info.Artist = fields["artist"]
	a.info.ArtistKana = fields["artistKana"]

	// In-memory view first, so the panel updates even when the phone is away.
	a.mu.Lock()
	for i := range a.songs {
		if a.songs[i].Key != s.Key {
			continue
		}
		a.songs[i].Title = a.info.Title
		a.songs[i].Kana = a.info.Kana
		a.songs[i].Roman = a.info.Roman
		a.songs[i].Artist = a.info.Artist
		a.songs[i].ArtistKana = a.info.ArtistKana
	}
	a.mu.Unlock()

	a.phone.mu.Lock()
	if lib := a.phone.lib; lib != nil {
		if rec := lib.songByRemote(s.Remote, s.DirPack); rec != nil {
			rec.Title = a.info.Title
			rec.Kana = a.info.Kana
			rec.Roman = a.info.Roman
			rec.Artist = a.info.Artist
			rec.ArtistKana = a.info.ArtistKana
			_ = lib.save()
		}
	}
	exe, serial := a.phone.adbPath, a.phone.serial
	a.phone.mu.Unlock()

	var localErr error
	if s.DirPack {
		pack := pathpkg.Dir(s.Remote)
		// The pulled manifest doubles as the local cache; keep it consistent.
		localErr = writeManifestFields(s.Path, fields)
		if exe != "" && serial != "" {
			if err := setPackMeta(exe, serial, pack, fields); err != nil {
				a.setStatus("写入手机失败："+err.Error(), true)
				a.invalidate()
				return
			}
		}
	} else {
		localErr = writeLoosePackInfo(exe, serial, s.Remote, s.Path, a.info)
		if localErr != nil {
			a.setStatus("写入曲包失败："+localErr.Error(), true)
			a.invalidate()
			return
		}
	}

	a.dirty = false
	a.syncEdits()
	if exe == "" || serial == "" {
		if localErr != nil {
			a.setStatus("已改本地缓存，但未连接手机："+localErr.Error(), true)
		} else if s.DirPack {
			a.setStatus("已保存到本地缓存；连接手机后点「保存元数据」写入曲包", false)
		} else {
			a.setStatus("已保存到本地缓存；连接手机后点「保存元数据」写入曲包", false)
		}
	} else if s.DirPack {
		a.setStatus("已保存到手机曲包："+pathpkg.Base(pathpkg.Dir(s.Remote)), false)
	} else {
		a.setStatus("已保存到手机曲包："+pathpkg.Base(s.Remote), false)
	}
	a.invalidate()
}

// ---- scores ----

// phonePrefsPath is the live SharedPreferences file. With the debuggable
// repack, run-as can read and replace it without root.
func phonePrefsPath() string {
	return "/data/data/" + rbPackage + "/shared_prefs/reflectbeat.xml"
}

// songFavoriteID is the id the game writes into favorite_song_ids. Songs with
// a numeric tune id use rbplus_<9 digits>; directory packs without one fall
// back to their folder name.
func songFavoriteID(s Song) string {
	if s.ID > 0 {
		return fmt.Sprintf("rbplus_%09d", s.ID)
	}
	return pathpkg.Base(s.Key)
}

func (a *App) loadPhoneFavorites(exe, serial string, gen int) {
	data, err := phoneReadFile(exe, serial, phonePrefsPath())
	var favs map[string]bool
	if err == nil {
		favs, err = favoritesFromPrefs(data)
	}
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.gen != gen {
		return
	}
	if err != nil {
		a.phone.favErr = err.Error()
		a.phone.favReady = false
		return
	}
	a.phone.favs = favs
	a.phone.favErr = ""
	a.phone.favReady = true
}

func (a *App) phoneFavorite(s Song) bool {
	id := songFavoriteID(s)
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.favs[id]
}

func (a *App) phoneFavoriteStatus() (err string, ready bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.favErr, a.phone.favReady
}

// togglePhoneFavorite flips one song in the game's real favorite list. It is
// optimistic on screen, then force-stops the game, rewrites the preference and
// verifies the result by reading it back.
func (a *App) togglePhoneFavorite(s Song) {
	id := songFavoriteID(s)
	a.phone.mu.Lock()
	if a.phone.favBusy {
		a.phone.mu.Unlock()
		return
	}
	exe, serial, gen := a.phone.adbPath, a.phone.serial, a.phone.gen
	next := make(map[string]bool, len(a.phone.favs)+1)
	for k, v := range a.phone.favs {
		next[k] = v
	}
	adding := !next[id]
	if adding {
		next[id] = true
	} else {
		delete(next, id)
	}
	old := a.phone.favs
	a.phone.favs = next
	a.phone.favBusy = true
	a.phone.favErr = ""
	a.phone.mu.Unlock()
	a.invalidateLive()

	go func() {
		err := a.writePhoneFavorites(exe, serial, next)
		a.phone.mu.Lock()
		if a.phone.gen == gen {
			a.phone.favBusy = false
			if err != nil {
				a.phone.favs = old
				a.phone.favErr = err.Error()
			} else {
				a.phone.favReady = true
				a.phone.favErr = ""
			}
		}
		a.phone.mu.Unlock()
		if err != nil {
			a.setStatus("收藏写入失败："+err.Error(), true)
		} else if adding {
			a.setStatus("已加入收藏："+s.Title, false)
		} else {
			a.setStatus("已取消收藏："+s.Title, false)
		}
		a.post(wmAppPhone)
	}()
}

func (a *App) writePhoneFavorites(exe, serial string, favs map[string]bool) error {
	data, err := phoneReadFile(exe, serial, phonePrefsPath())
	if err != nil {
		return err
	}
	updated, err := prefsWithFavorites(data, favs)
	if err != nil {
		return err
	}
	// The running game holds SharedPreferences in memory and would overwrite
	// the file on its next commit, so stop it first.
	if _, err := adbShell(exe, serial, "am force-stop "+rbPackage, 8*time.Second); err != nil {
		return err
	}
	b64 := base64.StdEncoding.EncodeToString(updated)
	cmd := "run-as " + rbPackage + " sh -c " +
		shellQuote("echo "+b64+" | base64 -d > shared_prefs/reflectbeat.xml")
	if _, err := adbShell(exe, serial, cmd, 20*time.Second); err != nil {
		return err
	}
	check, err := phoneReadFile(exe, serial, phonePrefsPath())
	if err != nil {
		return err
	}
	got, err := favoritesFromPrefs(check)
	if err != nil {
		return err
	}
	if len(got) != len(favs) {
		return fmt.Errorf("写入后校验不一致")
	}
	for id := range favs {
		if !got[id] {
			return fmt.Errorf("写入后校验不一致")
		}
	}
	return nil
}

func (a *App) loadPhoneScores(exe, serial string, gen int) {
	a.phone.mu.Lock()
	if a.phone.uiMode {
		a.phone.scoreBusy = false
		a.phone.mu.Unlock()
		return
	}
	a.phone.scoreBusy = true
	a.phone.scoreErr = ""
	a.phone.scoreSource = ""
	a.phone.mu.Unlock()
	a.post(wmAppPhone)

	// Favorites live in the same private file as the scores. Read them before
	// the score candidates so the star column is usable even if score parsing
	// fails.
	a.loadPhoneFavorites(exe, serial, gen)

	paths := phoneScoreCandidates(exe, serial)
	var scoreMap map[int]ScoreSet
	var source string
	var lastErr error
	for _, p := range paths {
		if len(scoreMap) > 0 {
			break
		}
		data, err := phoneReadFile(exe, serial, p)
		if err != nil || len(data) == 0 {
			lastErr = err
			continue
		}
		switch {
		case len(data) >= 16 && string(data[:16]) == "SQLite format 3\x00":
			scoreMap, source, err = scoresFromSQLite(data)
		case len(data) > 0 && (data[0] == '{' || data[0] == '['):
			scoreMap, source, err = scoresFromJSON(data)
		default:
			scoreMap, source, err = scoresFromPrefs(data)
		}
		if err == nil && len(scoreMap) > 0 {
			source = pathpkg.Base(p) + " · " + source
			break
		}
		lastErr = err
	}
	a.phone.mu.Lock()
	if a.phone.gen != gen || a.phone.uiMode {
		a.phone.scoreBusy = false
		a.phone.mu.Unlock()
		return
	}
	a.phone.scoreBusy = false
	if len(scoreMap) > 0 {
		a.phone.scores = scoreMap
		a.phone.scoreSource = source
		a.phone.scoreErr = ""
	} else {
		a.phone.scoreErr = "没有找到可读取的成绩文件"
		if len(paths) == 0 {
			a.phone.scoreErr = "手机里没有可读取的成绩文件：游戏成绩在应用私有目录，未 root 的手机无法直接读取"
		}
		if lastErr != nil {
			a.phone.scoreErr = lastErr.Error()
		}
	}
	a.phone.mu.Unlock()
	a.post(wmAppPhone)
}

func phoneScoreCandidates(exe, serial string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	roots := []string{
		"/sdcard/rb/scores",
		"/sdcard/rb",
		"/sdcard/Android/data/" + rbPackage + "/files",
		"/sdcard/Android/data/" + rbPackage,
		"/storage/emulated/0/Android/data/" + rbPackage + "/files",
		"/storage/emulated/0/Android/data/" + rbPackage,
		"/sdcard/ReflecBeat",
		"/sdcard/reflectbeat",
		"/sdcard/RB",
		"/sdcard/动感弹珠",
	}
	// Known locations are tried first; scanning every root with `find` used to
	// stall the whole score load for minutes on a phone with a large library.
	// Only fall back to the internal data scan below when none of these work.
	for _, r := range roots {
		add(r + "/ScoreData.sqlite")
		add(r + "/score.sqlite")
		add(r + "/scores.sqlite")
		add(r + "/score.json")
		add(r + "/scores.json")
		add(r + "/reflectbeat.xml")
		add(r + "/scores.xml")
		add(r + "/score.xml")
	}
	// If the repack is debuggable, read the game's live SharedPreferences
	// directly with run-as. That is always current and avoids relying on an
	// export copy that the app may not be allowed to write.
	if out, err := adbShell(exe, serial, "run-as "+rbPackage+" ls shared_prefs 2>/dev/null", 10*time.Second); err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if strings.HasSuffix(line, ".xml") {
				add("/data/data/" + rbPackage + "/shared_prefs/" + line)
			}
		}
	}
	// The list above is a set of guesses; keep only files that really exist.
	// stat prints nothing for a missing path, so the map is the whitelist.
	var external []string
	for _, p := range out {
		if !strings.HasPrefix(p, "/data/data/") {
			external = append(external, p)
		}
	}
	if len(external) > 0 {
		stat := adbStatBatch(exe, serial, external)
		kept := out[:0]
		for _, p := range out {
			if strings.HasPrefix(p, "/data/data/") {
				kept = append(kept, p)
				continue
			}
			if st, ok := stat[p]; ok && st[0] > 0 {
				kept = append(kept, p)
			}
		}
		out = kept
	}
	return out
}

// phoneCopyFile streams a package to the local cache, using run-as for files
// inside the app's private storage.
func phoneCopyFile(exe, serial, remote, local string) error {
	if strings.HasPrefix(remote, "/data/data/"+rbPackage+"/") {
		data, err := phoneReadFile(exe, serial, remote)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			return err
		}
		tmp := local + ".part"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, local)
	}
	return adbCat(exe, serial, remote, local, 180*time.Second)
}

func phoneReadFile(exe, serial, p string) ([]byte, error) {
	if strings.HasPrefix(p, "/data/data/"+rbPackage+"/") {
		if data, err := adbCatRunAs(exe, serial, rbPackage, p, 60*time.Second); err == nil {
			return data, nil
		}
		return adbCatRoot(exe, serial, p, 60*time.Second)
	}
	return adbCatBytes(exe, serial, p, 60*time.Second)
}
