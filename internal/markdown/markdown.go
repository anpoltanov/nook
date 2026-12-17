// Package markdown renders card text on the server.
// The dialect is CommonMark plus GitHub Flavored Markdown. HTML is sanitized.
// @name becomes a mention only when that username is a member of the board.
package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var mentionKey = parser.NewContextKey()

var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	// Goldmark's task lists emit a disabled checkbox. Anything else on input is dropped.
	p.AllowElements("input")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`(?i)^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").OnElements("input")
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^mention$`)).OnElements("span")
	return p
}()

var engine = goldmark.New(
	goldmark.WithExtensions(extension.GFM, mentionExtension{}),
)

// Render returns sanitized HTML. names maps a lowercased username to the
// spelling stored on the account. A name that is not in the map stays text.
func Render(src string, names map[string]string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	pc := parser.NewContext()
	if len(names) > 0 {
		pc.Set(mentionKey, names)
	}
	var buf bytes.Buffer
	if err := engine.Convert([]byte(src), &buf, parser.WithContext(pc)); err != nil {
		return ""
	}
	return policy.Sanitize(buf.String())
}

type mentionExtension struct{}

func (mentionExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(
		util.Prioritized(mentionParser{}, 600),
	))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(mentionRenderer{}, 600),
	))
}

var kindMention = gast.NewNodeKind("Mention")

type mention struct {
	gast.BaseInline
	Name string
}

func (n *mention) Kind() gast.NodeKind { return kindMention }

func (n *mention) Dump(source []byte, level int) {}

type mentionParser struct{}

func (mentionParser) Trigger() []byte { return []byte{'@'} }

func (mentionParser) Parse(parent gast.Node, block text.Reader, pc parser.Context) gast.Node {
	before := block.PrecendingCharacter()
	if before <= 0xff && isUserByte(byte(before)) {
		return nil
	}
	line, _ := block.PeekLine()
	if len(line) < 2 || line[0] != '@' {
		return nil
	}
	j := 1
	for j < len(line) && isUserByte(line[j]) {
		j++
	}
	raw := line[1:j]
	if len(raw) < 1 || len(raw) > 32 || !isLetter(raw[0]) {
		return nil
	}
	names, _ := pc.Get(mentionKey).(map[string]string)
	canonical, ok := names[strings.ToLower(string(raw))]
	if !ok {
		return nil
	}
	block.Advance(j)
	return &mention{Name: canonical}
}

type mentionRenderer struct{}

func (mentionRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindMention, renderMention)
}

func renderMention(w util.BufWriter, source []byte, node gast.Node, entering bool) (gast.WalkStatus, error) {
	if !entering {
		return gast.WalkContinue, nil
	}
	n := node.(*mention)
	_, _ = w.WriteString(`<span class="mention">@`)
	_, _ = w.Write(util.EscapeHTML([]byte(n.Name)))
	_, _ = w.WriteString(`</span>`)
	return gast.WalkContinue, nil
}

func isLetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isUserByte(b byte) bool {
	return isLetter(b) || b >= '0' && b <= '9' || b == '_' || b == '-'
}
