package markdown

import (
	"strings"
	"testing"
)

func TestRenderMarkdown(t *testing.T) {
	html := Render("**bold** and ~~gone~~\n\n| a | b |\n| - | - |\n| 1 | 2 |\n\n- [x] packed\n\n```\ncode\n```\n", nil)
	for _, want := range []string{"<strong>bold</strong>", "<del>gone</del>", "<table>", `type="checkbox"`, "disabled", "checked", "<code>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	unsafe := Render("<script>alert(1)</script>\n\n[x](javascript:alert(1))\n", nil)
	if strings.Contains(strings.ToLower(unsafe), "<script") || strings.Contains(strings.ToLower(unsafe), "javascript:") {
		t.Fatalf("unsafe html survived: %s", unsafe)
	}
}

func TestMentions(t *testing.T) {
	names := map[string]string{"mira": "Mira"}
	html := Render("Ping @Mira and @stranger and email a@mira.com and `@mira`", names)
	if !strings.Contains(html, `<span class="mention">@Mira</span>`) {
		t.Fatalf("mention: %s", html)
	}
	if strings.Contains(html, `@stranger</span>`) {
		t.Fatalf("unknown name was linked: %s", html)
	}
	if strings.Contains(html, `mention">@mira</span>`) && strings.Contains(html, "a<span") {
		t.Fatalf("email was treated as a mention: %s", html)
	}
	if !strings.Contains(html, "<code>") || strings.Count(html, "mention") != 1 {
		t.Fatalf("code mention: %s", html)
	}
}
