package main

import "testing"

func TestCategoryLayout(t *testing.T) {
	for _, w := range []float64{1180, 1500, 1920} {
		a := &App{}
		a.phone = newPhoneState()
		a.phone.connected = true
		a.phoneMode = true
		a.cw, a.ch = w, 900
		a.computeLayout()
		if a.layout.catRail.W <= 0 {
			t.Fatalf("w=%.0f category rail not laid out: %+v", w, a.layout.catRail)
		}
		if a.layout.list.W < 200 {
			t.Fatalf("w=%.0f song list too narrow: %+v", w, a.layout.list)
		}
		if a.layout.list.X <= a.layout.catRail.right() {
			t.Fatalf("w=%.0f song list overlaps category rail: list=%+v rail=%+v", w, a.layout.list, a.layout.catRail)
		}
		if a.layout.list.right() > a.layout.lib.right() {
			t.Fatalf("w=%.0f song list exceeds library: list=%+v lib=%+v", w, a.layout.list, a.layout.lib)
		}
	}
}

func TestCategoryCountsAndDelete(t *testing.T) {
	c := newCategoryFile()
	c.Categories = []SongCategory{{ID: "a", Name: "A", Visible: true}, {ID: "b", Name: "B", Visible: false}}
	c.Assign["1"] = "a"
	c.Assign["2"] = "a"
	c.Assign["3"] = "b"
	if n := c.count("a"); n != 2 {
		t.Fatalf("count a = %d", n)
	}
	if n := c.count(""); n != 0 {
		t.Fatalf("uncategorized = %d", n)
	}
}
