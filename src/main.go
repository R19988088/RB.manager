package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-selftest" {
		selftest(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "-scan" {
		scanEncryption(os.Args[2:])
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

// scanEncryption classifies packages as plaintext or BFCodec and reports which key they use.
// It never writes to the packages.
func scanEncryption(args []string) {
	var files []string
	outPath := ""
	for i := 0; i < len(args); i++ {
		p := args[i]
		if p == "-o" && i+1 < len(args) {
			outPath, _ = filepath.Abs(args[i+1])
			i++
			continue
		}
		abs, _ := filepath.Abs(p)
		st, err := os.Stat(abs)
		if err != nil {
			fmt.Println("ERR", err)
			continue
		}
		if !st.IsDir() {
			files = append(files, abs)
			continue
		}
		_ = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".rb" || ext == ".zip" {
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(files)

	var plain int
	var keyed [2]int
	var failed, total int
	keyName := func(i int) string {
		if i >= 0 && i < len(rbKeyPassphrases) {
			return rbKeyPassphrases[i]
		}
		return ""
	}
	var report *strings.Builder
	if outPath != "" {
		report = &strings.Builder{}
		report.WriteString("状态,口令,来源包,内嵌条目,包大小\n")
	}
	for _, f := range files {
		var refs []pkgRef
		if strings.EqualFold(filepath.Ext(f), ".zip") {
			rs, err := listRbEntries(f)
			if err != nil {
				fmt.Printf("ZIP FAIL %s: %v\n", filepath.Base(f), err)
				continue
			}
			refs = rs
		} else {
			st, _ := os.Stat(f)
			refs = []pkgRef{{Path: f, Size: st.Size(), Mod: st.ModTime().Unix()}}
		}
		for _, ref := range refs {
			total++
			o, err := openPackage(ref)
			if err != nil {
				failed++
				fmt.Printf("  FAIL %s: %v\n", ref.Display(), err)
				if report != nil {
					report.WriteString(fmt.Sprintf("无法读取,%s,\"%s\",\"%s\",%d\n",
						csvSafe(err.Error()), csvSafe(filepath.Base(ref.Path)), csvSafe(ref.Inner), ref.Size))
				}
				continue
			}
			idx := o.keyIdx
			o.Close()
			if idx < 0 {
				plain++
			} else {
				keyed[idx]++
			}
			if report != nil {
				report.WriteString(fmt.Sprintf("%s,\"%s\",\"%s\",\"%s\",%d\n",
					encLabel(idx), csvSafe(keyName(idx)), csvSafe(filepath.Base(ref.Path)),
					csvSafe(ref.Inner), ref.Size))
			}
		}
	}
	fmt.Printf("\n共 %d 个包：明文 %d，口令① %d，口令② %d，失败 %d\n",
		total, plain, keyed[0], keyed[1], failed)
	if keyed[0] > 0 {
		fmt.Printf("  口令① = %q\n", keyName(0))
	}
	if keyed[1] > 0 {
		fmt.Printf("  口令② = %q\n", keyName(1))
	}
	if report != nil {
		// UTF-8 BOM so Excel opens the Chinese headers correctly.
		if err := os.WriteFile(outPath, append([]byte{0xEF, 0xBB, 0xBF}, []byte(report.String())...), 0o644); err != nil {
			fmt.Println("写清单失败:", err)
		} else {
			fmt.Printf("清单已写入 %s\n", outPath)
		}
	}
}

func csvSafe(s string) string {
	return strings.ReplaceAll(s, "\"", "\"\"")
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
