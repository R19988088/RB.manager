// rb6conv 把 REFLEC BEAT 悠久のリフレシア（RB6）的 data 目录还原为 REFLEC BEAT plus 的 .rb 曲包。
//
// 素材来源（全部取自 contents 目录）：
//
//	modules/reflecbeat.dll            歌表（曲名/作者/BPM/难度/音源名）
//	data/sound/2dx2/<snd>.2dx         bgm，<snd>_pre.2dx 是 10 秒试听
//	data/sound/ply2/<snd>_{b,m,h}.ply 谱面（RBFF v20，b=Basic m=Medium h=Hard，w=White 不用）
//	data/graphics_jacket2/<id>.ifs    封面贴图（用 ifstools 解成 PNG）
//	data/graphics_font/*.ttc          标题/作者字图用的字体（游戏里就是实时用这些字体画的）
//
// 产物：每首歌一个明文 ZIP（16 个条目，与官方 plus 包一致），
// info/note_*/bgm/pre/artwork(+2x)/title_*/artist_*。
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

// ---------------------------------------------------------------- 歌表

type Song struct {
	ID     string // 悠久 4 字符 id，如 1k01
	Title  string
	Artist string
	Snd    string // 音源名，如 1k01_colorful
	BpmMin int
	BpmMax int
	Lv     [4]int // Basic, Medium, Hard, White(255=无)
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func decodeSJIS(b []byte) string {
	b = []byte(cstr(b))
	s, _, err := transform.String(japanese.ShiftJIS.NewDecoder(), string(b))
	if err != nil {
		return strings.TrimSpace(string(b))
	}
	return strings.TrimSpace(s)
}

// parseTable 复刻 reflecbeat.dll 里 556 字节一条的歌表：id 4 字节 + 28 个 0，
// 块内 +296 处再次出现同一个 id。
func parseTable(dll []byte) []Song {
	var out []Song
	for i := 0; i+556 <= len(dll); i++ {
		if dll[i] < '0' || dll[i] > '9' {
			continue
		}
		if dll[i+1] < 'a' || dll[i+1] > 'z' {
			continue
		}
		if dll[i+2] < '0' || dll[i+2] > '9' || dll[i+3] < '0' || dll[i+3] > '9' {
			continue
		}
		if !bytes.Equal(dll[i+4:i+32], make([]byte, 28)) {
			continue
		}
		if string(dll[i+296:i+300]) != string(dll[i:i+4]) {
			continue
		}
		s := Song{
			ID:     string(dll[i : i+4]),
			Title:  decodeSJIS(dll[i+32 : i+160]),
			Artist: decodeSJIS(dll[i+160 : i+288]),
			BpmMin: int(binary.LittleEndian.Uint16(dll[i+432:])),
			BpmMax: int(binary.LittleEndian.Uint16(dll[i+434:])),
			Snd:    cstr(dll[i+461 : i+493]),
		}
		for k := 0; k < 4; k++ {
			s.Lv[k] = int(dll[i+436+k])
		}
		out = append(out, s)
		i += 555
	}
	return out
}

// synthID 把悠久 id 编成 9 位数字 ID（plus 的 ID 字段是 9 位整数）：
// "9" + 章节号 + 类别字母(0-7) + 序号 + "0000"，如 1k01 → 910010000。
func synthID(id string) int {
	if len(id) != 4 {
		return 0
	}
	c1 := int(id[0] - '0')
	c2 := 9
	switch id[1] {
	case 'k':
		c2 = 0
	case 'l':
		c2 = 1
	case 't':
		c2 = 2
	case 'm':
		c2 = 3
	case 'u':
		c2 = 4
	case 'z':
		c2 = 5
	case 'r':
		c2 = 6
	case 'w':
		c2 = 7
	}
	n := int(id[2]-'0')*10 + int(id[3]-'0')
	return 900000000 + c1*10000000 + c2*1000000 + n*10000
}

// ---------------------------------------------------------------- info plist

func xmlEsc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func strTag(k, v string) string {
	return "\t<key>" + k + "</key>\n\t<string>" + xmlEsc(v) + "</string>\n"
}

func intTag(k string, v int) string {
	return "\t<key>" + k + "</key>\n\t<integer>" + strconv.Itoa(v) + "</integer>\n"
}

func buildInfo(s Song, id int) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	b.WriteString(strTag("ArtistName", s.Artist))
	b.WriteString(strTag("ArtistNameHira", ""))
	b.WriteString(strTag("ArtistNameRoman", ""))
	basic, med, hard := s.Lv[0], s.Lv[1], s.Lv[2]
	if basic == 255 {
		basic = 0
	}
	if med == 255 {
		med = 0
	}
	if hard == 255 {
		hard = 0
	}
	b.WriteString(intTag("Basic", basic))
	b.WriteString(intTag("BpmMax", s.BpmMax))
	b.WriteString(intTag("BpmMin", s.BpmMin))
	b.WriteString(intTag("Hard", hard))
	b.WriteString(intTag("ID", id))
	b.WriteString(intTag("Medium", med))
	b.WriteString(strTag("MusicName", s.Title))
	b.WriteString(strTag("MusicNameHira", ""))
	b.WriteString(strTag("MusicNameRoman", ""))
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}

// ---------------------------------------------------------------- 音频

// wavFrom2dx 从 .2dx 里切出内嵌的 RIFF WAVE（放在文件头后面，直接找 "RIFF"）。
func wavFrom2dx(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	head := b
	if len(head) > 512 {
		head = head[:512]
	}
	idx := bytes.Index(head, []byte("RIFF"))
	if idx < 0 || idx+8 > len(b) || string(b[idx+8:idx+12]) != "WAVE" {
		return nil, errors.New("2dx 里没找到 RIFF WAVE")
	}
	return b[idx:], nil
}

var m4aDrop = map[string]bool{"edts": true, "sgpd": true, "sbgp": true}
var m4aContainers = map[string]bool{"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true}

// fixM4A 去掉 plus 客户端不认的 edts / sgpd / sbgp 盒子（同时修正父盒子大小）。
func fixM4A(d []byte) []byte {
	return filterM4ABoxes(d, 0, len(d))
}

func filterM4ABoxes(d []byte, off, end int) []byte {
	var out []byte
	for off+8 <= end {
		size := int(binary.BigEndian.Uint32(d[off:]))
		typ := string(d[off+4 : off+8])
		hdr := 8
		if size == 1 {
			if off+16 > end {
				break
			}
			size = int(binary.BigEndian.Uint64(d[off+8:]))
			hdr = 16
		}
		if size == 0 {
			size = end - off
		}
		if size < hdr || off+size > end {
			break
		}
		boxEnd := off + size
		if !m4aDrop[typ] {
			if m4aContainers[typ] {
				children := filterM4ABoxes(d, off+hdr, boxEnd)
				h := make([]byte, hdr)
				copy(h, d[off:off+hdr])
				if hdr == 8 {
					binary.BigEndian.PutUint32(h[0:], uint32(hdr+len(children)))
				} else {
					binary.BigEndian.PutUint64(h[8:], uint64(hdr+len(children)))
				}
				out = append(out, h...)
				out = append(out, children...)
			} else {
				out = append(out, d[off:boxEnd]...)
			}
		}
		off = boxEnd
	}
	return out
}

// transcode 把 2dx 转成 plus 能播的 m4a：AAC-LC 44.1kHz 立体声 128k、ftyp mp42、无 edts/sgpd。
func transcode(ffmpeg, twoDxPath, tmpDir, tag string) ([]byte, error) {
	wav, err := wavFrom2dx(twoDxPath)
	if err != nil {
		return nil, err
	}
	in := filepath.Join(tmpDir, tag+".wav")
	out := filepath.Join(tmpDir, tag+".m4a")
	defer os.Remove(in)
	defer os.Remove(out)
	if err := os.WriteFile(in, wav, 0o644); err != nil {
		return nil, err
	}
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-i", in, "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2",
		"-brand", "mp42", "-use_editlist", "0", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(string(msg)))
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	b = fixM4A(b)
	if len(b) < 12 || string(b[4:8]) != "ftyp" || string(b[8:12]) != "mp42" {
		return nil, errors.New("转码结果不是 mp42")
	}
	return b, nil
}

// ---------------------------------------------------------------- 图片

// upscale2x 把封面放大到 2 倍做 artwork2x。
func upscale2x(srcPNG []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(srcPNG))
	if err != nil {
		return nil, err
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, sw*2, sh*2))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type fontSet struct {
	title1x, title2x font.Face
	artist1x, artist2x font.Face
}

func loadFonts(fontDir string) (*fontSet, error) {
	load := func(name string, index int, size float64) (font.Face, error) {
		b, err := os.ReadFile(filepath.Join(fontDir, name))
		if err != nil {
			return nil, err
		}
		c, err := sfnt.ParseCollection(b)
		if err != nil {
			return nil, err
		}
		f, err := c.Font(index)
		if err != nil {
			return nil, err
		}
		return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	}
	fs := &fontSet{}
	var err error
	// 标题用 平成ゴシック W9（和游戏里标题字最接近），作者用 W7 小一号。
	if fs.title2x, err = load("df-heiseigothic-w9.ttc", 0, 36); err != nil {
		return nil, err
	}
	if fs.title1x, err = load("df-heiseigothic-w9.ttc", 0, 18); err != nil {
		return nil, err
	}
	if fs.artist2x, err = load("df-heiseigothic-w7.ttc", 0, 28); err != nil {
		return nil, err
	}
	if fs.artist1x, err = load("df-heiseigothic-w7.ttc", 0, 14); err != nil {
		return nil, err
	}
	return fs, nil
}

// renderText 把一行文字画成透明底 PNG，裁到墨迹边框。white=true 画白字，否则黑字。
func renderText(face font.Face, text string, white bool) []byte {
	if strings.TrimSpace(text) == "" {
		text = " "
	}
	w := font.MeasureString(face, text).Ceil()
	m := face.Metrics()
	ascent, descent := m.Ascent.Ceil(), m.Descent.Ceil()
	pad := 2
	W, H := w+pad*2, ascent+descent+pad*2
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	col := color.RGBA{0, 0, 0, 255}
	if white {
		col = color.RGBA{255, 255, 255, 255}
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(pad, pad+ascent),
	}
	d.DrawString(text)
	// 裁到 alpha 非零的包围盒 +1px 边
	minX, minY, maxX, maxY := W, H, -1, -1
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			if img.Pix[y*img.Stride+x*4+3] != 0 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX {
		minX, minY, maxX, maxY = 0, 0, 0, 0
	}
	x0, y0 := minX-1, minY-1
	x1, y1 := maxX+2, maxY+2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > W {
		x1 = W
	}
	if y1 > H {
		y1 = H
	}
	crop := image.NewRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	draw.Draw(crop, crop.Bounds(), img, image.Pt(x0, y0), draw.Src)
	var buf bytes.Buffer
	_ = png.Encode(&buf, crop)
	return buf.Bytes()
}

// ---------------------------------------------------------------- zip

type zipEntry struct {
	name string
	data []byte
}

func writeRB(path string, entries []zipEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
		if _, err := w.Write(e.data); err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// ---------------------------------------------------------------- 主流程

func sanitizeName(s string) string {
	bad := `<>:"/\|?*`
	var b strings.Builder
	for _, r := range s {
		if r < 32 || strings.ContainsRune(bad, r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	out = strings.TrimRight(out, ". ")
	if out == "" {
		out = "untitled"
	}
	if utf8.RuneCountInString(out) > 80 {
		rs := []rune(out)
		out = string(rs[:80])
	}
	return out
}

func findJacketPNG(dir, id string) string {
	p := filepath.Join(dir, id+"_ifs", "tex", id+".png")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	// 兜底：在该 ifs 的输出目录里找任意一张 png
	var found string
	filepath.Walk(filepath.Join(dir, id+"_ifs"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".png") && found == "" {
			found = path
		}
		return nil
	})
	return found
}

func main() {
	contents := flag.String("contents", `E:\下载\动感弹珠 rb 悠久 contents\contents`, "悠久 contents 目录")
	outDir := flag.String("out", `E:\下载\动感弹珠 rb 谱面\悠久还原`, "输出目录")
	workDir := flag.String("work", filepath.Join(os.TempDir(), "rb6conv"), "临时/缓存目录（封面 PNG、转码临时文件）")
	only := flag.String("only", "", "只转换这些 id，逗号分隔")
	limit := flag.Int("limit", 0, "最多处理多少首（调试）")
	jobs := flag.Int("jobs", 4, "并行数")
	ffmpeg := flag.String("ffmpeg", "ffmpeg", "ffmpeg 可执行文件")
	ifstools := flag.String("ifstools", "", "ifstools 可执行文件（不给就找 PATH 或 work 目录）")
	force := flag.Bool("force", false, "覆盖已存在的输出 .rb")
	keepWB := flag.Bool("keep-white", false, "（保留参数，无实际作用）")
	flag.Parse()
	_ = keepWB

	dataDir := filepath.Join(*contents, "data")
	jacketDir := filepath.Join(dataDir, "graphics_jacket2")
	sndDir := filepath.Join(dataDir, "sound", "2dx2")
	plyDir := filepath.Join(dataDir, "sound", "ply2")
	fontDir := filepath.Join(dataDir, "graphics_font")

	dll, err := os.ReadFile(filepath.Join(*contents, "modules", "reflecbeat.dll"))
	if err != nil {
		fmt.Println("读取 dll 失败:", err)
		os.Exit(1)
	}
	songs := parseTable(dll)
	fmt.Printf("歌表: %d 条\n", len(songs))

	// 清点素材
	listSet := func(dir string, match func(string) bool) map[string]bool {
		m := map[string]bool{}
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if !e.IsDir() && match(e.Name()) {
				m[e.Name()] = true
			}
		}
		return m
	}
	jackets := listSet(jacketDir, func(n string) bool { return strings.HasSuffix(strings.ToLower(n), ".ifs") })
	audios := listSet(sndDir, func(n string) bool { return strings.HasSuffix(n, ".2dx") && !strings.HasSuffix(n, "_pre.2dx") })
	chBottom := listSet(plyDir, func(n string) bool { return strings.HasSuffix(n, "_b.ply") })
	chMid := listSet(plyDir, func(n string) bool { return strings.HasSuffix(n, "_m.ply") })
	chHigh := listSet(plyDir, func(n string) bool { return strings.HasSuffix(n, "_h.ply") })
	fileSize := func(p string) int64 {
		if st, err := os.Stat(p); err == nil {
			return st.Size()
		}
		return 0
	}

	onlySet := map[string]bool{}
	if *only != "" {
		for _, s := range strings.Split(*only, ",") {
			onlySet[strings.TrimSpace(s)] = true
		}
	}

	var todo []Song
	skipped := map[string]int{}
	for _, s := range songs {
		if len(onlySet) > 0 && !onlySet[s.ID] {
			continue
		}
		var why string
		switch {
		case s.Title == "":
			why = "无曲名"
		case !jackets[s.ID+".ifs"]:
			why = "无封面"
		case !audios[s.Snd+".2dx"]:
			why = "无音频"
		case fileSize(filepath.Join(sndDir, s.Snd+"_pre.2dx")) < 20000:
			why = "无试听"
		case !chBottom[s.Snd+"_b.ply"] || !chMid[s.Snd+"_m.ply"] || !chHigh[s.Snd+"_h.ply"]:
			why = "缺谱面"
		}
		if why != "" {
			skipped[why]++
			continue
		}
		todo = append(todo, s)
	}
	if *limit > 0 && len(todo) > *limit {
		todo = todo[:*limit]
	}
	fmt.Printf("可还原: %d 首（跳过 %v）\n", len(todo), skipped)

	if err := os.MkdirAll(*workDir, 0o755); err != nil {
		fmt.Println("创建临时目录失败:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Println("创建输出目录失败:", err)
		os.Exit(1)
	}

	// 1) 封面：ifstools 批量解包（把缺的封面一次解出来）
	jout := filepath.Join(*workDir, "jackets")
	os.MkdirAll(jout, 0o755)
	ifst := *ifstools
	if ifst == "" {
		if p := filepath.Join(*workDir, "ifstools.exe"); fileSize(p) > 0 {
			ifst = p
		} else if p, err := exec.LookPath("ifstools"); err == nil {
			ifst = p
		} else if p := `E:\cgotmp\ifsenv\Scripts\ifstools.exe`; fileSize(p) > 0 {
			ifst = p
		}
	}
	var needExtract []string
	for _, s := range todo {
		if findJacketPNG(jout, s.ID) == "" {
			needExtract = append(needExtract, filepath.Join(jacketDir, s.ID+".ifs"))
		}
	}
	if len(needExtract) > 0 {
		if ifst == "" || fileSize(ifst) == 0 {
			fmt.Println("找不到 ifstools，无法解封面")
			os.Exit(1)
		}
		fmt.Printf("解封面 %d 个...\n", len(needExtract))
		const batch = 120
		for i := 0; i < len(needExtract); i += batch {
			j := i + batch
			if j > len(needExtract) {
				j = len(needExtract)
			}
			args := append([]string{"-e", "-y", "-o", jout}, needExtract[i:j]...)
			cmd := exec.Command(ifst, args...)
			cmd.Stdout = nil
			cmd.Stderr = nil
			if err := cmd.Run(); err != nil {
				fmt.Printf("ifstools 批次 %d 失败: %v\n", i/batch, err)
			}
		}
		missing := 0
		for _, s := range todo {
			if findJacketPNG(jout, s.ID) == "" {
				missing++
			}
		}
		fmt.Printf("封面解包完成，仍缺 %d 个\n", missing)
	}

	// opentype.Face 内部带可复用的光栅缓冲，不能跨 goroutine 共用：每个 worker 各加载一套。
	if _, err := loadFonts(fontDir); err != nil {
		fmt.Println("加载字体失败:", err)
		os.Exit(1)
	}

	// 2) 并行转换
	usedIDs := map[int]bool{}
	type result struct {
		song Song
		out  string
		err  error
	}
	var (
		mu       sync.Mutex
		usedName = map[string]bool{}
		results  []result
		done     int64
	)
	// 文件名冲突：先到先得
	reserveName := func(s Song) string {
		base := sanitizeName(s.Title)
		name := base + ".rb"
		if usedName[name] {
			name = fmt.Sprintf("%s [%s].rb", base, s.ID)
		}
		usedName[name] = true
		return filepath.Join(*outDir, name)
	}

	work := make(chan Song)
	var wg sync.WaitGroup
	for w := 0; w < *jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fs, ferr := loadFonts(fontDir)
			for s := range work {
				if ferr != nil {
					mu.Lock()
					results = append(results, result{song: s, err: ferr})
					mu.Unlock()
					atomic.AddInt64(&done, 1)
					continue
				}
				mu.Lock()
				id := synthID(s.ID)
				for usedIDs[id] {
					id++
				}
				usedIDs[id] = true
				outPath := reserveName(s)
				mu.Unlock()
				_, statErr := os.Stat(outPath)
				if statErr == nil && !*force {
					mu.Lock()
					results = append(results, result{song: s, out: outPath + " (已存在，跳过)"})
					mu.Unlock()
					atomic.AddInt64(&done, 1)
					continue
				}
				err := convertSong(s, id, fs, ifst, *ffmpeg, *workDir, jout, jacketDir, sndDir, plyDir, outPath)
				mu.Lock()
				results = append(results, result{song: s, out: outPath, err: err})
				mu.Unlock()
				n := atomic.AddInt64(&done, 1)
				if n%25 == 0 || int(n) == len(todo) {
					fmt.Printf("进度 %d/%d\n", n, len(todo))
				}
			}
		}()
	}
	for _, s := range todo {
		work <- s
	}
	close(work)
	wg.Wait()

	// 3) 汇总
	okCount := 0
	var fails []result
	for _, r := range results {
		if r.err != nil {
			fails = append(fails, r)
		} else {
			okCount++
		}
	}
	sort.Slice(fails, func(i, j int) bool { return fails[i].song.ID < fails[j].song.ID })
	fmt.Printf("完成: 成功 %d，失败 %d，输出目录 %s\n", okCount, len(fails), *outDir)
	for i, r := range fails {
		if i >= 30 {
			fmt.Printf("  ...还有 %d 个失败\n", len(fails)-i)
			break
		}
		fmt.Printf("  FAIL %s %s: %v\n", r.song.ID, r.song.Title, r.err)
	}
	if len(fails) > 0 {
		os.Exit(2)
	}
}

func convertSong(s Song, id int, fs *fontSet, ifst, ffmpeg, workDir, jout, jacketDir, sndDir, plyDir, outPath string) error {
	// 封面
	jp := findJacketPNG(jout, s.ID)
	if jp == "" {
		return errors.New("封面 PNG 缺失")
	}
	art, err := os.ReadFile(jp)
	if err != nil {
		return fmt.Errorf("读封面: %w", err)
	}
	art2, err := upscale2x(art)
	if err != nil {
		return fmt.Errorf("封面放大: %w", err)
	}

	// 谱面
	readPly := func(suf string) ([]byte, error) {
		b, err := os.ReadFile(filepath.Join(plyDir, s.Snd+"_"+suf+".ply"))
		if err != nil {
			return nil, err
		}
		if len(b) < 8 || string(b[:4]) != "RBFF" {
			return nil, fmt.Errorf("%s 不是 RBFF", suf)
		}
		return b, nil
	}
	noteBas, err := readPly("b")
	if err != nil {
		return err
	}
	noteMed, err := readPly("m")
	if err != nil {
		return err
	}
	noteHar, err := readPly("h")
	if err != nil {
		return err
	}

	// 音频
	tmpDir := filepath.Join(workDir, "tmp")
	os.MkdirAll(tmpDir, 0o755)
	bgm, err := transcode(ffmpeg, filepath.Join(sndDir, s.Snd+".2dx"), tmpDir, "bgm_"+s.ID)
	if err != nil {
		return fmt.Errorf("bgm: %w", err)
	}
	pre, err := transcode(ffmpeg, filepath.Join(sndDir, s.Snd+"_pre.2dx"), tmpDir, "pre_"+s.ID)
	if err != nil {
		return fmt.Errorf("pre: %w", err)
	}

	// 标题 / 作者字图
	titleB := renderText(fs.title1x, s.Title, false)
	titleW := renderText(fs.title1x, s.Title, true)
	titleB2 := renderText(fs.title2x, s.Title, false)
	titleW2 := renderText(fs.title2x, s.Title, true)
	artistB := renderText(fs.artist1x, s.Artist, false)
	artistW := renderText(fs.artist1x, s.Artist, true)
	artistB2 := renderText(fs.artist2x, s.Artist, false)
	artistW2 := renderText(fs.artist2x, s.Artist, true)

	info := buildInfo(s, id)
	entries := []zipEntry{
		{"info", info},
		{"note_bas", noteBas},
		{"note_med", noteMed},
		{"note_har", noteHar},
		{"bgm", bgm},
		{"pre", pre},
		{"artwork", art},
		{"artwork2x", art2},
		{"title_b", titleB},
		{"title_w", titleW},
		{"title_b2x", titleB2},
		{"title_w2x", titleW2},
		{"artist_b", artistB},
		{"artist_w", artistW},
		{"artist_b2x", artistB2},
		{"artist_w2x", artistW2},
	}
	return writeRB(outPath, entries)
}