package main

import "testing"

func TestPhoneCategoryMatchTitleFallback(t *testing.T) {
	a := &App{phone: newPhoneState()}
	cats := newCategoryFile()
	cats.Categories = append(cats.Categories, SongCategory{ID: "c1", Name: "新分类", Visible: true})
	a.phone.cats = cats
	a.phone.catSel = "c1"

	local := Song{ID: 0, Key: "local:one", Title: "One More Time (音乐弹球Ver.)"}
	if got := songTitleCatKey(local); got == "" {
		t.Fatal("empty title key")
	}
	cats.Titles[songTitleCatKey(local)] = "c1"
	a.phone.cats = cats

	phone := Song{ID: 0, Key: "phone:/sdcard/rb/songs/One More Time (音乐弹球Ver.).rb", Title: local.Title}
	if !a.phoneCategoryMatch(phone) {
		t.Fatal("phone copy did not inherit the title-based category")
	}
	a.phone.catSel = "c2"
	if a.phoneCategoryMatch(phone) {
		t.Fatal("phone copy matched the wrong category")
	}
}

func TestRemoteCategoryMatch(t *testing.T) {
	a := &App{phone: newPhoneState()}
	cats := newCategoryFile()
	cats.Categories = append(cats.Categories, SongCategory{ID: "c1", Name: "新分类", Visible: true})
	cats.Assign[remoteCatKey("/sdcard/rb/songs/Test.rb")] = "c1"
	a.phone.cats = cats
	a.phone.catSel = "c1"
	s := Song{ID: 12, Key: "phone:/sdcard/rb/songs/Test.rb", Remote: "/sdcard/rb/songs/Test.rb", Title: "Test"}
	if !a.phoneCategoryMatch(s) {
		t.Fatal("remote path was not matched to its category")
	}
}

func TestLoosePhoneSongEditable(t *testing.T) {
	a := &App{}
	a.songs = []Song{{Key: "phone:/sdcard/rb/songs/Test.rb", Phone: true, Remote: "/sdcard/rb/songs/Test.rb", Title: "Test"}}
	a.filtered = []int{0}
	a.sel = 0
	a.selAnchor = 0
	if !a.phoneInfoEditable() {
		t.Fatal("loose phone .rb should expose the metadata editor")
	}
}

func TestAssignSongsBulk(t *testing.T) {
	a := &App{}
	a.songs = []Song{
		{Key: "a", ID: 0, Title: "A"},
		{Key: "b", ID: 0, Title: "B"},
		{Key: "c", ID: 0, Title: "C"},
	}
	a.filtered = []int{0, 1, 2}
	a.sel = 2
	a.selAnchor = 0
	cats := newCategoryFile()
	cats.Categories = append(cats.Categories, SongCategory{ID: "c1", Name: "新分类", Visible: true})
	a.phone.cats = cats

	a.phoneAssignSongs(a.selectedSongKeys(), "c1")
	for _, s := range a.songs {
		if got := a.phone.cats.Assign[songCatKey(s)]; got != "c1" {
			t.Fatalf("%s assigned to %q, want c1", s.Title, got)
		}
	}
}

func TestSelectionRange(t *testing.T) {
	a := &App{filtered: []int{0, 1, 2, 3}, sel: 3, selAnchor: 1}
	lo, hi := a.selectionRange()
	if lo != 1 || hi != 3 {
		t.Fatalf("range=%d..%d, want 1..3", lo, hi)
	}
	a.selAnchor = 2
	a.sel = 2
	lo, hi = a.selectionRange()
	if lo != 2 || hi != 2 {
		t.Fatalf("single range=%d..%d, want 2..2", lo, hi)
	}
}
