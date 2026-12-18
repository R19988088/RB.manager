package main

// The RBFF note chart, as stored in note_bas / note_med / note_har.

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	chartLaneCount = 7
	chartLongHead  = 0x08
	chartFreeFlag  = 0x10
	chartMaxNotes  = 20000
	temposize      = 36
)

var slideLaneRemap = [10]int{6, 5, 4, 3, 2, 1, 0, 9, 8, 7}
var altTargetLanes = [3]int{5, 3, 1}

type chartNote struct {
	Hit      int32
	Spawn    int32
	Side     int
	Type     int
	HoldKind int
	HoldLen  int32
	Lane     int
	Free     bool
	Alt      bool
	Target   [4]int16
	Path     []int16
	Flags    uint32
}

type chartData struct {
	Version   int
	EndTime   int32
	Speed     int32
	Notes     []chartNote
	TempoSeen int
	SlideSeen int
	NotesEnd  int
	DataLen   int
}

func le16(b []byte) int   { return int(int16(binary.LittleEndian.Uint16(b))) }
func le32(b []byte) int32 { return int32(binary.LittleEndian.Uint32(b)) }

func parseChart(data []byte) (*chartData, error) {
	if len(data) < 32 {
		return nil, errors.New("铺面数据过短")
	}
	if string(data[:4]) != "RBFF" {
		return nil, errors.New("不是 RBFF 铺面")
	}
	version := int(binary.LittleEndian.Uint32(data[4:8]))
	if version == 6 || version == 7 {
		// 初代 / plus 早期曲目用的第一代 RBFF：32 字节头 + 定长 40 字节记录。
		return parseChartOld(data, version)
	}
	if version != 20 && (version < 10 || version > 14) {
		return nil, fmt.Errorf("铺面版本 %d 暂不支持", version)
	}
	if len(data) < 44 {
		return nil, errors.New("铺面数据过短")
	}
	cd := &chartData{Version: version}
	cd.Speed = le32(data[16:20])
	cd.EndTime = le32(data[20:24])
	noteCount := le16(data[28:30])
	tempoCount := le16(data[30:32])
	freeCount := le16(data[32:34])
	slideCount := 0
	if len(data) >= 40 {
		slideCount = int(le32(data[36:40]))
	}
	if noteCount < 0 || noteCount > chartMaxNotes || tempoCount < 0 || tempoCount > 10000 {
		return nil, errors.New("铺面计数异常")
	}
	if slideCount < 0 || slideCount > chartMaxNotes {
		slideCount = 0
	}
	cd.TempoSeen = tempoCount
	_ = freeCount
	off := 44
	for i := 0; i < noteCount; i++ {
		if off+14 > len(data) {
			return nil, errors.New("铺面截断（音符头）")
		}
		spawn := le32(data[off:])
		travel := le32(data[off+4:])
		points := le16(data[off+12:])
		off += 14
		if points < 0 || points > 64 || off+points*2+24 > len(data) {
			return nil, errors.New("铺面截断（路径点）")
		}
		pathPts := make([]int16, 0, points)
		for k := 0; k < points; k++ {
			pathPts = append(pathPts, int16(binary.LittleEndian.Uint16(data[off+k*2:])))
		}
		off += points * 2
		kind := int(int8(data[off]))
		side := int(int8(data[off+1]))
		holdKind := int(int8(data[off+2]))
		ntype := int(int8(data[off+3]))
		off += 4
		var target [4]int16
		for k := 0; k < 4; k++ {
			target[k] = int16(binary.LittleEndian.Uint16(data[off+k*2:]))
		}
		holdLen := int32(le16(data[off:]))
		route := le16(data[off+2:])
		off += 8
		flags := binary.LittleEndian.Uint32(data[off:])
		off += 4
		off += 8 // staging fields the engine never unpacks again
		var chainA, chainB int32
		if flags&chartLongHead != 0 {
			if off+12 > len(data) {
				return nil, errors.New("铺面截断（长条）")
			}
			chainA = le32(data[off+4:])
			chainB = le32(data[off+8:])
			off += 12
		}
		n := chartNote{
			Spawn:    spawn,
			Hit:      spawn + travel,
			Side:     side,
			Type:     ntype,
			HoldKind: holdKind,
			HoldLen:  0,
			Lane:     -1,
			Free:     true,
			Target:   target,
			Path:     pathPts,
			Flags:    flags,
		}
		if chainB > chainA && chainB-chainA < 20000 {
			n.HoldLen = chainB - chainA
		} else if holdLen > 0 && holdLen < 20000 {
			n.HoldLen = holdLen
		}
		_ = kind
		_ = route
		cd.Notes = append(cd.Notes, n)
	}

	// Lanes live in the slide records that follow the tempo events, keyed by note index.
	// Version 20 adds four more 36-byte lane / fly-time records around there; when the
	// first guess does not line up, try the other side of those records.
	cd.NotesEnd = off
	cd.SlideSeen = slideCount
	cd.DataLen = len(data)
	slideOff := off + tempoCount*temposize
	if version == 20 && slideCount > 0 {
		alt := slideOff + 4*temposize
		if slideTableScore(data, alt, len(cd.Notes), slideCount) > slideTableScore(data, slideOff, len(cd.Notes), slideCount) {
			slideOff = alt
		}
	}
	for i := 0; i < slideCount; i++ {
		p := slideOff + i*16
		if p+16 > len(data) {
			break
		}
		idx := int(binary.LittleEndian.Uint16(data[p:]))
		raw := int(binary.LittleEndian.Uint16(data[p+4:]))
		if idx < 0 || idx >= len(cd.Notes) {
			continue
		}
		if raw < len(slideLaneRemap) {
			cd.Notes[idx].Lane = slideLaneRemap[raw]
			cd.Notes[idx].Alt = raw >= 7
			cd.Notes[idx].Free = false
		}
	}
	assignFreeLanes(cd.Notes)
	return cd, nil
}

// slideTableScore counts how many 16-byte slide records at off point at a real note and carry
// a known lane byte. Used to pick the right table offset when a version shuffles the tail.
func slideTableScore(data []byte, off, notes, count int) int {
	score := 0
	for i := 0; i < count; i++ {
		p := off + i*16
		if p+16 > len(data) {
			break
		}
		idx := int(binary.LittleEndian.Uint16(data[p:]))
		raw := int(binary.LittleEndian.Uint16(data[p+4:]))
		if idx >= 0 && idx < notes && raw < len(slideLaneRemap) {
			score++
		}
	}
	return score
}

// parseChartOld decodes the first-generation RBFF layout (versions 6 and 7, used by the
// original REFLEC BEAT and early plus songs). It differs from the 44-byte header / variable
// record layout of v10+:
//
//	0x00  "RBFF"
//	0x04  u32 version (6 / 7)
//	0x10  f32 bpm
//	0x14  i32 noteCount
//	0x18  i32 duration (ms)
//	0x20  fixed 40-byte note records
//
// Each record:
//
//	+0x00 i32 spawn       +0x04 i32 travel
//	+0x08 u16 number      +0x0a u16 fromNote (0xFFFF = none)
//	+0x0c u8  reflect index   +0x0d u8 reflectNum (0..4)
//	+0x0e u16 reflectNote[4]  (0xFFFF = empty slot)
//	+0x16 4 × u16 (0xFFFF)    unknown / reserved
//	+0x1e u8  side (0 = P1, 1 = P2)   +0x1f u8 type (0 normal, 1 hold, 2 slide)
//	+0x20 u16 top / hold kind
//	+0x22 u16 hold length in frames (1/60 s) — v10+ stores milliseconds
//	+0x24 4 bytes flag-ish
//
// There is no tempo / slide table: the file ends right after the last record.
func parseChartOld(data []byte, version int) (*chartData, error) {
	noteCount := int(le32(data[20:24]))
	endTime := le32(data[24:28])
	if noteCount < 0 || noteCount > chartMaxNotes || noteCount*40 > len(data)-32 {
		return nil, errors.New("铺面计数异常")
	}
	cd := &chartData{
		Version:  version,
		Speed:    le32(data[16:20]),
		EndTime:  endTime,
		NotesEnd: 32 + noteCount*40,
		DataLen:  len(data),
	}
	for i := 0; i < noteCount; i++ {
		off := 32 + i*40
		spawn := le32(data[off:])
		travel := le32(data[off+4:])
		side := int(data[off+30])
		ntype := int(data[off+31])
		holdKind := le16(data[off+32:])
		holdFrames := le16(data[off+34:])
		var path []int16
		if rn := int(data[off+13]); rn > 0 && rn <= 4 {
			for k := 0; k < rn; k++ {
				v := binary.LittleEndian.Uint16(data[off+14+k*2:])
				if v == 0xFFFF {
					break
				}
				path = append(path, int16(v))
			}
		}
		n := chartNote{
			Spawn:    spawn,
			Hit:      spawn + travel,
			Side:     side,
			Type:     ntype,
			HoldKind: holdKind,
			Lane:     -1,
			Free:     true,
			Path:     path,
		}
		if ntype == 1 && holdFrames > 0 && holdFrames < 20000 {
			n.HoldLen = int32(holdFrames * 1000 / 60)
		}
		cd.Notes = append(cd.Notes, n)
	}
	assignFreeLanes(cd.Notes)
	return cd, nil
}

// assignFreeLanes lays out the notes the chart leaves to the engine, deterministically, so the
// preview does not shuffle on every open. Notes struck together on one side take different lanes.
func assignFreeLanes(notes []chartNote) {
	type groupKey struct {
		side int
		hit  int32
	}
	seen := make(map[groupKey]int)
	for i := range notes {
		n := &notes[i]
		if !n.Free {
			continue
		}
		k := groupKey{side: n.Side, hit: n.Hit}
		j := seen[k]
		seen[k] = j + 1
		seed := int(uint32(n.Hit)*2654435761+uint32(n.Side)*97) >> 3
		lane := (seed + j) % chartLaneCount
		if lane < 0 {
			lane += chartLaneCount
		}
		n.Lane = lane
	}
}
