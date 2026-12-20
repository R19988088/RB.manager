package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// songFixture returns a real package used by the round-trip tests. It moved when the library got
// re-organised, so try the known locations and skip when none of them exists.
func songFixture(t *testing.T) string {
	t.Helper()
	for _, c := range []string{
		`E:\下载\动感弹珠 rb 谱面\合集\→unfinished→.rb`,
		`E:\下载\动感弹珠 rb 谱面\RBHOT AC colette PACK\→unfinished→.rb`,
	} {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	t.Skip("fixture →unfinished→.rb not found (library layout changed)")
	return ""
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}

func TestWriteLoosePackInfoLocal(t *testing.T) {
	src := songFixture(t)
	dir := t.TempDir()
	dst := filepath.Join(dir, "100000688.rb")
	copyFile(t, src, dst)

	in := Info{Title: "Loose Edited", Artist: "Editor", BpmMin: 120, BpmMax: 128, Basic: 2, Medium: 5, Hard: 8}
	if err := writeLoosePackInfo("", "", "/sdcard/rb/songs/100000688.rb", dst, in); err != nil {
		t.Fatal(err)
	}
	o, err := openPackage(pkgRef{Path: dst})
	if err != nil {
		t.Fatal(err)
	}
	pl, got, err := o.info()
	o.Close()
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != in.Title || got.Artist != in.Artist {
		t.Fatalf("saved %q/%q, want %q/%q", got.Title, got.Artist, in.Title, in.Artist)
	}
	if pl.GetInt("BpmMax") != 128 {
		t.Fatalf("bpm max=%d, want 128", pl.GetInt("BpmMax"))
	}
}

func TestSaveRoundTrip(t *testing.T) {
	src := songFixture(t)
	dir := t.TempDir()
	dst := filepath.Join(dir, "100000688.rb")
	copyFile(t, src, dst)

	ref := pkgRef{Path: dst}
	o, err := openPackage(ref)
	if err != nil {
		t.Fatal(err)
	}
	keyIdx := o.keyIdx
	pl, info, err := o.info()
	if err != nil {
		t.Fatal(err)
	}
	o.Close()
	t.Logf("before: %q key=%d", info.Title, keyIdx)
	origTitle := info.Title

	info.Title = "Nostalgia Is Lost (Edited)"
	info.BpmMax = 174
	info.applyTo(pl)
	if _, err := savePackageInfo(ref, pl.Bytes(), backupStamp()); err != nil {
		t.Fatalf("save: %v", err)
	}

	o2, err := openPackage(ref)
	if err != nil {
		t.Fatal(err)
	}
	defer o2.Close()
	_, info2, err := o2.info()
	if err != nil {
		t.Fatal(err)
	}
	if info2.Title != "Nostalgia Is Lost (Edited)" || info2.BpmMax != 174 {
		t.Fatalf("metadata not saved: %+v", info2)
	}
	if !o2.has("info.bak") || !o2.has("backup") {
		t.Logf("entries: %v", o2.names())
	}
	// The backup must hold the previous, unedited metadata.
	backupRaw, err := o2.raw("info.bak")
	if err != nil {
		t.Fatal(err)
	}
	var prev []byte
	if keyIdx >= 0 {
		prev, err = bfDecipher(rbKeys[keyIdx], backupRaw)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		prev = backupRaw
	}
	prevPlist, err := parsePlist(prev)
	if err != nil {
		t.Fatalf("backup unreadable: %v", err)
	}
	if got := infoFromPlist(prevPlist).Title; got != origTitle {
		t.Fatalf("backup holds %q, want the original title %q", got, origTitle)
	}
	var backups []string
	for _, f := range o2.zr.File {
		if len(f.Name) > 0 && (f.Name == "info.bak" || (len(f.Name) > 7 && f.Name[:7] == "backup/")) {
			backups = append(backups, f.Name)
		}
	}
	t.Logf("backup entries: %v", backups)

	// Untouched entries must survive byte for byte.
	check := func(name string) {
		a, err1 := readEntryRaw(src, name)
		b, err2 := readEntryRaw(dst, name)
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: %v %v", name, err1, err2)
		}
		if len(a) != len(b) {
			t.Fatalf("%s changed size %d -> %d", name, len(a), len(b))
		}
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("%s differs at %d", name, i)
			}
		}
	}
	check("bgm")
	check("artwork")
	check("note_har")
	t.Log("untouched entries are byte identical")
}

func readEntryRaw(path, name string) ([]byte, error) {
	cl, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	for _, f := range cl.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, os.ErrNotExist
}

func (o *openPkg) names() []string {
	var out []string
	for _, f := range o.zr.File {
		out = append(out, f.Name)
	}
	return out
}
