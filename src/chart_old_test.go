package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// buildV7Chart assembles a minimal first-generation RBFF file (32-byte header + 40-byte records)
// so the old-format parser can be checked without shipping a copyrighted chart.
type v7rec struct {
	spawn, travel int32
	from          uint16
	refl          []uint16
	side, ntype   uint8
	holdFrames    uint16
}

func buildV7Chart(version uint32, endTime int32, recs []v7rec) []byte {
	data := make([]byte, 32+40*len(recs))
	copy(data, "RBFF")
	binary.LittleEndian.PutUint32(data[4:], version)
	binary.LittleEndian.PutUint32(data[16:], binary.LittleEndian.Uint32([]byte{0, 0, 0x14, 0x43})) // 148.0
	binary.LittleEndian.PutUint32(data[20:], uint32(len(recs)))
	binary.LittleEndian.PutUint32(data[24:], uint32(endTime))
	for i, r := range recs {
		o := 32 + i*40
		binary.LittleEndian.PutUint32(data[o:], uint32(r.spawn))
		binary.LittleEndian.PutUint32(data[o+4:], uint32(r.travel))
		binary.LittleEndian.PutUint16(data[o+8:], uint16(i))
		from := r.from
		if from == 0 {
			from = 0xFFFF
		}
		binary.LittleEndian.PutUint16(data[o+10:], from)
		n := len(r.refl)
		if n > 4 {
			n = 4
		}
		data[o+13] = byte(n)
		for k := 0; k < 4; k++ {
			v := uint16(0xFFFF)
			if k < n {
				v = r.refl[k]
			}
			binary.LittleEndian.PutUint16(data[o+14+k*2:], v)
		}
		for k := 22; k < 30; k++ {
			data[o+k] = 0xFF
		}
		data[o+30] = r.side
		data[o+31] = r.ntype
		binary.LittleEndian.PutUint16(data[o+34:], r.holdFrames)
	}
	return data
}

func TestParseChartOldV7(t *testing.T) {
	raw := buildV7Chart(7, 105405, []v7rec{
		{spawn: -810, travel: 2431, side: 0},
		{spawn: 1621, travel: 1622, side: 1, ntype: 1, holdFrames: 48},
		{spawn: 3243, travel: 1622, side: 1, refl: []uint16{3}},
		{spawn: 4865, travel: 1622, from: 2, side: 1},
	})
	cd, err := parseChart(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cd.Version != 7 || cd.EndTime != 105405 || len(cd.Notes) != 4 {
		t.Fatalf("header: v=%d end=%d notes=%d", cd.Version, cd.EndTime, len(cd.Notes))
	}
	if cd.Notes[0].Hit != 1621 || cd.Notes[0].Side != 0 || cd.Notes[0].Type != 0 {
		t.Fatalf("n0: %+v", cd.Notes[0])
	}
	n1 := cd.Notes[1]
	if n1.Type != 1 || n1.Side != 1 || n1.HoldLen != 800 {
		t.Fatalf("n1 hold: type=%d side=%d hold=%d", n1.Type, n1.Side, n1.HoldLen)
	}
	if len(cd.Notes[2].Path) != 1 || cd.Notes[2].Path[0] != 3 {
		t.Fatalf("n2 reflect target: %v", cd.Notes[2].Path)
	}
	for i, n := range cd.Notes {
		if n.Lane < 0 || n.Lane >= chartLaneCount {
			t.Fatalf("note %d lane=%d not assigned", i, n.Lane)
		}
	}
	if cd.NotesEnd != len(raw) || cd.DataLen != len(raw) {
		t.Fatalf("len: notesEnd=%d dataLen=%d want %d", cd.NotesEnd, cd.DataLen, len(raw))
	}
}

func TestParseChartOldV6SameLayout(t *testing.T) {
	raw := buildV7Chart(6, 5000, []v7rec{{spawn: 0, travel: 100, side: 0}})
	cd, err := parseChart(raw)
	if err != nil || cd.Version != 6 || len(cd.Notes) != 1 {
		t.Fatalf("v6: %v %+v", err, cd)
	}
}

func TestParseChartOldRealV7(t *testing.T) {
	p := `E:\下载\动感弹珠 rb 谱面\RBHOT AC 初代 PACK\Shiny Sky.rb`
	st, err := os.Stat(p)
	if err != nil {
		t.Skip("sample pack not present")
	}
	o, err := openPackage(pkgRef{Path: p, Size: st.Size(), Mod: st.ModTime().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	raw, err := o.read("note_bas")
	if err != nil {
		t.Fatal(err)
	}
	cd, err := parseChart(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cd.Version != 7 || len(cd.Notes) != 230 || cd.EndTime != 105405 {
		t.Fatalf("v7 real: v=%d notes=%d end=%d", cd.Version, len(cd.Notes), cd.EndTime)
	}
	var p1, p2 int
	for _, n := range cd.Notes {
		if n.Side == 0 {
			p1++
		} else {
			p2++
		}
	}
	if p1 != 115 || p2 != 115 {
		t.Fatalf("sides: p1=%d p2=%d", p1, p2)
	}
}

func TestSafeChartDir(t *testing.T) {
	cases := map[string]string{
		"Normal Song":     "Normal Song",
		"a/b:c*d?e":       "a_b_c_d_e",
		"trailing. ":      "trailing",
		"CON":             "_CON",
		"":                "song",
		"†渚の小悪魔†":         "†渚の小悪魔†",
		" a\\b\"c<d>e|f ": "a_b_c_d_e_f",
	}
	for in, want := range cases {
		if got := safeChartDir(in); got != want {
			t.Errorf("safeChartDir(%q)=%q want %q", in, got, want)
		}
	}
	ref := pkgRef{Path: `C:\x\100000688.rb`}
	if got := refSongFolder(ref); got != "100000688" {
		t.Errorf("refSongFolder=%q", got)
	}
	ref2 := pkgRef{Path: `C:\x\big.zip`, Inner: `sub/ゆめ.rb`}
	if got := refSongFolder(ref2); got != "ゆめ" {
		t.Errorf("refSongFolder inner=%q", got)
	}
}

func TestExportChartsForRefReal(t *testing.T) {
	p := `E:\下载\动感弹珠 rb 谱面\RBHOT AC 初代 PACK\Shiny Sky.rb`
	st, err := os.Stat(p)
	if err != nil {
		t.Skip("sample pack not present")
	}
	root := t.TempDir()
	ref := pkgRef{Path: p, Size: st.Size(), Mod: st.ModTime().Unix()}
	n, skipped, err := exportChartsForRef(ref, root)
	if err != nil || skipped || n != 3 {
		t.Fatalf("export: n=%d skipped=%v err=%v", n, skipped, err)
	}
	for _, name := range diffNames {
		raw, err := os.ReadFile(filepath.Join(root, "Shiny Sky", name+".rbff"))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw[:4]) != "RBFF" {
			t.Fatalf("%s is not RBFF", name)
		}
	}
	// Second pass: everything is already there, nothing is rewritten.
	n, skipped, err = exportChartsForRef(ref, root)
	if err != nil || !skipped || n != 0 {
		t.Fatalf("second export: n=%d skipped=%v err=%v", n, skipped, err)
	}
}
