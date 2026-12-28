package text

import (
	"regexp"
	"testing"
)

func TestColourf(t *testing.T) {
	for _, test := range []struct {
		format string
		args   []any
		want   string
	}{
		{"", nil, ""},
		{"%s", []any{""}, ""},
		{"Hello, %s!", []any{"世界 🌍"}, Reset + "Hello, 世界 🌍!"},
		{"§aAlex§r\njoined", nil, Reset + "§aAlex§r\njoined"},
		{"Progress 50%%", nil, Reset + "Progress 50%"},
		{"%s", nil, Reset + "%!s(MISSING)"},
		{"%d", []any{"x"}, Reset + "%!d(string=x)"},
		{"Hello", []any{42}, Reset + "Hello%!(EXTRA int=42)"},
		{"\xffa\xc2", nil, Reset + "\xffa\xc2"},
		{"a\x00b", nil, Reset + "a\x00b"},
		{"a\rb\r\nc", nil, Reset + "a\nb\nc"},
		{"A &amp; B &#60; C", nil, Reset + "A & B < C"},
		{"%s", []any{"<BLUE>A &amp; B</BLUE>"}, Reset + Blue + "A & B" + Reset},
		{"<red>Hello <b>world</b>!</red>", nil, Reset + Red + "Hello " + Reset + Red + Bold + "world" + Reset + Red + "!" + Reset},
		{"<Ranger> hi", nil, Reset + "<ranger> hi"},
		{"<!--hidden-->", nil, Reset},
		{"<red", nil, ""},
	} {
		if got := Colourf(test.format, test.args...); got != test.want {
			t.Errorf("Colourf(%q, %v) = %q, want %q", test.format, test.args, got, test.want)
		}
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{
		"", "plain text", "§aAlex§r defeated §bSteve§r", "§0§9§a§v", "§A§V§w§/§:§",
		"§§a§r§", "§§ab", "§a世界🌍§r", "\xff§a\xc2§\x00§9\xa7a\xfe",
	} {
		f.Add(s)
	}
	// Match the original expression, including on invalid UTF-8.
	codes := regexp.MustCompile("§[0-9a-v]")
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := Clean(s), codes.ReplaceAllString(s, ""); got != want {
			t.Errorf("Clean(%q) = %q, want %q", s, got, want)
		}
	})
}
