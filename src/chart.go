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

func le16(b []byte) int { return int(int16(binary.LittleEndian.Uint16(b))) }
func le32(b []byte) int32 { return int32(binary.LittleEndian.Uint32(b)) }

func parseChart(data []byte) (*chartData, error) {
	if len(data) < 44 {
		return nil, errors.New("铺面数据过短")
	}
	if string(data[:4]) != "RBFF" {
		return nil, errors.New("不是 RBFF 铺面")
	}
	version := int(binary.LittleEndian.Uint32(data[4:8]))
	if version < 10 || version > 14 {
		return nil, fmt.Errorf("铺面版本 %d 暂不支持", version)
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
	cd.NotesEnd = off
	cd.SlideSeen = slideCount
	cd.DataLen = len(data)
	slideOff := off + tempoCount*temposize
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
