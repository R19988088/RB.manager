package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackIdentitySurvivesRename(t *testing.T) {
	dir := "/sdcard/rb/songs/rb-abc/manifest.json"
	hidden := "/sdcard/rb/songs/hidden-rb-abc/manifest.json"
	if packIdentity(dir, true) != packIdentity(hidden, true) {
		t.Fatalf("directory identity changed with the hidden marker")
	}
	file := "/sdcard/rb/songs/100.rb"
	fileHidden := "/sdcard/rb/songs/100.rb.hidden"
	if packIdentity(file, false) != packIdentity(fileHidden, false) {
		t.Fatalf(".rb identity changed with the hidden marker")
	}
	if packIdentity(dir, true) == packIdentity(file, false) {
		t.Fatalf("different packs share one identity")
	}
}

func TestPackPathRoundTrip(t *testing.T) {
	dir := "/sdcard/rb/songs/rb-abc/manifest.json"
	if got := packPathFor(dir, true, true); got != "/sdcard/rb/songs/hidden-rb-abc/manifest.json" {
		t.Fatalf("hide dir = %q", got)
	}
	if got := packPathFor("/sdcard/rb/songs/hidden-rb-abc/manifest.json", true, false); got != dir {
		t.Fatalf("show dir = %q", got)
	}
	if got := packPathFor(dir, true, false); got != dir {
		t.Fatalf("already shown dir = %q", got)
	}
	file := "/sdcard/rb/songs/100.rb"
	if got := packPathFor(file, false, true); got != file+".hidden" {
		t.Fatalf("hide file = %q", got)
	}
	if got := packPathFor(file+".hidden", false, false); got != file {
		t.Fatalf("show file = %q", got)
	}
	if !packHiddenNow("/sdcard/rb/songs/hidden-rb-abc/manifest.json", true) {
		t.Fatalf("hidden directory not detected")
	}
	if packHiddenNow(dir, true) {
		t.Fatalf("visible directory reported hidden")
	}
}

func TestLibraryNeedsBothSwitches(t *testing.T) {
	lib := &localLibrary{}
	lib.Cats = newCategoryFile()
	cat := SongCategory{ID: "c1", Name: "PACK", Visible: true}
	lib.Cats.Categories = []SongCategory{cat}
	lib.Cats.Assign["100"] = "c1"
	lib.Songs = []localSong{
		{Key: "a", Remote: "/sdcard/rb/songs/a/manifest.json", DirPack: true, ID: 100, Visible: true},
		{Key: "b", Remote: "/sdcard/rb/songs/b/manifest.json", DirPack: true, ID: 0, Visible: false},
	}
	lib.reindex()
	if !lib.shown(&lib.Songs[0]) {
		t.Fatalf("visible song in a visible category reported hidden")
	}
	lib.Cats.Categories[0].Visible = false
	if lib.shown(&lib.Songs[0]) {
		t.Fatalf("song in a hidden category reported shown")
	}
	lib.Cats.Categories[0].Visible = true
	lib.Songs[1].Visible = false
	if lib.shown(&lib.Songs[1]) {
		t.Fatalf("song switch off but reported shown")
	}
	if lib.categoryOf(&lib.Songs[1]) != nil {
		t.Fatalf("pack without an id picked up a category it was not put in")
	}
}

func TestPlanSyncRenamesWholePackDir(t *testing.T) {
	lib := &localLibrary{}
	lib.Cats = newCategoryFile()
	lib.Songs = []localSong{
		// Directory pack with the song switch off: the folder gets renamed,
		// the manifest inside keeps its own name.
		{Key: "k1", Remote: "/sdcard/rb/songs/rb-aaa/manifest.json", DirPack: true,
			CoverRemote: "/sdcard/rb/songs/rb-aaa/media/cover.jpg", Visible: false, OnPhone: true},
		// Single .rb pack with the switch off: the file gets the suffix.
		{Key: "k2", Remote: "/sdcard/rb/songs/100.rb", DirPack: false, Visible: false, OnPhone: true},
		// Already hidden and switched off: nothing to do.
		{Key: "k3", Remote: "/sdcard/rb/songs/hidden-rb-bbb/manifest.json", DirPack: true, Visible: false, OnPhone: true},
	}
	lib.reindex()
	moves, _ := planLibrarySync(lib)
	if len(moves) != 2 {
		t.Fatalf("planned %d moves, want 2: %+v", len(moves), moves)
	}
	var dirMove *libMove
	for i := range moves {
		if moves[i].Key == "k1" {
			dirMove = &moves[i]
		}
	}
	if dirMove == nil {
		t.Fatalf("directory pack was not planned")
	}
	if dirMove.From != "/sdcard/rb/songs/rb-aaa" || dirMove.To != "/sdcard/rb/songs/hidden-rb-aaa" {
		t.Fatalf("directory rename = %q -> %q", dirMove.From, dirMove.To)
	}
	if dirMove.Remote != "/sdcard/rb/songs/hidden-rb-aaa/manifest.json" {
		t.Fatalf("remote after rename = %q", dirMove.Remote)
	}
	if !dirMove.Dir {
		t.Fatalf("directory pack marked as a file")
	}
}

func TestPlanSyncCategorySwitchHidesWholeGroup(t *testing.T) {
	lib := &localLibrary{}
	lib.Cats = newCategoryFile()
	lib.Cats.Categories = []SongCategory{{ID: "c1", Name: "PACK", Visible: false}}
	lib.Cats.Assign["100"] = "c1"
	lib.Songs = []localSong{
		{Key: "k1", Remote: "/sdcard/rb/songs/rb-aaa/manifest.json", DirPack: true,
			ID: 100, Visible: true, PackGroup: "OLD", OrigGroup: "OLD", OnPhone: true},
	}
	lib.reindex()
	moves, groups := planLibrarySync(lib)
	if len(moves) != 1 || moves[0].To != "/sdcard/rb/songs/hidden-rb-aaa" {
		t.Fatalf("category switch did not plan a hide: %+v", moves)
	}
	// The group write has to address the pack at the path it will live at.
	if len(groups) != 1 || groups[0].Pack != "/sdcard/rb/songs/hidden-rb-aaa" || groups[0].Group != "PACK" {
		t.Fatalf("group write = %+v", groups)
	}
	if empty, _ := planLibrarySync(nil); len(empty) != 0 {
		t.Fatalf("planning without a library produced moves")
	}
}

func TestRenameScriptMovesPacksSafely(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	base := filepath.ToSlash(t.TempDir())
	mk := func(rel string) string {
		p := base + "/" + rel
		if err := os.MkdirAll(filepath.FromSlash(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		return p
	}
	pack := mk("rb-aaa")
	if err := os.WriteFile(filepath.FromSlash(pack+"/manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	mk("rb-aaa/charts")
	bare := mk("plain-folder") // no manifest: must never be touched
	file := base + "/100.rb"
	if err := os.WriteFile(filepath.FromSlash(file), []byte("rb"), 0o644); err != nil {
		t.Fatalf("write rb: %v", err)
	}

	moves := []libMove{
		{Key: "a", Dir: true, From: pack, To: base + "/hidden-rb-aaa"},
		{Key: "b", Dir: true, From: bare, To: base + "/hidden-plain-folder"},
		{Key: "c", Dir: false, From: file, To: file + ".hidden"},
		{Key: "d", Dir: false, From: base + "/missing.rb", To: base + "/missing.rb.hidden"},
	}
	script := renameScript(moves)
	if out, err := exec.Command(sh, "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("script failed: %v\n%s\n%s", err, script, out)
	}

	if _, err := os.Stat(filepath.FromSlash(base + "/hidden-rb-aaa/manifest.json")); err != nil {
		t.Fatalf("pack did not move with its manifest: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(base + "/rb-aaa")); !os.IsNotExist(err) {
		t.Fatalf("old pack directory still there")
	}
	if _, err := os.Stat(filepath.FromSlash(base + "/hidden-plain-folder")); !os.IsNotExist(err) {
		t.Fatalf("a folder without a manifest was renamed")
	}
	if _, err := os.Stat(filepath.FromSlash(bare)); err != nil {
		t.Fatalf("plain folder disappeared: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(file + ".hidden")); err != nil {
		t.Fatalf(".rb was not hidden: %v", err)
	}
	// Running it a second time must not undo or duplicate anything.
	if out, err := exec.Command(sh, "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("second run failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.FromSlash(base + "/hidden-rb-aaa/manifest.json")); err != nil {
		t.Fatalf("second run disturbed the pack: %v", err)
	}
}

func TestSplitMetaBlocks(t *testing.T) {
	out := "@@F:/sdcard/rb/songs/rb-a/manifest.json\n{\"title\":\"A\"}\n@@E\n" +
		"@@F:/sdcard/rb/songs/hidden-rb-b/manifest.json\n{\"title\":\"B\"}\n\n@@E\n" +
		"noise without a block\n"
	blocks := splitMetaBlocks(out)
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks: %+v", len(blocks), blocks)
	}
	if blocks[0].remote != "/sdcard/rb/songs/rb-a/manifest.json" || !strings.Contains(string(blocks[0].data), "A") {
		t.Fatalf("first block = %+v", blocks[0])
	}
	if blocks[1].remote != "/sdcard/rb/songs/hidden-rb-b/manifest.json" || !strings.Contains(string(blocks[1].data), "B") {
		t.Fatalf("second block = %+v", blocks[1])
	}
}

func TestLocalLibrarySaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	lib := &localLibrary{Serial: "test-device:5555", Pending: 2}
	lib.Cats = newCategoryFile()
	lib.Cats.Categories = []SongCategory{{ID: "c1", Name: "PACK", Visible: false}}
	lib.Cats.Assign["100"] = "c1"
	lib.Songs = []localSong{
		{Remote: "/sdcard/rb/songs/a/manifest.json", Rel: "a", DirPack: true, ID: 100, Title: "A", Visible: true, OnPhone: true},
		{Remote: "/sdcard/rb/songs/b/manifest.json", Rel: "b", DirPack: true, ID: 0, Title: "B", Visible: false, OnPhone: true},
	}
	for i := range lib.Songs {
		lib.Songs[i].Key = packIdentity(lib.Songs[i].Remote, lib.Songs[i].DirPack)
	}
	lib.reindex()
	if err := lib.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "RBManager", "library", "test-device_5555.json")); err != nil {
		t.Fatalf("library file missing: %v", err)
	}
	back := loadLocalLibrary("test-device:5555")
	if back == nil {
		t.Fatalf("library did not load")
	}
	if back.Pending != 2 || len(back.Songs) != 2 {
		t.Fatalf("loaded %+v", back)
	}
	if back.Cats.Categories[0].Visible {
		t.Fatalf("category switch lost")
	}
	if rec := back.songByRemote("/sdcard/rb/songs/b/manifest.json", true); rec == nil || rec.Visible {
		t.Fatalf("song switch lost")
	}
	if newest := loadNewestLocalLibrary(); newest == nil || newest.Serial != lib.Serial {
		t.Fatalf("newest library not found")
	}
}
