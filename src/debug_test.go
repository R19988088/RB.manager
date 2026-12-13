package main

import (
	"archive/zip"
	"io"
	"testing"
)

func TestPlistPlain(t *testing.T) {
	cl, err := zip.OpenReader(`E:\下载\动感弹珠 rb 谱面\RBHOT AC colette PACK\→unfinished→.rb`)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	var raw []byte
	for _, f := range cl.File {
		if f.Name == "info" {
			rc, _ := f.Open()
			raw, _ = io.ReadAll(rc)
			rc.Close()
		}
	}
	t.Logf("len=%d head=%q", len(raw), string(raw[:40]))
	p, err := parsePlist(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, e := range p.Entries {
		t.Logf("%s = %+v", e.Key, e.Val)
	}
}

func TestBfKnown(t *testing.T) {
	cl, err := zip.OpenReader(`E:\下载\动感弹珠 rb 谱面\RBHOT AC colette PACK\→unfinished→.rb`)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	var raw []byte
	for _, f := range cl.File {
		if f.Name == "info" {
			rc, _ := f.Open()
			raw, _ = io.ReadAll(rc)
			rc.Close()
		}
	}
	for i := range rbKeys {
		out, err := bfDecipher(rbKeys[i], raw)
		if err != nil {
			t.Logf("key %d: err %v", i, err)
			continue
		}
		t.Logf("key %d: %q", i, string(out[:minInt(60, len(out))]))
		if _, err := parsePlist(out); err == nil {
			t.Logf("key %d: plist OK", i)
		} else {
			t.Logf("key %d: plist err %v", i, err)
		}
	}
}

