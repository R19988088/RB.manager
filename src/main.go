package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-selftest" {
		selftest(os.Args[2:])
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "-audiotest" {
		audiotest(os.Args[2])
		return
	}
	var initial []string
	for _, p := range os.Args[1:] {
		if abs, err := filepath.Abs(p); err == nil {
			initial = append(initial, abs)
		}
	}
	runUI(initial)
}

func audiotest(path string) {
	abs, _ := filepath.Abs(path)
	st, err := os.Stat(abs)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	ref := pkgRef{Path: abs, Size: st.Size(), Mod: st.ModTime().Unix()}
	for _, kind := range []string{"pre", "bgm"} {
		out, err := extractAudio(ref, kind)
		if err != nil {
			fmt.Println(kind, "extract:", err)
			continue
		}
		p := &mciPlayer{alias: "rbtestaudio"}
		if err := p.Open(out); err != nil {
			fmt.Println(kind, "open:", err)
			continue
		}
		fmt.Println(kind, "len:", p.Length(), "mode:", p.Mode(), "file:", out)
		p.Play()
		time.Sleep(700 * time.Millisecond)
		fmt.Println(kind, "pos:", p.Position(), "mode:", p.Mode())
		p.Close()
	}
}

func selftest(args []string) {
	for _, p := range args {
		abs, _ := filepath.Abs(p)
		st, err := os.Stat(abs)
		if err != nil {
			fmt.Println("ERR", err)
			continue
		}
		ref := pkgRef{Path: abs, Size: st.Size(), Mod: st.ModTime().Unix()}
		o, err := openPackage(ref)
		if err != nil {
			fmt.Println("OPEN FAIL", filepath.Base(abs), err)
			continue
		}
		_, info, err := o.info()
		if err != nil {
			fmt.Println("INFO FAIL", err)
			o.Close()
			continue
		}
		fmt.Printf("%s key=%d id=%d %q / %q  B%d M%d H%d  bpm=%d\n",
			filepath.Base(abs), o.keyIdx, info.ID, info.Title, info.Artist, info.Basic, info.Medium, info.Hard, info.BpmMax)
		if raw, err := o.read("artwork"); err == nil {
			img, err := decodeImage(raw)
			if err != nil {
				fmt.Println("   cover:", err)
			} else {
				b := img.Bounds()
				fmt.Printf("   cover: %dx%d (cgbi=%v)\n", b.Dx(), b.Dy(), isCgBI(raw))
			}
		}
		for _, d := range []string{"note_bas", "note_med", "note_har"} {
			if raw, err := o.read(d); err == nil {
				cd, err := parseChart(raw)
				if err != nil {
					fmt.Println("   ", d, "chart:", err)
				} else {
					var p1, p2 int
					for _, n := range cd.Notes {
						if n.Side == 0 {
							p1++
						} else {
							p2++
						}
					}
					lanes := make([]int, 7)
					free := 0
					for _, n := range cd.Notes {
						if n.Lane >= 0 && n.Lane < 7 {
							lanes[n.Lane]++
						}
						if n.Free {
							free++
						}
					}
					fmt.Printf("   %s: v%d notes=%d p1=%d p2=%d end=%dms lanes=%v free=%d slides=%d notesEnd=%d dataLen=%d\n", d, cd.Version, len(cd.Notes), p1, p2, cd.EndTime, lanes, free, cd.SlideSeen, cd.NotesEnd, cd.DataLen)
					for k := 0; k < 4 && k < len(cd.Notes); k++ {
						n := cd.Notes[k]
						fmt.Printf("     n%d target=%v flags=%#x side=%d type=%d hold=%d path=%v hit=%d\n",
							k, n.Target, n.Flags, n.Side, n.Type, n.HoldLen, n.Path, n.Hit)
					}
				}
			}
		}
		o.Close()
	}
}
