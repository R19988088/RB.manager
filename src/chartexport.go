package main

// 解密谱面自动保存。
//
// 导入（拖入 / 打开）曲包后，后台把每个包里的 note_bas / note_med / note_har 解密出来，
// 以明文 RBFF 存到磁盘，一首歌一个文件夹（和 reflect-beat-plus-rb-format 的 RbDecrypt 输出一致）：
//
//	%LOCALAPPDATA%\RBManager\decrypted\<歌名>\note_bas.rbff
//	                                          \note_med.rbff
//	                                          \note_har.rbff
//
// 只写新文件，不碰原始 .rb（源包保持原来的加密状态）；已经存过且非空的谱面直接跳过，
// 所以重复导入同一批曲包只是几次 os.Stat。环境变量 RB_DECRYPT_DIR 可以换输出根目录，
// 命令行 `RBManager.exe -decrypt [-o 目录] <路径...>` 可以脱离界面批量导出。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const chartExportEnv = "RB_DECRYPT_DIR"

// chartExportRoot is where decrypted charts are saved.
func chartExportRoot() string {
	if d := strings.TrimSpace(os.Getenv(chartExportEnv)); d != "" {
		if abs, err := filepath.Abs(d); err == nil {
			return abs
		}
		return d
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "RBManager", "decrypted")
}

var winReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// safeChartDir turns a song / file name into something Windows accepts as a folder name.
func safeChartDir(s string) string {
	r := strings.NewReplacer(`\`, "_", `/`, "_", `:`, "_", `*`, "_", `?`, "_", `"`, "_", `<`, "_", `>`, "_", `|`, "_")
	s = strings.TrimSpace(r.Replace(s))
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "song"
	}
	if winReservedNames[strings.ToUpper(s)] {
		s = "_" + s
	}
	if runes := []rune(s); len(runes) > 80 {
		s = string(runes[:80])
	}
	return s
}

// refSongFolder is the per-song folder name: the .rb file name (or the entry name inside a big
// .zip) without the extension.
func refSongFolder(ref pkgRef) string {
	name := ref.Inner
	if name == "" {
		name = ref.Path
	}
	name = filepath.Base(name)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	return safeChartDir(name)
}

func chartPath(dir, entry string) string {
	return filepath.Join(dir, entry+".rbff")
}

// exportChartsForRef decrypts the three chart entries of one package into <root>/<song>/.
// It returns how many .rbff files were written; skipped is true when every chart was already
// on disk.
func exportChartsForRef(ref pkgRef, root string) (written int, skipped bool, err error) {
	dir := filepath.Join(root, refSongFolder(ref))
	need := false
	for _, name := range diffNames {
		if st, e := os.Stat(chartPath(dir, name)); e != nil || st.Size() == 0 {
			need = true
			break
		}
	}
	if !need {
		return 0, true, nil
	}
	o, err := openPackage(ref)
	if err != nil {
		return 0, false, err
	}
	defer o.Close()
	type chartFile struct {
		name string
		data []byte
	}
	var items []chartFile
	for _, name := range diffNames {
		if !o.has(name) {
			continue
		}
		raw, err := o.read(name)
		if err != nil {
			continue
		}
		// 还解不开 / 不是谱面（比如被封在 =RBHOT= 里）就别写半个文件出来。
		if len(raw) < 8 || string(raw[:4]) != "RBFF" {
			continue
		}
		items = append(items, chartFile{name, raw})
	}
	if len(items) == 0 {
		return 0, false, errors.New("没有可解密的谱面")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, false, err
	}
	for _, it := range items {
		dst := chartPath(dir, it.name)
		if st, e := os.Stat(dst); e == nil && st.Size() > 0 {
			continue
		}
		tmp := dst + ".tmp"
		if err := os.WriteFile(tmp, it.data, 0o644); err != nil {
			return written, false, err
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return written, false, err
		}
		written++
	}
	return written, false, nil
}

type chartExportStats struct {
	Songs   int // 这次真正写出谱面的歌曲数
	Files   int // 这次写出的 .rbff 文件数
	Skipped int // 之前已经存好、这次跳过的歌曲数
	Failed  int // 打不开 / 没有可解密谱面的包
}

// exportCharts runs exportChartsForRef over refs with a small worker pool. cancelled, when not
// nil, is polled between packages so a newer import can take over the (single) export slot.
func exportCharts(refs []pkgRef, root string, cancelled func() bool, workers int) chartExportStats {
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan pkgRef)
	var mu sync.Mutex
	var st chartExportStats
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ref := range jobs {
				if cancelled != nil && cancelled() {
					continue // 把队列排空然后退出
				}
				n, skipped, err := exportChartsForRef(ref, root)
				mu.Lock()
				switch {
				case skipped:
					st.Skipped++
				case err == nil && n > 0:
					st.Songs++
					st.Files += n
				default:
					st.Failed++
				}
				mu.Unlock()
			}
		}()
	}
	for _, ref := range refs {
		if cancelled != nil && cancelled() {
			break
		}
		jobs <- ref
	}
	close(jobs)
	wg.Wait()
	return st
}

// autoExportCharts is the import hook: after a batch of packages lands in the library, save
// their decrypted charts in the background. Only the newest import runs; an older one stops
// between packages.
func (a *App) autoExportCharts(gen int32, refs []pkgRef) {
	root := chartExportRoot()
	started := time.Now()
	st := exportCharts(refs, root, func() bool { return atomic.LoadInt32(&a.chartExportGen) != gen }, 3)
	if atomic.LoadInt32(&a.chartExportGen) != gen {
		return
	}
	uilog("chart export: songs=%d files=%d skipped=%d failed=%d in %v -> %s",
		st.Songs, st.Files, st.Skipped, st.Failed, time.Since(started).Round(time.Millisecond), root)
	if st.Songs == 0 && st.Files == 0 {
		return
	}
	a.setStatus(fmt.Sprintf("已自动保存 %d 首解密谱面（%d 个 .rbff）→ %s", st.Songs, st.Files, root), false)
	a.post(wmAppProgress)
}

// decryptCLI is `RBManager.exe -decrypt [-o 目录] <曲包/文件夹/zip...>`: the console
// counterpart of the import hook, for exporting a whole collection at once.
func decryptCLI(args []string) {
	root := chartExportRoot()
	var paths []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			if abs, err := filepath.Abs(args[i+1]); err == nil {
				root = abs
			} else {
				root = args[i+1]
			}
			i++
			continue
		}
		abs, _ := filepath.Abs(args[i])
		paths = append(paths, abs)
	}
	if len(paths) == 0 {
		fmt.Println("用法: RBManager.exe -decrypt [-o 输出目录] <曲包.rb | 文件夹 | .zip>...")
		return
	}
	var refs []pkgRef
	for _, p := range paths {
		rs, err := collectRefs(p, func(int) {})
		if err != nil {
			fmt.Printf("%s: %v\n", filepath.Base(p), err)
			continue
		}
		refs = append(refs, rs...)
	}
	seen := map[string]bool{}
	uniq := refs[:0]
	for _, r := range refs {
		if seen[r.Key()] {
			continue
		}
		seen[r.Key()] = true
		uniq = append(uniq, r)
	}
	refs = uniq
	fmt.Printf("输出目录: %s\n", root)
	t0 := time.Now()
	st := exportCharts(refs, root, nil, 4)
	fmt.Printf("共 %d 个包：写入 %d 首 / %d 个 .rbff，跳过 %d 首（已保存过），失败 %d 首，用时 %v\n",
		len(refs), st.Songs, st.Files, st.Skipped, st.Failed, time.Since(t0).Round(100*time.Millisecond))
}
