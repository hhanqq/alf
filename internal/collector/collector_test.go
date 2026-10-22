package collector

import "testing"

func TestWebLink(t *testing.T) {
	for link, want := range map[string]bool{
		"https://www.rbc.ru/economics/1": true,
		"HTTP://example.com/a":           true,
		" https://example.com/a ":        true,
		"javascript:alert(1)":            false,
		"data:text/html,<script>":        false,
		"//example.com/a":                false,
		"/news/1":                        false,
		"":                               false,
		"ftp://example.com/file":         false,
		"https:///no-host":               false,
	} {
		if got := webLink(link); got != want {
			t.Errorf("webLink(%q) = %v, want %v", link, got, want)
		}
	}
}
