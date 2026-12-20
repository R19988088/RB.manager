package main

import "testing"

func TestPlistNestedDict(t *testing.T) {
	src := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>MusicName</key>
	<string>AXIS</string>
	<key>Options</key>
	<dict>
	<key>note_har2</key>
	<integer>1</integer>
	</dict>
	<key>ID</key>
	<integer>100000882</integer>
</dict>
</plist>
`
	p, err := parsePlist([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	in := infoFromPlist(p)
	if in.ID != 100000882 || in.Title != "AXIS" {
		t.Fatalf("unexpected info: %+v", in)
	}
	v, ok := p.Get("Options")
	if !ok || v.Kind != pvXML {
		t.Fatalf("Options lost: %+v ok=%v", v, ok)
	}
	// Saved plist must parse again and keep the nested Options dict intact.
	p2, err := parsePlist(p.Bytes())
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	v2, ok := p2.Get("Options")
	if !ok || v2.Kind != pvXML || v2.Str != v.Str {
		t.Fatalf("Options changed on save: %+v", v2)
	}
	if len(p2.Entries) != len(p.Entries) {
		t.Fatalf("entry count changed: %d -> %d", len(p.Entries), len(p2.Entries))
	}
}