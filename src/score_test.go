package main

import (
	"os"
	"testing"
)

func TestSQLiteScores(t *testing.T) {
	data, err := os.ReadFile("testdata/ScoreData.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	scores, source, err := scoresFromSQLite(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 600 {
		t.Fatalf("got %d scores, want 600 (%s)", len(scores), source)
	}
	for _, i := range []int{0, 1, 2, 17, 123, 599} {
		id := 100000000 + i
		s, ok := scores[id]
		if !ok {
			t.Fatalf("missing %d", id)
		}
		wantBas := (i * 7919) % 1000000
		wantMed := (i * 104729) % 1200000
		wantHar := (i * 1299709) % 1400000
		if s.Score[0] != wantBas || s.Score[1] != wantMed || s.Score[2] != wantHar {
			t.Fatalf("id %d scores = %v, want %d/%d/%d", id, s.Score, wantBas, wantMed, wantHar)
		}
		if s.AR[0] != float64(50+i%50) || s.AR[1] != float64(60+i%40) || s.AR[2] != float64(70+i%30) {
			t.Fatalf("id %d AR = %v", id, s.AR)
		}
		if s.FC[0] != (i%2 != 0) || s.FC[1] != (i%3 == 0) || s.FC[2] != (i%5 == 0) {
			t.Fatalf("id %d FC = %v", id, s.FC)
		}
	}
}

func TestLongScoreTable(t *testing.T) {
	data, err := os.ReadFile("testdata/scores_long.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	scores, source, err := scoresFromSQLite(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 50 {
		t.Fatalf("got %d (%s)", len(scores), source)
	}
	s := scores[100000007]
	if s.Score[0] != 100700 || s.Score[1] != 100701 || s.Score[2] != 100702 {
		t.Fatalf("scores = %v", s.Score)
	}
	if !s.FC[2] || s.FC[0] {
		t.Fatalf("fc = %v", s.FC)
	}
}

func TestGradeFor(t *testing.T) {
	cases := []struct {
		ar   float64
		rank int
		want string
	}{
		{98.7, 0, "AAA+"},
		{92, 0, "AAA"},
		{85, 0, "AA"},
		{75, 0, "A"},
		{55, 0, "B"},
		{10, 0, "C"},
		{0, 5, "AAA+"},
		{0, -1, ""},
	}
	for _, c := range cases {
		if got := gradeFor(c.ar, c.rank); got != c.want {
			t.Errorf("gradeFor(%v,%d)=%q want %q", c.ar, c.rank, got, c.want)
		}
	}
}
