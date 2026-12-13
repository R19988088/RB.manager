package main

// Reading the retail Android build through its own UI.
//
// The game keeps packs.idx / history.idx under /data/user/0/com.reflectbeat/files,
// which is not readable over plain adb on a retail phone (run-as is disabled and
// there is no su). The song select screen, however, exposes the pack groups and
// every best score through accessibility nodes. This file drives that screen
// with `uiautomator dump` + `input tap` and turns what it sees into the same
// ScoreSet / phone tree the rest of the app already understands.
//
// It never writes to the game: taps only move between the list, the filter sheet
// and a song's detail card, and every value is read from a dumped hierarchy.

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type uiNode struct {
	Text      string   `xml:"text,attr"`
	Desc      string   `xml:"content-desc,attr"`
	Class     string   `xml:"class,attr"`
	Package   string   `xml:"package,attr"`
	Clickable string   `xml:"clickable,attr"`
	Checked   string   `xml:"checked,attr"`
	Selected  string   `xml:"selected,attr"`
	Bounds    string   `xml:"bounds,attr"`
	Nodes     []uiNode `xml:"node"`
}

type uiHierarchy struct {
	XMLName xml.Name `xml:"hierarchy"`
	Nodes   []uiNode `xml:"node"`
}

type uiScore struct {
	Score int     `json:"score"`
	Rate  float64 `json:"rate"`
	Grade string  `json:"grade,omitempty"`
	Clear string  `json:"clear,omitempty"`
	Plays int     `json:"plays,omitempty"`
	FC    bool    `json:"fc,omitempty"`
	Have  bool    `json:"have,omitempty"`
}

type uiSong struct {
	Title  string     `json:"title"`
	Artist string     `json:"artist"`
	BPM    int        `json:"bpm,omitempty"`
	Levels [4]int     `json:"levels,omitempty"`
	Scores [3]uiScore `json:"scores,omitempty"`
}

type uiPack struct {
	Name  string   `json:"name"`
	Songs []uiSong `json:"songs"`
}

type uiLibrary struct {
	Serial    string   `json:"serial"`
	FetchedAt int64    `json:"fetchedAt"`
	Packs     []uiPack `json:"packs"`
	ExtraDirs []string `json:"extraDirs,omitempty"`
}

type uiCard struct {
	Title  string
	Artist string
	Rate   string
	Status string
	Bounds string
	Diffs  map[string]string // BASIC -> 已玩 / 通关 / 未游玩
}

var uiBoundsRe = regexp.MustCompile(`^\[(\d+),(\d+)\]\[(\d+),(\d+)\]$`)
var uiRateRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)%$`)
var uiGradeRe = regexp.MustCompile(`^(AAA\+|AAA|AA|A|B|C)$`)
var uiHistRe = regexp.MustCompile(`本谱历史\s*\((\d+)\)`)
var uiCountRe = regexp.MustCompile(`^(\d+)\s*首$`)

func (n *uiNode) walk(parent *uiNode, fn func(*uiNode, *uiNode)) {
	fn(n, parent)
	for i := range n.Nodes {
		n.Nodes[i].walk(n, fn)
	}
}

func uiCenter(bounds string) (int, int, bool) {
	m := uiBoundsRe.FindStringSubmatch(strings.TrimSpace(bounds))
	if m == nil {
		return 0, 0, false
	}
	x1, _ := strconv.Atoi(m[1])
	y1, _ := strconv.Atoi(m[2])
	x2, _ := strconv.Atoi(m[3])
	y2, _ := strconv.Atoi(m[4])
	return (x1 + x2) / 2, (y1 + y2) / 2, true
}

func uiTop(bounds string) int {
	if m := uiBoundsRe.FindStringSubmatch(strings.TrimSpace(bounds)); m != nil {
		y, _ := strconv.Atoi(m[2])
		return y
	}
	return 0
}

func uiHeight(bounds string) int {
	if m := uiBoundsRe.FindStringSubmatch(strings.TrimSpace(bounds)); m != nil {
		y1, _ := strconv.Atoi(m[2])
		y2, _ := strconv.Atoi(m[4])
		return y2 - y1
	}
	return 0
}

func uiAllText(h *uiHierarchy) []string {
	var out []string
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if n.Text != "" {
				out = append(out, n.Text)
			}
		})
	}
	return out
}

func uiAllTextDesc(h *uiHierarchy) []string {
	var out []string
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if n.Text != "" {
				out = append(out, n.Text)
			}
			if n.Desc != "" {
				out = append(out, n.Desc)
			}
		})
	}
	return out
}

func uiFindText(h *uiHierarchy, want string) *uiNode {
	var found *uiNode
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if found == nil && n.Text == want {
				found = n
			}
		})
	}
	return found
}

func uiFindTextPrefix(h *uiHierarchy, prefix string) *uiNode {
	var found *uiNode
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if found == nil && strings.HasPrefix(n.Text, prefix) {
				found = n
			}
		})
	}
	return found
}

func uiFindTextAt(h *uiHierarchy, want string, minY int) *uiNode {
	var found *uiNode
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if found == nil && n.Text == want && uiTop(n.Bounds) >= minY {
				found = n
			}
		})
	}
	return found
}

func uiNextText(texts []string, label string) string {
	for i, t := range texts {
		if t != label {
			continue
		}
		for j := i + 1; j < len(texts); j++ {
			if strings.TrimSpace(texts[j]) != "" {
				return texts[j]
			}
		}
	}
	return ""
}

func uiHasText(h *uiHierarchy, want string) bool { return uiFindText(h, want) != nil }

func uiDump(exe, serial string) (*uiHierarchy, string, error) {
	cmd := "uiautomator dump /sdcard/rb_ui.xml >/dev/null 2>&1; cat /sdcard/rb_ui.xml"
	var lastRaw string
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		out, err := adbShell(exe, serial, cmd, 20*time.Second)
		if err != nil && strings.TrimSpace(out) == "" {
			lastErr = err
			uiLaunch(exe, serial)
			continue
		}
		idx := strings.Index(out, "<?xml")
		if idx < 0 {
			lastRaw = out
			lastErr = fmt.Errorf("uiautomator 没有返回界面（请解锁手机并保持游戏在前台）")
			uiLaunch(exe, serial)
			continue
		}
		var h uiHierarchy
		if err := xml.Unmarshal([]byte(out[idx:]), &h); err != nil {
			lastErr = fmt.Errorf("解析界面失败: %w", err)
			uiLaunch(exe, serial)
			continue
		}
		if !uiHasPackage(&h, rbPackage) {
			// Another app (a music player, the launcher, a system picker) took
			// the foreground between taps. Bring the game back and re-dump.
			lastRaw = out
			lastErr = fmt.Errorf("前台不是 %s", rbPackage)
			uiLaunch(exe, serial)
			continue
		}
		return &h, out, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法读取界面")
	}
	return nil, lastRaw, lastErr
}

func uiHasPackage(h *uiHierarchy, pkg string) bool {
	var check func(*uiNode) bool
	check = func(n *uiNode) bool {
		if n.Package == pkg {
			return true
		}
		for i := range n.Nodes {
			if check(&n.Nodes[i]) {
				return true
			}
		}
		return false
	}
	for i := range h.Nodes {
		if check(&h.Nodes[i]) {
			return true
		}
	}
	return false
}

func uiTapNode(exe, serial string, n *uiNode) error {
	x, y, ok := uiCenter(n.Bounds)
	if !ok {
		return fmt.Errorf("节点没有坐标: %q", n.Text)
	}
	_, err := adbShell(exe, serial, fmt.Sprintf("input tap %d %d", x, y), 8*time.Second)
	return err
}

func uiTapText(exe, serial string, h *uiHierarchy, text string) error {
	n := uiFindText(h, text)
	if n == nil {
		return fmt.Errorf("界面上没有「%s」", text)
	}
	return uiTapNode(exe, serial, n)
}

func uiTapTextAt(exe, serial string, h *uiHierarchy, text string, minY int) error {
	n := uiFindTextAt(h, text, minY)
	if n == nil {
		return fmt.Errorf("界面上没有「%s」", text)
	}
	return uiTapNode(exe, serial, n)
}

func uiBack(exe, serial string) {
	_, _ = adbShell(exe, serial, "input keyevent 4", 8*time.Second)
	time.Sleep(280 * time.Millisecond)
}

func uiLaunch(exe, serial string) {
	_, _ = adbShell(exe, serial, "monkey -p "+rbPackage+" -c android.intent.category.LAUNCHER 1", 15*time.Second)
	time.Sleep(850 * time.Millisecond)
}

func uiEnsureList(exe, serial string) (*uiHierarchy, error) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		h, raw, err := uiDump(exe, serial)
		if err != nil {
			lastErr = err
			uiLaunch(exe, serial)
			continue
		}
		if uiHasText(h, "输入密码") || uiHasText(h, "绘制解锁图案") || strings.Contains(raw, `class="com.android.keyguard"`) {
			return nil, fmt.Errorf("手机已锁屏：请先解锁手机，再点「读取」")
		}
		if uiHasText(h, "曲名") {
			uiCloseDetail(exe, serial)
			continue
		}
		if uiHasText(h, "筛选与分组") || uiHasText(h, "选择文件夹") || uiHasText(h, "玩法说明") {
			uiBack(exe, serial)
			continue
		}
		if uiHasText(h, "歌曲选择") {
			return h, nil
		}
		uiLaunch(exe, serial)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("没有回到歌曲选择界面")
	}
	return nil, lastErr
}

func uiOpenFilter(exe, serial string) (*uiHierarchy, error) {
	for attempt := 0; attempt < 4; attempt++ {
		h, err := uiEnsureList(exe, serial)
		if err != nil {
			return nil, err
		}
		n := uiFindTextPrefix(h, "筛选")
		if n == nil {
			return nil, fmt.Errorf("没有找到「筛选」按钮")
		}
		if err := uiTapNode(exe, serial, n); err != nil {
			return nil, err
		}
		time.Sleep(550 * time.Millisecond)
		h, _, err = uiDump(exe, serial)
		if err == nil && uiHasText(h, "筛选与分组") {
			return h, nil
		}
	}
	return nil, fmt.Errorf("打不开「筛选与分组」")
}

type uiPackRow struct {
	Name    string
	Count   int
	Checked bool
	Bounds  string
}

func uiReadPacks(h *uiHierarchy) []uiPackRow {
	texts := uiAllText(h)
	var rows []uiPackRow
	seen := map[string]bool{}
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, parent *uiNode) {
			if parent == nil || n.Text == "" || uiTop(parent.Bounds) < 1400 {
				return
			}
			if parent.Checked == "" && parent.Clickable != "true" {
				return
			}
			if uiCountRe.MatchString(n.Text) || strings.Contains(n.Text, "删除曲包") || strings.Contains(n.Text, "全部曲目") {
				return
			}
			if n.Text == "全部曲包" {
				rows = append(rows, uiPackRow{Name: "", Count: 0, Checked: parent.Checked == "true", Bounds: parent.Bounds})
				return
			}
			if seen[n.Text] {
				return
			}
			count := 0
			for j, t := range texts {
				if t != n.Text {
					continue
				}
				for k := j + 1; k < len(texts); k++ {
					if m := uiCountRe.FindStringSubmatch(strings.TrimSpace(texts[k])); m != nil {
						count, _ = strconv.Atoi(m[1])
						break
					}
					if strings.TrimSpace(texts[k]) != "" && !uiCountRe.MatchString(strings.TrimSpace(texts[k])) {
						break
					}
				}
				break
			}
			seen[n.Text] = true
			rows = append(rows, uiPackRow{Name: n.Text, Count: count, Checked: parent.Checked == "true", Bounds: parent.Bounds})
		})
	}
	return rows
}

func uiPackNode(h *uiHierarchy, name string) *uiNode {
	if name == "" {
		name = "全部曲包"
	}
	return uiFindText(h, name)
}

func uiFilterPack(exe, serial, pack string) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		err = uiFilterPackOnce(exe, serial, pack)
		if err == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}

func uiFilterPackOnce(exe, serial, pack string) error {
	h, err := uiOpenFilter(exe, serial)
	if err != nil {
		return err
	}
	if n := uiFindText(h, "重置筛选"); n != nil {
		if err := uiTapNode(exe, serial, n); err != nil {
			return err
		}
		time.Sleep(350 * time.Millisecond)
		h, _, err = uiDump(exe, serial)
		if err != nil {
			return err
		}
	}
	all := uiFindRow(h, "全部曲包")
	if all == nil {
		return fmt.Errorf("筛选里没有「全部曲包」")
	}
	allChecked := all.Checked == "true"
	if pack == "" {
		if !allChecked {
			if err := uiTapNode(exe, serial, all); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
		}
	} else {
		if allChecked {
			if err := uiTapNode(exe, serial, all); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
			h, _, err = uiDump(exe, serial)
			if err != nil {
				return err
			}
		}
		n := uiFindRow(h, pack)
		if n == nil {
			return fmt.Errorf("筛选里没有曲包「%s」", pack)
		}
		if n.Checked != "true" {
			if err := uiTapNode(exe, serial, n); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	h, _, err = uiDump(exe, serial)
	if err != nil {
		return err
	}
	if !uiHasText(h, "筛选与分组") {
		return fmt.Errorf("筛选面板被切走")
	}
	done := uiFindText(h, "完成")
	if done == nil {
		return fmt.Errorf("筛选里没有「完成」")
	}
	if err := uiTapNode(exe, serial, done); err != nil {
		return err
	}
	time.Sleep(700 * time.Millisecond)
	h, _, err = uiDump(exe, serial)
	if err != nil {
		return err
	}
	if uiHasText(h, "筛选与分组") {
		return fmt.Errorf("筛选面板没有关闭")
	}
	return nil
}

// uiFindRow returns the clickable row that carries the checked state for a
// label. Compose puts the label in a TextView child and the checkbox state on
// the parent View, so searching by text alone loses the check state.
func uiFindRow(h *uiHierarchy, label string) *uiNode {
	var row *uiNode
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, parent *uiNode) {
			if row == nil && n.Text == label && parent != nil && parent.Checked != "" {
				row = parent
			}
		})
	}
	return row
}

func uiReadCards(h *uiHierarchy) []uiCard {
	var cards []uiCard
	seen := map[string]bool{}
	for i := range h.Nodes {
		h.Nodes[i].walk(nil, func(n, _ *uiNode) {
			if n.Clickable != "true" || n.Class != "android.view.View" {
				return
			}
			if uiTop(n.Bounds) < 500 || uiTop(n.Bounds) > 1900 || uiHeight(n.Bounds) < 300 {
				return
			}
			var texts []string
			diffs := map[string]string{}
			n.walk(nil, func(c, _ *uiNode) {
				if c.Text != "" {
					texts = append(texts, c.Text)
				}
				for _, d := range []string{"BASIC", "MEDIUM", "HARD", "SPECIAL"} {
					if strings.HasPrefix(c.Desc, d+" ") {
						diffs[d] = strings.TrimSpace(strings.TrimPrefix(c.Desc, d))
					}
				}
			})
			if len(texts) < 2 {
				return
			}
			title := texts[len(texts)-2]
			artist := texts[len(texts)-1]
			if title == "" || artist == "" || strings.Contains(title, "曲包") {
				return
			}
			key := title + "|" + artist + "|" + n.Bounds
			if seen[key] {
				return
			}
			seen[key] = true
			rate := ""
			status := ""
			for _, t := range texts {
				if rate == "" && uiRateRe.MatchString(t) {
					rate = t
				}
				if status == "" && (t == "通关" || t == "已玩") {
					status = t
				}
			}
			cards = append(cards, uiCard{Title: title, Artist: artist, Rate: rate, Status: status, Bounds: n.Bounds, Diffs: diffs})
		})
	}
	sort.SliceStable(cards, func(i, j int) bool {
		yi := uiTop(cards[i].Bounds)
		yj := uiTop(cards[j].Bounds)
		if yi != yj {
			return yi < yj
		}
		return cards[i].Title < cards[j].Title
	})
	return cards
}

func uiParseLevels(h *uiHierarchy) [4]int {
	var out [4]int
	texts := uiAllText(h)
	labels := []string{"BASIC", "MEDIUM", "HARD", "SPECIAL"}
	for i, label := range labels {
		for j, t := range texts {
			if t != label {
				continue
			}
			for k := j + 1; k < len(texts); k++ {
				v := strings.TrimSpace(texts[k])
				if v == "" {
					continue
				}
				if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 20 {
					out[i] = n
					break
				}
				break
			}
			break
		}
	}
	return out
}

func uiParseScore(h *uiHierarchy) uiScore {
	texts := uiAllTextDesc(h)
	var s uiScore
	rawScore := strings.TrimSpace(uiNextText(texts, "最高分数"))
	rawScore = strings.TrimLeft(rawScore, "0")
	if rawScore == "" {
		rawScore = "0"
	}
	if n, err := strconv.Atoi(rawScore); err == nil {
		s.Score = n
	}
	rawRate := strings.TrimSpace(uiNextText(texts, "最高达成率"))
	if m := uiRateRe.FindStringSubmatch(rawRate); m != nil {
		s.Rate, _ = strconv.ParseFloat(m[1], 64)
	}
	if g := strings.TrimSpace(uiNextText(texts, "评级")); uiGradeRe.MatchString(g) {
		s.Grade = g
	}
	for _, t := range texts {
		if t == "通关" {
			s.Clear = "通关"
			break
		}
		if t == "已玩" && s.Clear == "" {
			s.Clear = "已玩"
		}
	}
	for _, t := range texts {
		if m := uiHistRe.FindStringSubmatch(t); m != nil {
			s.Plays, _ = strconv.Atoi(m[1])
			break
		}
	}
	for _, t := range texts {
		if t == "FC" || strings.Contains(strings.ToUpper(t), "FULL COMBO") {
			s.FC = true
			break
		}
	}
	s.Have = s.Score > 0 || s.Rate > 0
	return s
}

func uiCloseDetail(exe, serial string) {
	for attempt := 0; attempt < 4; attempt++ {
		h, _, err := uiDump(exe, serial)
		if err == nil && !uiHasText(h, "曲名") {
			return
		}
		uiBack(exe, serial)
		if attempt == 1 {
			// Some Compose sheets swallow the first back; a tap on the dimmed
			// header outside the card dismisses them.
			_, _ = adbShell(exe, serial, "input tap 540 300", 8*time.Second)
			time.Sleep(300 * time.Millisecond)
		}
	}
}

func uiReadDetail(exe, serial string, card uiCard) (uiSong, error) {
	if _, err := uiEnsureList(exe, serial); err != nil {
		return uiSong{}, err
	}
	x, y, ok := uiCenter(card.Bounds)
	if !ok {
		return uiSong{}, fmt.Errorf("歌曲卡片没有坐标")
	}
	if _, err := adbShell(exe, serial, fmt.Sprintf("input tap %d %d", x, y), 8*time.Second); err != nil {
		return uiSong{}, err
	}
	time.Sleep(650 * time.Millisecond)
	h, _, err := uiDump(exe, serial)
	if err != nil {
		return uiSong{}, err
	}
	if !uiHasText(h, "曲名") {
		return uiSong{}, fmt.Errorf("没有打开「%s」的详情", card.Title)
	}
	texts := uiAllText(h)
	song := uiSong{
		Title:  uiNextText(texts, "曲名"),
		Artist: uiNextText(texts, "曲师"),
	}
	if song.Title == "" {
		song.Title = card.Title
	}
	if song.Artist == "" {
		song.Artist = card.Artist
	}
	if b, err := strconv.Atoi(strings.TrimSpace(uiNextText(texts, "BPM"))); err == nil {
		song.BPM = b
	}
	song.Levels = uiParseLevels(h)
	for d, diff := range []string{"BASIC", "MEDIUM", "HARD"} {
		status := card.Diffs[diff]
		if status == "未游玩" || status == "" {
			continue
		}
		btn := uiFindTextAt(h, diff, 1200)
		if btn == nil {
			continue
		}
		if err := uiTapNode(exe, serial, btn); err != nil {
			continue
		}
		time.Sleep(420 * time.Millisecond)
		dh, _, err := uiDump(exe, serial)
		if err != nil {
			continue
		}
		if !uiHasText(dh, "最高分数") {
			continue
		}
		song.Scores[d] = uiParseScore(dh)
	}
	uiCloseDetail(exe, serial)
	return song, nil
}

func uiScrape(exe, serial string, progress func(string)) (*uiLibrary, error) {
	if exe == "" {
		return nil, fmt.Errorf("未找到 adb.exe")
	}
	if _, err := uiEnsureList(exe, serial); err != nil {
		return nil, err
	}
	h, err := uiOpenFilter(exe, serial)
	if err != nil {
		return nil, err
	}
	rows := uiReadPacks(h)
	if len(rows) == 0 {
		return nil, fmt.Errorf("筛选里没有曲包分组")
	}
	var packs []uiPackRow
	for _, r := range rows {
		if r.Name != "" && r.Count > 0 {
			packs = append(packs, r)
		}
	}
	if len(packs) == 0 {
		return nil, fmt.Errorf("游戏里没有曲包")
	}
	lib := &uiLibrary{Serial: serial, FetchedAt: time.Now().Unix()}
	for i, p := range packs {
		if progress != nil {
			progress(fmt.Sprintf("正在读取曲包 %d/%d：%s", i+1, len(packs), p.Name))
		}
		if err := uiFilterPack(exe, serial, p.Name); err != nil {
			return nil, err
		}
		lh, err := uiEnsureList(exe, serial)
		if err != nil {
			return nil, err
		}
		cards := uiReadCards(lh)
		out := uiPack{Name: p.Name}
		for j, c := range cards {
			if progress != nil {
				progress(fmt.Sprintf("%s · %d/%d：%s", p.Name, j+1, len(cards), c.Title))
			}
			song, err := uiReadDetail(exe, serial, c)
			if err != nil {
				// One unreadable card should not throw away the whole pack.
				out.Songs = append(out.Songs, uiSong{Title: c.Title, Artist: c.Artist})
				continue
			}
			out.Songs = append(out.Songs, song)
		}
		lib.Packs = append(lib.Packs, out)
	}
	_ = uiFilterPack(exe, serial, "")
	return lib, nil
}

// ---- persistence ----

func uiLibraryPath(serial string) string {
	return filepath.Join(phoneCacheDir(serial), "ui_library.json")
}

func saveUILibrary(lib *uiLibrary) {
	if lib == nil || lib.Serial == "" {
		return
	}
	if err := os.MkdirAll(phoneCacheDir(lib.Serial), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(lib, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(uiLibraryPath(lib.Serial), data, 0o644)
}

func loadUILibrary(serial string) *uiLibrary {
	data, err := os.ReadFile(uiLibraryPath(serial))
	if err != nil {
		return nil
	}
	var lib uiLibrary
	if json.Unmarshal(data, &lib) != nil || len(lib.Packs) == 0 {
		return nil
	}
	return &lib
}

func uiSongID(pack, title, artist string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(pack + "\x00" + title + "\x00" + artist))
	return -(int(h.Sum32()%900000000) + 1000)
}

func (a *App) applyUILibrary(lib *uiLibrary, model string) {
	if lib == nil {
		return
	}
	tree := &phoneNode{Rel: "", Name: "全部曲目"}
	scores := map[int]ScoreSet{}
	for _, pack := range lib.Packs {
		dir := tree.ensureDir(pack.Name)
		for _, song := range pack.Songs {
			id := uiSongID(pack.Name, song.Title, song.Artist)
			s := Song{
				Key:      fmt.Sprintf("ui:%s|%s|%s", pack.Name, song.Title, song.Artist),
				Phone:    true,
				UI:       true,
				FileName: song.Title,
				Pack:     pack.Name,
				ID:       id,
				Title:    song.Title,
				Artist:   song.Artist,
				BPM:      song.BPM,
				BPMMax:   song.BPM,
				Basic:    song.Levels[0],
				Medium:   song.Levels[1],
				Hard:     song.Levels[2],
			}
			ps := &phoneSong{
				Remote: "游戏内 · " + pack.Name,
				Rel:    pack.Name + "/" + song.Title,
				Song:   &s,
			}
			dir.Songs = append(dir.Songs, ps)
			var set ScoreSet
			any := false
			for d := 0; d < 3; d++ {
				sc := song.Scores[d]
				if !sc.Have {
					continue
				}
				any = true
				set.Have[d] = true
				set.Score[d] = sc.Score
				set.AR[d] = sc.Rate
				set.Plays[d] = sc.Plays
				set.FC[d] = sc.FC
			}
			if any {
				scores[id] = set
			}
		}
	}
	for _, rel := range lib.ExtraDirs {
		node := tree
		for _, part := range strings.Split(rel, "/") {
			if part == "" {
				continue
			}
			node = node.ensureDir(part)
		}
	}
	tree.sortTree()

	a.phone.mu.Lock()
	a.phone.uiMode = true
	a.phone.uiLib = lib
	a.phone.uiBusy = false
	a.phone.uiStatus = ""
	a.phone.uiFetched = lib.FetchedAt
	a.phone.tree = tree
	a.phone.scores = scores
	a.phone.byRemote = map[string]*phoneSong{}
	a.phone.root = "游戏界面"
	a.phone.cur = ""
	a.phone.connected = true
	a.phone.installed = true
	if model != "" {
		a.phone.model = model
	}
	if a.phone.model != "" {
		a.phone.status = fmt.Sprintf("已连接 · %s · %d 首（游戏界面）", a.phone.model, tree.Count)
	} else {
		a.phone.status = fmt.Sprintf("已连接 · %d 首（游戏界面）", tree.Count)
	}
	a.phone.scoreSource = "游戏界面 · " + time.Now().Format("01-02 15:04")
	a.phone.scoreErr = ""
	a.phone.scoreBusy = false
	a.phone.busy = false
	a.phone.mu.Unlock()

	a.post(wmAppPhone)
	a.requestPhoneFolder("")
}

func (a *App) startPhoneUIScan() {
	exe := findAdb()
	a.phone.mu.Lock()
	if exe == "" {
		a.phone.mu.Unlock()
		a.setStatus("未找到 adb.exe", true)
		return
	}
	if a.phone.uiBusy || a.phone.busy {
		a.phone.mu.Unlock()
		return
	}
	if !a.phone.connected || !a.phone.installed {
		a.phone.mu.Unlock()
		a.setStatus("手机还没有连接", true)
		return
	}
	a.phone.uiBusy = true
	a.phone.uiStatus = "正在从游戏界面读取曲库与成绩…"
	a.phone.scoreErr = ""
	a.phone.scoreBusy = true
	serial, gen, model := a.phone.serial, a.phone.gen, a.phone.model
	a.phone.mu.Unlock()
	a.post(wmAppPhone)

	go func() {
		progress := func(s string) {
			a.phone.mu.Lock()
			if a.phone.gen == gen {
				a.phone.uiStatus = s
			}
			a.phone.mu.Unlock()
			a.post(wmAppPhone)
		}
		lib, err := uiScrape(exe, serial, progress)
		a.phone.mu.Lock()
		if a.phone.gen != gen {
			a.phone.mu.Unlock()
			return
		}
		if err != nil {
			a.phone.uiBusy = false
			a.phone.uiStatus = ""
			a.phone.scoreBusy = false
			a.phone.scoreErr = err.Error()
			a.phone.mu.Unlock()
			a.post(wmAppPhone)
			return
		}
		a.phone.mu.Unlock()
		saveUILibrary(lib)
		a.applyUILibrary(lib, model)
	}()
}

func (a *App) phoneUIStatus() (busy bool, status string, fetched int64, uiMode bool) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.uiBusy, a.phone.uiStatus, a.phone.uiFetched, a.phone.uiMode
}

func uiFmtAR(f float64) string {
	if f <= 0 {
		return ""
	}
	if math.Abs(f-math.Round(f)) < 0.05 {
		return fmt.Sprintf("%.0f%%", f)
	}
	return fmt.Sprintf("%.1f%%", f)
}
