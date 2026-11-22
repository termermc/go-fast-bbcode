package bbcode

import (
	"strings"
	"testing"
)

var voidElems = map[string]bool{"br": true, "img": true}

var safeURLPrefixes = []string{"http://", "https://", "ftp://", "mailto:", "/", "#", "?"}

// checkWellFormed verifies that out is balanced HTML made only of elements
// the renderer emits, and that every href/src attribute is a safe URL.
func checkWellFormed(t testing.TB, out string) {
	t.Helper()
	var stack []string
	s := out
	for {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			break
		}
		if j := strings.IndexByte(s[:i], '>'); j >= 0 {
			t.Fatalf("stray '>' in text: %q", out)
		}
		s = s[i+1:]
		j := strings.IndexByte(s, '>')
		if j < 0 {
			t.Fatalf("unterminated tag in %q", out)
		}
		tag := s[:j]
		s = s[j+1:]
		if strings.HasPrefix(tag, "/") {
			name := tag[1:]
			if len(stack) == 0 || stack[len(stack)-1] != name {
				t.Fatalf("mismatched </%s> (stack %v) in %q", name, stack, out)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		name, attrs, _ := strings.Cut(strings.TrimSuffix(tag, " /"), " ")
		for _, c := range name {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
				t.Fatalf("bad element name %q in %q", name, out)
			}
		}
		checkAttrs(t, attrs, out)
		if !voidElems[name] {
			stack = append(stack, name)
		}
	}
	if strings.IndexByte(s, '>') >= 0 {
		t.Fatalf("stray '>' in text: %q", out)
	}
	if len(stack) > 0 {
		t.Fatalf("unclosed elements %v in %q", stack, out)
	}
}

func checkAttrs(t testing.TB, attrs, out string) {
	t.Helper()
	for attrs = strings.TrimSpace(attrs); attrs != ""; attrs = strings.TrimSpace(attrs) {
		k, rest, hasVal := strings.Cut(attrs, "=")
		if !hasVal || strings.ContainsAny(k, " \"'") {
			// boolean attribute
			k, rest, _ = strings.Cut(attrs, " ")
			if k != "allowfullscreen" {
				t.Fatalf("unexpected attribute %q in %q", k, out)
			}
			attrs = rest
			continue
		}
		if !strings.HasPrefix(rest, `"`) {
			t.Fatalf("unquoted attribute %q in %q", k, out)
		}
		v, rest, ok := strings.Cut(rest[1:], `"`)
		if !ok {
			t.Fatalf("unterminated attribute in %q", out)
		}
		if strings.ContainsAny(v, "<>") || (k != "style" && strings.Contains(v, "'")) {
			t.Fatalf("unescaped attribute value %q in %q", v, out)
		}
		if k == "href" || k == "src" {
			safe := false
			for _, p := range safeURLPrefixes {
				if strings.HasPrefix(strings.ToLower(v), p) {
					safe = true
				}
			}
			if !safe {
				t.Fatalf("unsafe URL %q in %q", v, out)
			}
		}
		if k == "style" && strings.ContainsAny(v, ";{}\\") {
			t.Fatalf("suspicious style %q in %q", v, out)
		}
		attrs = rest
	}
}

func FuzzRender(f *testing.F) {
	seeds := []string{
		"[b]x[/b]", "[list][*]a[*]b[/list]", "[table][tr][td]x[/td][/tr][/table]",
		"[url=http://a]x[/url]", "[code=rich][b]x[/b][/code]", "[quote=\"a, post: 1\"]x[/quote]",
		"[img alt=x]http://a/b.png[/img]", "[b][i]x[/b][/i]", "[list]x[table]y[/list]",
		"a\n[quote]\nb\n[/quote]\nc", "[media=youtube]abc:12[/media]", "[spoiler=\"a]b\"]x[/spoiler]",
		"[size=7][color=#fff][font=Arial]x[/font][/color][/size]", "[email]a@b.c[/email]",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	p := XenForo()
	f.Fuzz(func(t *testing.T, in string) {
		out := p.RenderString(in)
		checkWellFormed(t, out)
		var a Arena
		if got := string(a.RenderString(p, in)); got != out {
			t.Fatalf("arena render differs")
		}
	})
}
