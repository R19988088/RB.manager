package main

// Score data read from the phone's save file. The iOS REFLEC BEAT plus game
// stores one Core Data row per tune in ScoreData.sqlite (table ZSCOREDATA);
// the Android build keeps the same shape, so the reader keys off the column
// names and is tolerant about table/column naming.

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ScoreSet struct {
	Have     [3]bool
	Score    [3]int
	AR       [3]float64
	Rank     [3]int
	FC       [3]bool
	Plays    [3]int
	LastPlay int64 // unix seconds, 0 when unknown
}

var scoreDiffs = [3]string{"BASIC", "MEDIUM", "HARD"}

func scoreHas(s ScoreSet) bool {
	for i := 0; i < 3; i++ {
		if s.Have[i] {
			return true
		}
	}
	return false
}

func scoreBestValue(s ScoreSet) int {
	best := 0
	for i := 0; i < 3; i++ {
		if s.Have[i] && s.Score[i] > best {
			best = s.Score[i]
		}
	}
	return best
}

func scoreBestGrade(s ScoreSet) string {
	best := ""
	bestRank := -1
	for i := 0; i < 3; i++ {
		if !s.Have[i] {
			continue
		}
		g := gradeFor(s.AR[i], s.Rank[i])
		r := gradeOrder(g)
		if r > bestRank {
			bestRank = r
			best = g
		}
	}
	return best
}

func gradeOrder(g string) int {
	switch g {
	case "AAA+":
		return 6
	case "AAA":
		return 5
	case "AA":
		return 4
	case "A":
		return 3
	case "B":
		return 2
	case "C":
		return 1
	}
	return 0
}

func gradeFor(ar float64, rank int) string {
	if ar > 0 {
		switch {
		case ar >= 95:
			return "AAA+"
		case ar >= 90:
			return "AAA"
		case ar >= 80:
			return "AA"
		case ar >= 70:
			return "A"
		case ar >= 50:
			return "B"
		default:
			return "C"
		}
	}
	switch rank {
	case 5:
		return "AAA+"
	case 4:
		return "AAA"
	case 3:
		return "AA"
	case 2:
		return "A"
	case 1:
		return "B"
	case 0:
		return "C"
	}
	return ""
}

func gradeColor(g string) uint32 {
	switch g {
	case "AAA+":
		return ac(255, 198, 92, 255)
	case "AAA":
		return ac(79, 227, 255, 255)
	case "AA":
		return ac(123, 228, 149, 255)
	case "A":
		return ac(255, 198, 92, 220)
	case "B":
		return ac(140, 150, 178, 255)
	case "C":
		return ac(255, 92, 138, 220)
	}
	return ac(96, 105, 132, 255)
}

func fmtScore(n int) string {
	if n <= 0 {
		return "0"
	}
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func fmtAR(f float64) string {
	if f <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f%%", f)
}

func fmtPlayDate(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).Format("2006-01-02 15:04")
}

func scoreIDFromText(s string) int {
	best := 0
	cur := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cur = cur*10 + int(r-'0')
		} else {
			if cur >= 10000 && cur > best {
				best = cur
			}
			cur = 0
		}
	}
	if cur >= 10000 && cur > best {
		best = cur
	}
	return best
}

// ---- SQLite ----

func scoresFromSQLite(data []byte) (map[int]ScoreSet, string, error) {
	db, err := parseSQLite(data)
	if err != nil {
		return nil, "", err
	}
	var table *sqliteTable
	for _, name := range []string{"ZSCOREDATA", "SCOREDATA", "SCORE", "SCORES"} {
		if t := db.table(name); t != nil {
			table = t
			break
		}
	}
	if table == nil {
		for _, t := range db.tables {
			if looksLikeScoreTable(t.Columns) {
				table = t
				break
			}
		}
	}
	if table == nil {
		var names []string
		for _, t := range db.tables {
			names = append(names, t.Name)
		}
		return nil, "", fmt.Errorf("没找到成绩表（表：%s）", strings.Join(names, ", "))
	}
	if err := db.load(table); err != nil {
		return nil, "", err
	}
	out := map[int]ScoreSet{}
	cols := table.Columns
	norm := make([]string, len(cols))
	for i, c := range cols {
		norm[i] = normalizeCol(c)
	}
	tuneCol := findTuneCol(norm)
	if tuneCol < 0 {
		return nil, "", fmt.Errorf("%s 里没有可识别的曲目 ID 列", table.Name)
	}
	type colMap struct{ score, ar, rank, fc, pc [3]int }
	var cm colMap
	for i := range cm.score {
		cm.score[i], cm.ar[i], cm.rank[i], cm.fc[i], cm.pc[i] = -1, -1, -1, -1, -1
	}
	lastCol := -1
	for i, n := range norm {
		if i == tuneCol {
			continue
		}
		if d := diffOf(n); d >= 0 {
			switch {
			case isRankCol(n):
				cm.rank[d] = i
			case isRateCol(n):
				cm.ar[d] = i
			case isScoreCol(n):
				cm.score[d] = i
			case isFCCol(n):
				cm.fc[d] = i
			case isPlayCol(n):
				cm.pc[d] = i
			}
			continue
		}
		if strings.Contains(n, "LASTPLAY") || strings.Contains(n, "LASTPLAYED") {
			lastCol = i
		}
	}
	for _, row := range table.Rows {
		if tuneCol >= len(row) {
			continue
		}
		id := int(row[tuneCol].asInt())
		if id <= 0 {
			continue
		}
		var s ScoreSet
		for d := 0; d < 3; d++ {
			if cm.score[d] >= 0 && cm.score[d] < len(row) {
				s.Score[d] = int(row[cm.score[d]].asInt())
			}
			if cm.ar[d] >= 0 && cm.ar[d] < len(row) {
				s.AR[d] = row[cm.ar[d]].asFloat()
			}
			if cm.rank[d] >= 0 && cm.rank[d] < len(row) {
				s.Rank[d] = int(row[cm.rank[d]].asInt())
			}
			if cm.fc[d] >= 0 && cm.fc[d] < len(row) {
				s.FC[d] = row[cm.fc[d]].asInt() != 0
			}
			if cm.pc[d] >= 0 && cm.pc[d] < len(row) {
				s.Plays[d] = int(row[cm.pc[d]].asInt())
			}
			s.Have[d] = s.Score[d] > 0 || s.AR[d] > 0 || s.Plays[d] > 0 || s.FC[d] ||
				(s.Rank[d] > 0)
			if s.Have[d] && s.Score[d] < 0 {
				s.Score[d] = 0
			}
		}
		if lastCol >= 0 && lastCol < len(row) {
			s.LastPlay = sqliteTimeToUnix(row[lastCol])
		}
		if scoreHas(s) {
			out[id] = s
		}
	}
	if len(out) == 0 {
		if m, ok := scoresFromLongRows(table, norm); ok && len(m) > 0 {
			return m, fmt.Sprintf("%s（%d 首，按难度分行）", table.Name, len(m)), nil
		}
	}
	return out, fmt.Sprintf("%s（%d 行）", table.Name, len(out)), nil
}

// scoresFromLongRows handles Room-style tables where one row is one difficulty:
// (tune_id, difficulty, score, rate, fc, play_count).
func scoresFromLongRows(table *sqliteTable, norm []string) (map[int]ScoreSet, bool) {
	tuneCol := findTuneCol(norm)
	diffCol := -1
	for i, n := range norm {
		if i == tuneCol {
			continue
		}
		if n == "DIFFICULTY" || n == "DIFF" || n == "DIFFICULTYID" || n == "LEVEL" || n == "MODE" || n == "CHART" {
			diffCol = i
			break
		}
	}
	scoreCol := -1
	for i, n := range norm {
		if i == tuneCol || i == diffCol {
			continue
		}
		if n == "SCORE" || n == "BESTSCORE" || n == "BEST" || n == "SCO" {
			scoreCol = i
			break
		}
	}
	if tuneCol < 0 || diffCol < 0 || scoreCol < 0 {
		return nil, false
	}
	find := func(names ...string) int {
		for _, want := range names {
			for i, n := range norm {
				if i == tuneCol || i == diffCol || i == scoreCol {
					continue
				}
				if n == want {
					return i
				}
			}
		}
		return -1
	}
	arCol := find("AR", "RATE", "ACHIEVEMENT", "ACC", "ACCURACY")
	fcCol := find("FC", "FULLCOMBO", "FULL_COMBO", "ISFC")
	pcCol := find("PLAYCOUNT", "PLAYS", "PC", "PLAY_COUNT")

	// Detect 1-based difficulty values.
	oneBased := true
	for _, row := range table.Rows {
		if diffCol < len(row) {
			v := int(row[diffCol].asInt())
			s := strings.ToLower(row[diffCol].asString())
			if v == 0 || strings.HasPrefix(s, "basic") || strings.HasPrefix(s, "bas") {
				oneBased = false
				break
			}
		}
	}
	out := map[int]ScoreSet{}
	for _, row := range table.Rows {
		if tuneCol >= len(row) || diffCol >= len(row) || scoreCol >= len(row) {
			continue
		}
		id := int(row[tuneCol].asInt())
		d := parseDiffValue(row[diffCol], oneBased)
		if id <= 0 || d < 0 {
			continue
		}
		s := out[id]
		s.Score[d] = int(row[scoreCol].asInt())
		if arCol >= 0 && arCol < len(row) {
			s.AR[d] = row[arCol].asFloat()
		}
		if fcCol >= 0 && fcCol < len(row) {
			s.FC[d] = row[fcCol].asInt() != 0
		}
		if pcCol >= 0 && pcCol < len(row) {
			s.Plays[d] = int(row[pcCol].asInt())
		}
		s.Have[d] = s.Score[d] > 0 || s.AR[d] > 0 || s.Plays[d] > 0 || s.FC[d]
		out[id] = s
	}
	return out, true
}

func parseDiffValue(v sqliteValue, oneBased bool) int {
	if v.Kind == sqlInt || v.Kind == sqlFloat {
		n := int(v.asInt())
		if oneBased {
			n--
		}
		if n >= 0 && n < 3 {
			return n
		}
		return -1
	}
	s := strings.ToLower(strings.TrimSpace(v.asString()))
	switch {
	case strings.HasPrefix(s, "basic"), strings.HasPrefix(s, "bas"), s == "b", s == "0":
		return 0
	case strings.HasPrefix(s, "medium"), strings.HasPrefix(s, "med"), s == "m", s == "1":
		return 1
	case strings.HasPrefix(s, "hard"), strings.HasPrefix(s, "har"), s == "h", s == "2":
		return 2
	}
	return -1
}

func normalizeCol(s string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(s, "_", ""), " ", ""))
}

func looksLikeScoreTable(cols []string) bool {
	hasTune := false
	hasScore := false
	for _, c := range cols {
		n := normalizeCol(c)
		if strings.Contains(n, "TUNE") || strings.Contains(n, "MUSIC") || strings.Contains(n, "SONG") {
			hasTune = true
		}
		if strings.Contains(n, "SCO") || strings.Contains(n, "SCORE") {
			hasScore = true
		}
	}
	return hasTune && hasScore
}

func findTuneCol(norm []string) int {
	for _, want := range []string{"ZTUNEID", "TUNEID", "ZMUSICID", "MUSICID", "ZSONGID", "SONGID", "SONG_ID", "MUSIC_ID"} {
		for i, n := range norm {
			if n == normalizeCol(want) {
				return i
			}
		}
	}
	for i, n := range norm {
		if (strings.Contains(n, "TUNE") || strings.Contains(n, "MUSIC") || strings.Contains(n, "SONG")) && strings.Contains(n, "ID") {
			return i
		}
	}
	for i, n := range norm {
		if n == "ID" || strings.HasSuffix(n, "SONGID") {
			return i
		}
	}
	return -1
}

func diffOf(n string) int {
	switch {
	case strings.HasSuffix(n, "BASIC"), strings.HasSuffix(n, "BAS"), strings.HasSuffix(n, "BSC"):
		return 0
	case strings.HasSuffix(n, "MEDIUM"), strings.HasSuffix(n, "MED"), strings.HasSuffix(n, "MID"):
		return 1
	case strings.HasSuffix(n, "HARD"), strings.HasSuffix(n, "HAR"), strings.HasSuffix(n, "HRD"):
		return 2
	}
	return -1
}

func isRankCol(n string) bool {
	return strings.HasPrefix(n, "ZRA") || strings.HasPrefix(n, "RA") || strings.Contains(n, "RANK")
}

func isRateCol(n string) bool {
	if isRankCol(n) {
		return false
	}
	return strings.HasPrefix(n, "ZAR") || strings.HasPrefix(n, "AR") ||
		strings.Contains(n, "ACHIEVEMENT") || strings.Contains(n, "RATE")
}

func isScoreCol(n string) bool {
	return strings.Contains(n, "SCO") || strings.Contains(n, "SCORE")
}

func isFCCol(n string) bool {
	return strings.Contains(n, "FULLCOMBO") || strings.Contains(n, "FC")
}

func isPlayCol(n string) bool {
	if strings.Contains(n, "LASTPLAY") {
		return false
	}
	return strings.Contains(n, "PLAYCOUNT") || strings.Contains(n, "PLAYS") ||
		strings.HasPrefix(n, "PC") || strings.HasPrefix(n, "ZPC")
}

func sqliteTimeToUnix(v sqliteValue) int64 {
	switch v.Kind {
	case sqlInt, sqlFloat:
		f := v.asFloat()
		if f <= 0 {
			return 0
		}
		if f > 1e12 {
			return int64(f / 1000)
		}
		if f > 1e9 {
			return int64(f)
		}
		// Core Data stores seconds since 2001-01-01.
		return int64(f) + 978307200
	case sqlText:
		s := strings.TrimSpace(v.Text)
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t.Unix()
			}
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return sqliteTimeToUnix(sqliteValue{Kind: sqlFloat, Float: n})
		}
	}
	return 0
}

// ---- JSON ----

func scoresFromJSON(data []byte) (map[int]ScoreSet, string, error) {
	var root interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, "", err
	}
	out := map[int]ScoreSet{}
	walkScoreJSON(root, out)
	if len(out) == 0 {
		return nil, "", fmt.Errorf("JSON 里没有找到成绩记录")
	}
	return out, fmt.Sprintf("JSON（%d 首）", len(out)), nil
}

func walkScoreJSON(v interface{}, out map[int]ScoreSet) {
	switch t := v.(type) {
	case map[string]interface{}:
		id := jsonTuneID(t)
		if id > 0 {
			var s ScoreSet
			got := false
			for d, name := range []string{"basic", "medium", "hard"} {
				for _, key := range []string{name, name[:3]} {
					if vv, ok := t[key]; ok {
						if readJSONDiff(vv, &s, d) {
							got = true
						}
					}
				}
			}
			if !got {
				// Flat shape: score_<id>_<diff> handled elsewhere; also accept
				// {basScore, medScore, harScore}.
				for d, keys := range [][3]string{
					{"basicScore", "basScore", "scoreBas"},
					{"mediumScore", "medScore", "scoreMed"},
					{"hardScore", "harScore", "scoreHar"},
				} {
					for _, k := range keys {
						if vv, ok := t[k]; ok {
							if f, ok := toFloat(vv); ok {
								s.Score[d] = int(f)
								s.Have[d] = true
								got = true
							}
						}
					}
				}
			}
			if got {
				out[id] = s
			}
		}
		for _, vv := range t {
			walkScoreJSON(vv, out)
		}
	case []interface{}:
		for _, vv := range t {
			walkScoreJSON(vv, out)
		}
	}
}

func jsonTuneID(m map[string]interface{}) int {
	for _, k := range []string{"musicId", "music_id", "tuneId", "tune_id", "songId", "song_id", "id", "ID"} {
		if v, ok := m[k]; ok {
			if f, ok := toFloat(v); ok && f >= 10000 {
				return int(f)
			}
		}
	}
	return 0
}

func readJSONDiff(v interface{}, s *ScoreSet, d int) bool {
	switch t := v.(type) {
	case float64:
		s.Score[d] = int(t)
		s.Have[d] = t > 0
		return s.Have[d]
	case map[string]interface{}:
		got := false
		for _, k := range []string{"score", "sco", "best"} {
			if vv, ok := t[k]; ok {
				if f, ok := toFloat(vv); ok {
					s.Score[d] = int(f)
					got = true
				}
			}
		}
		for _, k := range []string{"ar", "rate", "achievement", "acc"} {
			if vv, ok := t[k]; ok {
				if f, ok := toFloat(vv); ok {
					s.AR[d] = f
					got = true
				}
			}
		}
		for _, k := range []string{"fc", "fullCombo", "full_combo"} {
			if vv, ok := t[k]; ok {
				if b, ok := vv.(bool); ok {
					s.FC[d] = b
					got = true
				}
			}
		}
		for _, k := range []string{"playCount", "plays", "pc"} {
			if vv, ok := t[k]; ok {
				if f, ok := toFloat(vv); ok {
					s.Plays[d] = int(f)
				}
			}
		}
		s.Have[d] = got
		return got
	}
	return false
}

// applyRBScoreObject reads the field names used by the repacked game's
// reflectbeat.xml. The tune ID and difficulty are supplied by the caller
// because they live in the XML key, not inside the JSON value.
func applyRBScoreObject(t map[string]interface{}, s *ScoreSet, d int) bool {
	got := false
	for _, k := range []string{"battleScore", "score", "best", "highScore"} {
		if vv, ok := t[k]; ok {
			if f, ok := toFloat(vv); ok {
				s.Score[d] = int(f)
				got = true
			}
		}
	}
	for _, k := range []string{"achievementRate", "ar", "rate", "achievement", "acc"} {
		if vv, ok := t[k]; ok {
			if f, ok := toFloat(vv); ok {
				s.AR[d] = f
				got = true
			}
		}
	}
	if vv, ok := t["grade"].(string); ok {
		if rank, ok := rankFromGrade(vv); ok {
			s.Rank[d] = rank
			got = true
		}
	}
	for _, k := range []string{"clearLamp", "clear_lamp", "lamp"} {
		if vv, ok := t[k].(string); ok && strings.TrimSpace(vv) != "" {
			low := strings.ToLower(vv)
			if strings.Contains(low, "full") || strings.Contains(low, "perfect") {
				s.FC[d] = true
			}
			got = true
		}
	}
	if !got {
		if vv, ok := t["maxCombo"]; ok {
			if f, ok := toFloat(vv); ok && f > 0 {
				got = true
			}
		}
	}
	if got {
		s.Have[d] = true
	}
	return got
}

func rankFromGrade(g string) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(g)) {
	case "AAA+":
		return 5, true
	case "AAA":
		return 4, true
	case "AA":
		return 3, true
	case "A":
		return 2, true
	case "B":
		return 1, true
	case "C":
		return 0, true
	}
	return 0, false
}

func toFloat(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

// ---- SharedPreferences XML ----

type prefsMap struct {
	XMLName xml.Name   `xml:"map"`
	Values  []prefsVal `xml:",any"`
}

type prefsVal struct {
	XMLName xml.Name
	Name    string `xml:"name,attr"`
	Value   string `xml:"value,attr"`
	Text    string `xml:",chardata"`
}

func scoresFromPrefs(data []byte) (map[int]ScoreSet, string, error) {
	var m prefsMap
	if err := xml.Unmarshal(data, &m); err != nil {
		return nil, "", err
	}
	out := map[int]ScoreSet{}
	for _, v := range m.Values {
		key := strings.ToLower(v.Name)
		id := scoreIDFromText(key)
		if id <= 0 {
			continue
		}
		d := -1
		switch {
		case strings.Contains(key, "basic") || strings.Contains(key, "_bas") || strings.HasSuffix(key, "bas"):
			d = 0
		case strings.Contains(key, "medium") || strings.Contains(key, "_med") || strings.HasSuffix(key, "med"):
			d = 1
		case strings.Contains(key, "hard") || strings.Contains(key, "_har") || strings.HasSuffix(key, "har"):
			d = 2
		}
		if d < 0 && (strings.Contains(key, "high") || strings.Contains(key, "score") || strings.Contains(key, "best")) {
			switch {
			case strings.HasSuffix(key, "_0") || strings.HasSuffix(key, ".0") || strings.HasSuffix(key, ":0"):
				d = 0
			case strings.HasSuffix(key, "_1") || strings.HasSuffix(key, ".1") || strings.HasSuffix(key, ":1"):
				d = 1
			case strings.HasSuffix(key, "_2") || strings.HasSuffix(key, ".2") || strings.HasSuffix(key, ":2"):
				d = 2
			}
		}
		if d < 0 {
			continue
		}
		val := strings.TrimSpace(v.Value)
		if val == "" {
			val = strings.TrimSpace(v.Text)
		}
		if strings.HasPrefix(val, "{") || strings.HasPrefix(val, "[") {
			// The repacked game stores one JSON object per key, e.g.
			// score:rbplus_120000527:BASIC:<hash> = {"battleScore":...,"achievementRate":...}.
			// Here the tune ID and difficulty come from the key itself, so do
			// not require the JSON to repeat musicId/songId.
			var obj map[string]interface{}
			if err := json.Unmarshal([]byte(val), &obj); err == nil {
				s := out[id]
				if applyRBScoreObject(obj, &s, d) {
					out[id] = s
					continue
				}
			}
			if sub, _, err := scoresFromJSON([]byte(val)); err == nil {
				for id, s := range sub {
					cur := out[id]
					for d := 0; d < 3; d++ {
						if s.Have[d] {
							cur.Have[d] = true
							cur.Score[d] = s.Score[d]
							cur.AR[d] = s.AR[d]
							cur.FC[d] = s.FC[d]
							cur.Plays[d] = s.Plays[d]
						}
					}
					if s.LastPlay > 0 {
						cur.LastPlay = s.LastPlay
					}
					out[id] = cur
				}
				continue
			}
		}
		f, err := strconv.ParseFloat(val, 64)
		if err != nil {
			continue
		}
		s := out[id]
		switch {
		case strings.Contains(key, "score") || strings.Contains(key, "sco"):
			s.Score[d] = int(f)
			s.Have[d] = true
		case strings.Contains(key, "rate") || strings.Contains(key, "ar"):
			s.AR[d] = f
			s.Have[d] = s.Have[d] || f > 0
		case strings.Contains(key, "fc"):
			s.FC[d] = f != 0
		case strings.Contains(key, "play") || strings.Contains(key, "pc"):
			s.Plays[d] = int(f)
		}
		if s.Have[d] {
			out[id] = s
		}
	}
	if len(out) == 0 {
		return nil, "", fmt.Errorf("SharedPreferences 里没有找到成绩记录")
	}
	return out, fmt.Sprintf("SharedPreferences（%d 首）", len(out)), nil
}

// ---- favorites ----

// favoritesFromPrefs reads the game's own favorite list. The repacked build
// stores it as favorite_song_ids = ["rbplus_805201000", ...].
func favoritesFromPrefs(data []byte) (map[string]bool, error) {
	var m prefsMap
	if err := xml.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, v := range m.Values {
		if v.Name != "favorite_song_ids" {
			continue
		}
		text := strings.TrimSpace(v.Text)
		if text == "" {
			text = strings.TrimSpace(v.Value)
		}
		var ids []string
		if err := json.Unmarshal([]byte(text), &ids); err != nil {
			return nil, err
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id != "" {
				out[id] = true
			}
		}
		return out, nil
	}
	return out, nil
}

var favoriteElemRe = regexp.MustCompile(`(?s)<string name="favorite_song_ids">.*?</string>`)

// prefsWithFavorites replaces only the favorite element, leaving every score
// and setting byte-for-byte intact.
func prefsWithFavorites(data []byte, favs map[string]bool) ([]byte, error) {
	ids := make([]string, 0, len(favs))
	for id := range favs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	payload, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	escaped := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;").Replace(string(payload))
	elem := `<string name="favorite_song_ids">` + escaped + `</string>`

	src := string(data)
	if favoriteElemRe.MatchString(src) {
		return []byte(favoriteElemRe.ReplaceAllString(src, elem)), nil
	}
	idx := strings.LastIndex(src, "</map>")
	if idx < 0 {
		return nil, fmt.Errorf("收藏文件格式不正确")
	}
	return []byte(src[:idx] + "    " + elem + "\n" + src[idx:]), nil
}
