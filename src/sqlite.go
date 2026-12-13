package main

// A tiny read-only SQLite reader. The game keeps its scores in a Core Data style
// SQLite file (ScoreData.sqlite); pulling in a full sqlite driver just to read one
// flat table would add megabytes and a C dependency, so this walks the file's
// B-tree directly. It understands the record format, overflow pages and both
// UTF-8 / UTF-16 text, which is all a score table needs.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
)

const (
	sqlNull  = 0
	sqlInt   = 1
	sqlFloat = 2
	sqlText  = 3
	sqlBlob  = 4
)

type sqliteValue struct {
	Kind  byte
	Int   int64
	Float float64
	Text  string
	Blob  []byte
}

func (v sqliteValue) isNull() bool { return v.Kind == sqlNull }

func (v sqliteValue) asInt() int64 {
	switch v.Kind {
	case sqlInt:
		return v.Int
	case sqlFloat:
		return int64(v.Float)
	case sqlText:
		var n int64
		_, _ = fmt.Sscan(strings.TrimSpace(v.Text), &n)
		return n
	}
	return 0
}

func (v sqliteValue) asFloat() float64 {
	switch v.Kind {
	case sqlInt:
		return float64(v.Int)
	case sqlFloat:
		return v.Float
	case sqlText:
		var f float64
		_, _ = fmt.Sscan(strings.TrimSpace(v.Text), &f)
		return f
	}
	return 0
}

func (v sqliteValue) asString() string {
	switch v.Kind {
	case sqlText:
		return v.Text
	case sqlInt:
		return fmt.Sprintf("%d", v.Int)
	case sqlFloat:
		return fmt.Sprintf("%g", v.Float)
	}
	return ""
}

type sqliteTable struct {
	Name    string
	Root    int
	SQL     string
	Columns []string
	Rows    [][]sqliteValue
}

type sqliteDB struct {
	data     []byte
	pageSize int
	usable   int
	enc      int
	tables   []*sqliteTable
	byName   map[string]*sqliteTable
}

func parseSQLite(data []byte) (*sqliteDB, error) {
	if len(data) < 100 || string(data[:16]) != "SQLite format 3\x00" {
		return nil, errors.New("不是 SQLite 数据库")
	}
	ps := int(binary.BigEndian.Uint16(data[16:18]))
	if ps == 1 {
		ps = 65536
	}
	if ps < 512 || ps&(ps-1) != 0 || len(data) < ps {
		return nil, fmt.Errorf("SQLite 页大小异常: %d", ps)
	}
	usable := ps - int(data[20])
	if usable < 480 {
		return nil, fmt.Errorf("SQLite 可用页大小异常: %d", usable)
	}
	db := &sqliteDB{
		data:     data,
		pageSize: ps,
		usable:   usable,
		enc:      int(binary.BigEndian.Uint32(data[56:60])),
		byName:   map[string]*sqliteTable{},
	}
	if db.enc == 0 {
		db.enc = 1
	}

	// Page 1 is always sqlite_master.
	err := db.walkPage(1, func(_ int64, payload []byte) error {
		vals, err := db.parseRecord(payload)
		if err != nil {
			return nil // a damaged row must not hide the rest of the master table
		}
		if len(vals) < 5 || vals[0].asString() != "table" {
			return nil
		}
		name := vals[1].asString()
		sql := vals[4].asString()
		root := int(vals[3].asInt())
		if name == "" || root <= 0 {
			return nil
		}
		t := &sqliteTable{Name: name, Root: root, SQL: sql}
		t.Columns = parseSQLColumns(sql)
		db.tables = append(db.tables, t)
		db.byName[strings.ToLower(name)] = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return db, nil
}

func (db *sqliteDB) table(name string) *sqliteTable {
	if t, ok := db.byName[strings.ToLower(name)]; ok {
		return t
	}
	return nil
}

// load reads every row of a table. Score tables are small enough for this.
func (db *sqliteDB) load(t *sqliteTable) error {
	if t == nil {
		return errors.New("表不存在")
	}
	if t.Rows != nil {
		return nil
	}
	rows := make([][]sqliteValue, 0, 256)
	err := db.walkPage(t.Root, func(_ int64, payload []byte) error {
		vals, err := db.parseRecord(payload)
		if err != nil {
			return nil
		}
		rows = append(rows, vals)
		return nil
	})
	if err != nil {
		return err
	}
	t.Rows = rows
	return nil
}

func (db *sqliteDB) walkPage(page int, fn func(rowid int64, payload []byte) error) error {
	seen := map[int]bool{}
	var walk func(int, int) error
	walk = func(pg, depth int) error {
		if pg <= 0 || depth > 40 {
			return errors.New("B-tree 层级异常")
		}
		if seen[pg] {
			return nil
		}
		seen[pg] = true
		base := (pg - 1) * db.pageSize
		if base < 0 || base+8 > len(db.data) {
			return errors.New("B-tree 页越界")
		}
		hdr := base
		if pg == 1 {
			hdr = 100
		}
		if hdr+8 > len(db.data) {
			return errors.New("B-tree 页头越界")
		}
		typ := db.data[hdr]
		ncell := int(binary.BigEndian.Uint16(db.data[hdr+3 : hdr+5]))
		switch typ {
		case 0x0d: // leaf table page
			ptrs := hdr + 8
			for i := 0; i < ncell; i++ {
				p := ptrs + 2*i
				if p+2 > len(db.data) {
					return errors.New("B-tree 单元指针越界")
				}
				cell := base + int(binary.BigEndian.Uint16(db.data[p:p+2]))
				if cell >= len(db.data) {
					return errors.New("B-tree 单元越界")
				}
				plen, n := readVarint(db.data[cell:])
				if n <= 0 || plen < 0 || plen > 64<<20 {
					continue
				}
				rowid, m := readVarint(db.data[cell+n:])
				if m <= 0 {
					continue
				}
				payload, err := db.payload(cell+n+m, int(plen))
				if err != nil {
					continue
				}
				if err := fn(rowid, payload); err != nil {
					return err
				}
			}
		case 0x05: // interior table page
			ptrs := hdr + 12
			for i := 0; i < ncell; i++ {
				p := ptrs + 2*i
				if p+2 > len(db.data) {
					return errors.New("B-tree 单元指针越界")
				}
				cell := base + int(binary.BigEndian.Uint16(db.data[p:p+2]))
				if cell+4 > len(db.data) {
					continue
				}
				child := int(binary.BigEndian.Uint32(db.data[cell : cell+4]))
				if err := walk(child, depth+1); err != nil {
					return err
				}
			}
			if hdr+12 <= len(db.data) {
				right := int(binary.BigEndian.Uint32(db.data[hdr+8 : hdr+12]))
				if err := walk(right, depth+1); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("未知 B-tree 页类型 0x%02x", typ)
		}
		return nil
	}
	return walk(page, 0)
}

func (db *sqliteDB) payload(off, plen int) ([]byte, error) {
	if plen < 0 || plen > 64<<20 || off < 0 || off >= len(db.data) {
		return nil, errors.New("记录越界")
	}
	maxLocal := db.usable - 35
	minLocal := (db.usable-12)*32/255 - 23
	local := plen
	if plen > maxLocal {
		local = minLocal + (plen-minLocal)%(db.usable-4)
		if local > maxLocal {
			local = minLocal
		}
	}
	if local < 0 {
		local = 0
	}
	if off+local > len(db.data) {
		return nil, errors.New("记录局部数据越界")
	}
	out := make([]byte, 0, plen)
	out = append(out, db.data[off:off+local]...)
	if local < plen {
		if off+local+4 > len(db.data) {
			return nil, errors.New("溢出页指针越界")
		}
		next := int(binary.BigEndian.Uint32(db.data[off+local : off+local+4]))
		guard := 0
		for next != 0 && len(out) < plen {
			guard++
			if guard > 10000 {
				return nil, errors.New("溢出页链过长")
			}
			po := (next - 1) * db.pageSize
			if po < 0 || po+4 > len(db.data) {
				return nil, errors.New("溢出页越界")
			}
			chunk := db.usable - 4
			if po+4+chunk > len(db.data) {
				chunk = len(db.data) - po - 4
			}
			if chunk < 0 {
				break
			}
			take := plen - len(out)
			if take > chunk {
				take = chunk
			}
			out = append(out, db.data[po+4:po+4+take]...)
			next = int(binary.BigEndian.Uint32(db.data[po : po+4]))
		}
	}
	if len(out) < plen {
		return nil, errors.New("记录不完整")
	}
	return out[:plen], nil
}

func (db *sqliteDB) parseRecord(payload []byte) ([]sqliteValue, error) {
	hlen, n := readVarint(payload)
	if n <= 0 || hlen < int64(n) || hlen > int64(len(payload)) {
		return nil, errors.New("记录头异常")
	}
	var types []int64
	for pos := n; pos < int(hlen); {
		v, m := readVarint(payload[pos:])
		if m <= 0 {
			return nil, errors.New("记录类型异常")
		}
		types = append(types, v)
		pos += m
	}
	pos := int(hlen)
	out := make([]sqliteValue, len(types))
	be := binary.BigEndian
	for i, t := range types {
		switch {
		case t == 0:
			out[i] = sqliteValue{Kind: sqlNull}
		case t >= 1 && t <= 6:
			nb := []int{0, 1, 2, 3, 4, 6, 8}[t]
			if pos+nb > len(payload) {
				return nil, errors.New("整数记录越界")
			}
			var v int64
			for _, b := range payload[pos : pos+nb] {
				v = v<<8 | int64(b)
			}
			if nb < 8 {
				shift := uint(64 - nb*8)
				v = v << shift >> shift
			}
			out[i] = sqliteValue{Kind: sqlInt, Int: v}
			pos += nb
		case t == 7:
			if pos+8 > len(payload) {
				return nil, errors.New("浮点记录越界")
			}
			out[i] = sqliteValue{Kind: sqlFloat, Float: math.Float64frombits(be.Uint64(payload[pos : pos+8]))}
			pos += 8
		case t == 8:
			out[i] = sqliteValue{Kind: sqlInt, Int: 0}
		case t == 9:
			out[i] = sqliteValue{Kind: sqlInt, Int: 1}
		case t == 10 || t == 11:
			out[i] = sqliteValue{Kind: sqlNull}
		case t >= 12:
			l := int((t - 12) / 2)
			if pos+l > len(payload) {
				return nil, errors.New("文本记录越界")
			}
			raw := payload[pos : pos+l]
			if t%2 == 1 {
				out[i] = sqliteValue{Kind: sqlText, Text: db.decodeText(raw)}
			} else {
				out[i] = sqliteValue{Kind: sqlBlob, Blob: append([]byte(nil), raw...)}
			}
			pos += l
		default:
			return nil, fmt.Errorf("未知记录类型 %d", t)
		}
	}
	return out, nil
}

func (db *sqliteDB) decodeText(b []byte) string {
	switch db.enc {
	case 2, 3:
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			if db.enc == 2 {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
			}
		}
		return string(utf16.Decode(u))
	default:
		return string(b)
	}
}

// readVarint reads SQLite's big-endian base-128 varint (up to 9 bytes).
func readVarint(b []byte) (int64, int) {
	var v uint64
	for i := 0; i < 9 && i < len(b); i++ {
		c := b[i]
		if i == 8 {
			v = v<<8 | uint64(c)
			return int64(v), 9
		}
		v = v<<7 | uint64(c&0x7f)
		if c < 0x80 {
			return int64(v), i + 1
		}
	}
	return int64(v), 0
}

// parseSQLColumns pulls the column names out of a CREATE TABLE statement.
func parseSQLColumns(sql string) []string {
	open := strings.Index(sql, "(")
	if open < 0 {
		return nil
	}
	depth := 0
	close := -1
	quote := byte(0)
	for i := open; i < len(sql); i++ {
		c := sql[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '[':
			quote = ']'
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				close = i
				i = len(sql)
			}
		}
	}
	if close < 0 {
		return nil
	}
	var out []string
	for _, part := range splitTopLevel(sql[open+1:close], ',') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		up := strings.ToUpper(part)
		if strings.HasPrefix(up, "PRIMARY ") || strings.HasPrefix(up, "UNIQUE") ||
			strings.HasPrefix(up, "CONSTRAINT") || strings.HasPrefix(up, "FOREIGN") ||
			strings.HasPrefix(up, "CHECK") {
			continue
		}
		if name := firstIdentifier(part); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	start := 0
	depth := 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '[':
			quote = ']'
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func firstIdentifier(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"', '\'', '`':
		q := s[0]
		for i := 1; i < len(s); i++ {
			if s[i] == q {
				return s[1:i]
			}
		}
		return s[1:]
	case '[':
		if i := strings.IndexByte(s, ']'); i > 0 {
			return s[1:i]
		}
		return s[1:]
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '(' {
			return s[:i]
		}
	}
	return s
}
