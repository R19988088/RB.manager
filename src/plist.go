package main

// A small Apple property list reader/writer, enough for the tune metadata the packages store:
// a flat dictionary of <string>, <integer>, <real>, <true/>, <false/>, <data> and <date>.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type PVKind int

const (
	pvString PVKind = iota
	pvInteger
	pvReal
	pvBool
	pvData
	pvDate
	pvXML // nested <dict>/<array> kept as raw XML
)

type PVal struct {
	Kind PVKind
	Str  string
	Int  int64
	Real float64
	Bool bool
}

type PEntry struct {
	Key string
	Val PVal
}

type Plist struct {
	Entries []PEntry
}

func (p *Plist) Get(key string) (PVal, bool) {
	for _, e := range p.Entries {
		if e.Key == key {
			return e.Val, true
		}
	}
	return PVal{}, false
}

func (p *Plist) Set(key string, v PVal) {
	for i := range p.Entries {
		if p.Entries[i].Key == key {
			p.Entries[i].Val = v
			return
		}
	}
	p.Entries = append(p.Entries, PEntry{Key: key, Val: v})
}

func (p *Plist) GetString(key string) string {
	if v, ok := p.Get(key); ok && v.Kind == pvString {
		return v.Str
	}
	return ""
}

func (p *Plist) GetInt(key string) int {
	if v, ok := p.Get(key); ok && v.Kind == pvInteger {
		return int(v.Int)
	}
	return 0
}

func (p *Plist) SetString(key, val string) { p.Set(key, PVal{Kind: pvString, Str: val}) }
func (p *Plist) SetInt(key string, val int) { p.Set(key, PVal{Kind: pvInteger, Int: int64(val)}) }

func parsePlist(data []byte) (*Plist, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	found := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("plist: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "dict" {
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("plist: no dictionary")
	}
	p := &Plist{}
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "key" {
				continue
			}
			var k string
			if err := dec.DecodeElement(&k, &t); err != nil {
				return nil, err
			}
			var vse xml.StartElement
			got := false
			for !got {
				vt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				switch tv := vt.(type) {
				case xml.StartElement:
					vse = tv
					got = true
				case xml.EndElement:
					return nil, errors.New("plist: value missing")
				}
			}
			v, err := readPVal(dec, vse)
			if err != nil {
				return nil, err
			}
			p.Entries = append(p.Entries, PEntry{Key: k, Val: v})
		case xml.EndElement:
			if t.Name.Local == "dict" {
				return p, nil
			}
		}
	}
}

func readPVal(dec *xml.Decoder, se xml.StartElement) (PVal, error) {
	switch se.Name.Local {
	case "string":
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return PVal{}, err
		}
		return PVal{Kind: pvString, Str: s}, nil
	case "integer":
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return PVal{}, err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return PVal{}, fmt.Errorf("plist: bad integer %q", s)
		}
		return PVal{Kind: pvInteger, Int: n}, nil
	case "real":
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return PVal{}, err
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return PVal{}, fmt.Errorf("plist: bad real %q", s)
		}
		return PVal{Kind: pvReal, Real: f}, nil
	case "true":
		_ = dec.Skip()
		return PVal{Kind: pvBool, Bool: true}, nil
	case "false":
		_ = dec.Skip()
		return PVal{Kind: pvBool}, nil
	case "data":
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return PVal{}, err
		}
		return PVal{Kind: pvData, Str: strings.Join(strings.Fields(s), "")}, nil
	case "date":
		var s string
		if err := dec.DecodeElement(&s, &se); err != nil {
			return PVal{}, err
		}
		return PVal{Kind: pvDate, Str: s}, nil
	case "dict", "array":
		raw, err := captureXML(dec, se)
		if err != nil {
			return PVal{}, err
		}
		return PVal{Kind: pvXML, Str: raw}, nil
	}
	return PVal{}, fmt.Errorf("plist: unsupported element <%s>", se.Name.Local)
}

// captureXML re-serialises a nested plist container (e.g. the "Options" dict) so that it survives
// an edit-save round trip untouched.
func captureXML(dec *xml.Decoder, se xml.StartElement) (string, error) {
	var b strings.Builder
	writeStart := func(e xml.StartElement) {
		b.WriteByte('<')
		b.WriteString(e.Name.Local)
		for _, a := range e.Attr {
			b.WriteByte(' ')
			b.WriteString(a.Name.Local)
			b.WriteString(`="`)
			b.WriteString(xmlEscape(a.Value))
			b.WriteByte('"')
		}
		b.WriteByte('>')
	}
	writeStart(se)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			writeStart(t)
			depth++
		case xml.EndElement:
			b.WriteString("</" + t.Name.Local + ">")
			depth--
		case xml.CharData:
			b.WriteString(xmlEscape(string(t)))
		}
	}
	return b.String(), nil
}

func xmlEscape(s string) string {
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

// Bytes serialises in the same layout Apple's writer produces: tab indentation and a trailing
// newline. Key order is preserved as parsed so an untouched file round trips unchanged.
func (p *Plist) Bytes() []byte {
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	for _, e := range p.Entries {
		b.WriteString("\t<key>")
		b.WriteString(xmlEscape(e.Key))
		b.WriteString("</key>\n")
		switch e.Val.Kind {
		case pvString:
			b.WriteString("\t<string>")
			b.WriteString(xmlEscape(e.Val.Str))
			b.WriteString("</string>\n")
		case pvInteger:
			b.WriteString("\t<integer>")
			b.WriteString(strconv.FormatInt(e.Val.Int, 10))
			b.WriteString("</integer>\n")
		case pvReal:
			b.WriteString("\t<real>")
			b.WriteString(strconv.FormatFloat(e.Val.Real, 'g', -1, 64))
			b.WriteString("</real>\n")
		case pvBool:
			if e.Val.Bool {
				b.WriteString("\t<true/>\n")
			} else {
				b.WriteString("\t<false/>\n")
			}
		case pvData:
			b.WriteString("\t<data>")
			b.WriteString(e.Val.Str)
			b.WriteString("</data>\n")
		case pvDate:
			b.WriteString("\t<date>")
			b.WriteString(xmlEscape(e.Val.Str))
			b.WriteString("</date>\n")
		case pvXML:
			b.WriteString("\t")
			b.WriteString(e.Val.Str)
			b.WriteString("\n")
		}
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

// Info is the editable view of a tune's metadata.
type Info struct {
	ID          int
	Title       string
	Kana        string
	Roman       string
	Artist      string
	ArtistKana  string
	ArtistRoman string
	Basic       int
	Medium      int
	Hard        int
	BpmMin      int
	BpmMax      int
	Version     int
}

func infoFromPlist(p *Plist) Info {
	in := Info{}
	in.ID = p.GetInt("ID")
	in.Title = p.GetString("MusicName")
	in.Kana = p.GetString("MusicNameHira")
	in.Roman = p.GetString("MusicNameRoman")
	in.Artist = p.GetString("ArtistName")
	in.ArtistKana = p.GetString("ArtistNameHira")
	in.ArtistRoman = p.GetString("ArtistNameRoman")
	in.Basic = p.GetInt("Basic")
	in.Medium = p.GetInt("Medium")
	in.Hard = p.GetInt("Hard")
	in.BpmMin = p.GetInt("BpmMin")
	in.BpmMax = p.GetInt("BpmMax")
	in.Version = p.GetInt("Version")
	return in
}

func (in Info) applyTo(p *Plist) {
	p.SetString("MusicName", in.Title)
	p.SetString("MusicNameHira", in.Kana)
	p.SetString("MusicNameRoman", in.Roman)
	p.SetString("ArtistName", in.Artist)
	p.SetString("ArtistNameHira", in.ArtistKana)
	p.SetString("ArtistNameRoman", in.ArtistRoman)
	p.SetInt("Basic", in.Basic)
	p.SetInt("Medium", in.Medium)
	p.SetInt("Hard", in.Hard)
	p.SetInt("BpmMin", in.BpmMin)
	p.SetInt("BpmMax", in.BpmMax)
	if _, ok := p.Get("Version"); !ok {
		p.SetInt("Version", 2)
	}
}
