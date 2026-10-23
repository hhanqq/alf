package importer

import (
	"io"
	"slices"
	"strings"
	"testing"
)

func TestRecordValues(t *testing.T) {
	const data = "A;B;C\n" +
		"1.0;\"Опт; розница \"\"Юг\"\"\";китай, ТУРЦИЯ, Китай\n" +
		"x;;\n"

	var stats FileStats
	f, err := newCSVFile(strings.NewReader(string(rune(0xFEFF))+data), &stats, "A", "B", "C")
	if err != nil {
		t.Fatal(err)
	}

	r, err := f.next()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.flag("A"); got != true {
		t.Errorf("flag = %v, want true", got)
	}
	if got := r.text("B"); got != `Опт; розница "Юг"` {
		t.Errorf("text = %q", got)
	}
	if got := r.list("C"); !slices.Equal(got, []string{"КИТАЙ", "ТУРЦИЯ"}) {
		t.Errorf("list = %v", got)
	}

	r, err = f.next()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.flag("A"); got != nil {
		t.Errorf("invalid flag = %v, want nil", got)
	}
	if got := r.text("B"); got != nil {
		t.Errorf("empty text = %v, want nil", got)
	}
	if got := r.list("C"); got == nil || len(got) != 0 {
		t.Errorf("empty list = %#v, want empty non-nil slice", got)
	}
	if stats.Nulled["A"] != 1 {
		t.Errorf("nulled = %v, want A:1", stats.Nulled)
	}

	if _, err := f.next(); err != io.EOF {
		t.Errorf("err = %v, want EOF", err)
	}
}

func TestNextSkipsBrokenRows(t *testing.T) {
	var stats FileStats
	f, err := newCSVFile(strings.NewReader("A;B\n1;2\n3\n4;5\n"), &stats, "A")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		r, err := f.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r.raw("A"))
	}
	if !slices.Equal(got, []string{"1", "4"}) || stats.Rows != 3 || stats.Rejected != 1 {
		t.Errorf("got %v, stats %+v", got, stats)
	}
}

func TestMissingHeader(t *testing.T) {
	_, err := newCSVFile(strings.NewReader("A;B\n"), &FileStats{}, "A", "C")
	if err == nil {
		t.Fatal("want error for missing column C")
	}
}

func TestOkvedDivision(t *testing.T) {
	tests := map[string]any{
		"46.51":   int16(46),
		"41.2":    int16(41),
		"68.32.1": int16(68),
		"01.11":   int16(1),
		"":        nil,
		"abc":     nil,
		"100.1":   nil,
	}
	for code, want := range tests {
		stats := FileStats{}
		r := record{fields: []string{code}, index: map[string]int{"C": 0}, stats: &stats}
		if got := r.okvedDivision("C"); got != want {
			t.Errorf("okvedDivision(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestRevenuePlaceholder(t *testing.T) {
	tests := map[string]any{
		"1000":            nil,
		"1000.0":          nil,
		"1e3":             nil,
		"1000.5":          1000.5,
		"10000":           10000.0,
		"999":             999.0,
		"20000000000.0":   20000000000.0,
		"":                nil,
		"abc":             nil,
		"-1000":           -1000.0,
		"1000000000000.0": 1000000000000.0,
	}
	for raw, want := range tests {
		stats := FileStats{}
		r := record{fields: []string{raw}, index: map[string]int{"R": 0}, stats: &stats}
		if got := r.revenue("R"); got != want {
			t.Errorf("revenue(%q) = %v, want %v", raw, got, want)
		}
		placeholder := want == nil && raw != "" && raw != "abc"
		if (stats.RevenuePlaceholders == 1) != placeholder || (stats.Nulled["R"] == 1) != (raw == "abc") {
			t.Errorf("revenue(%q): stats %+v", raw, stats)
		}
	}
}

func TestValidID(t *testing.T) {
	tests := map[string]bool{
		"U_67": true, "U_": false, "F_1": false, "U_1a": false, "": false, "U_-1": false,
	}
	for id, want := range tests {
		if got := validID(id, "U_"); got != want {
			t.Errorf("validID(%q) = %v, want %v", id, got, want)
		}
	}
}
