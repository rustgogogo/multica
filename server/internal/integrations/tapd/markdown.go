package tapd

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	blankLines     = regexp.MustCompile(`\n{3,}`)
	listMarkerLine = regexp.MustCompile(`^\s*(-|\d+\.)\s*$`)
)

func lastLine(s string) string {
	return s[strings.LastIndex(s, "\n")+1:]
}

// HTMLToMarkdown converts a TAPD rich-text body to Markdown. It keeps the
// structure people write in TAPD (paragraphs, headings, emphasis, links,
// images, lists, code, quotes, tables) and drops styling. Relative link and
// image URLs resolve against the TAPD web host.
func HTMLToMarkdown(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	nodes, err := html.ParseFragment(strings.NewReader(src), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return strings.TrimSpace(src)
	}
	w := &mdWriter{}
	for _, n := range nodes {
		w.node(n)
	}
	out := blankLines.ReplaceAllString(w.b.String(), "\n\n")
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

type mdWriter struct {
	b strings.Builder
	// listStack holds, per open list, the next ordinal (0 for bullets).
	listStack []int
	inPre     bool
}

func (w *mdWriter) block() {
	s := w.b.String()
	switch {
	case s == "", strings.HasSuffix(s, "\n\n"):
	case strings.HasSuffix(s, "\n"):
		w.b.WriteString("\n")
	default:
		w.b.WriteString("\n\n")
	}
}

func (w *mdWriter) newline() {
	s := w.b.String()
	if s != "" && !strings.HasSuffix(s, "\n") {
		w.b.WriteString("\n")
	}
}

func (w *mdWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.node(c)
	}
}

func (w *mdWriter) node(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.text(n.Data)
		return
	case html.ElementNode:
	default:
		w.children(n)
		return
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head:
	case atom.Br:
		// A blank line, not a two-space hard break: trailing spaces are
		// trimmed below, and every Markdown renderer honours a paragraph.
		if len(w.listStack) > 0 {
			w.newline()
			w.b.WriteString(strings.Repeat("  ", len(w.listStack)))
		} else {
			w.block()
		}
	case atom.P, atom.Div, atom.Section, atom.Article:
		if len(w.listStack) > 0 {
			// TAPD wraps list item text in paragraphs; keep it on the
			// marker's line, and later paragraphs indented under it.
			if !listMarkerLine.MatchString(lastLine(w.b.String())) {
				w.newline()
				w.b.WriteString(strings.Repeat("  ", len(w.listStack)))
			}
			w.children(n)
			return
		}
		w.block()
		w.children(n)
		w.block()
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		w.block()
		w.b.WriteString(strings.Repeat("#", int(n.Data[1]-'0')) + " ")
		w.b.WriteString(strings.TrimSpace(inlineText(n)))
		w.block()
	case atom.B, atom.Strong:
		w.wrap(n, "**")
	case atom.I, atom.Em:
		w.wrap(n, "*")
	case atom.S, atom.Strike, atom.Del:
		w.wrap(n, "~~")
	case atom.Code:
		if w.inPre {
			w.children(n)
		} else {
			w.wrap(n, "`")
		}
	case atom.Pre:
		w.block()
		w.b.WriteString("```\n")
		w.inPre = true
		w.children(n)
		w.inPre = false
		w.newline()
		w.b.WriteString("```")
		w.block()
	case atom.A:
		href := resolveURL(attr(n, "href"))
		label := strings.TrimSpace(inlineText(n))
		switch {
		case href == "":
			w.children(n)
		case label == "" || label == href:
			w.b.WriteString("<" + href + ">")
		default:
			w.b.WriteString("[" + escapeBrackets(label) + "](" + href + ")")
		}
	case atom.Img:
		if src := resolveURL(attr(n, "src")); src != "" {
			w.b.WriteString("![" + escapeBrackets(attr(n, "alt")) + "](" + src + ")")
		}
	case atom.Ul, atom.Ol:
		start := 0
		if n.DataAtom == atom.Ol {
			start = 1
		}
		if len(w.listStack) == 0 {
			w.block()
		} else {
			w.newline()
		}
		w.listStack = append(w.listStack, start)
		w.children(n)
		w.listStack = w.listStack[:len(w.listStack)-1]
		if len(w.listStack) == 0 {
			w.block()
		}
	case atom.Li:
		w.newline()
		depth := len(w.listStack)
		marker := "- "
		if depth > 0 && w.listStack[depth-1] > 0 {
			marker = strconv.Itoa(w.listStack[depth-1]) + ". "
			w.listStack[depth-1]++
		}
		if depth > 1 {
			w.b.WriteString(strings.Repeat("  ", depth-1))
		}
		w.b.WriteString(marker)
		w.children(n)
	case atom.Blockquote:
		w.block()
		inner := HTMLToMarkdown(renderChildren(n))
		for _, line := range strings.Split(inner, "\n") {
			w.b.WriteString("> " + line + "\n")
		}
		w.block()
	case atom.Hr:
		w.block()
		w.b.WriteString("---")
		w.block()
	case atom.Table:
		w.block()
		w.table(n)
		w.block()
	default:
		w.children(n)
	}
}

func (w *mdWriter) text(s string) {
	if w.inPre {
		w.b.WriteString(s)
		return
	}
	s = strings.ReplaceAll(s, "\u00a0", " ")
	core := strings.Join(strings.Fields(s), " ")
	// Whitespace around a run separates it from its inline neighbours; it
	// never starts a line (trailing spaces are trimmed at the end).
	if core == "" || isSpace(s[0]) {
		if cur := w.b.String(); cur != "" && !strings.HasSuffix(cur, "\n") && !strings.HasSuffix(cur, " ") {
			w.b.WriteString(" ")
		}
	}
	if core == "" {
		return
	}
	w.b.WriteString(core)
	if isSpace(s[len(s)-1]) {
		w.b.WriteString(" ")
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }

func (w *mdWriter) wrap(n *html.Node, mark string) {
	inner := strings.TrimSpace(inlineText(n))
	if inner == "" {
		return
	}
	w.b.WriteString(mark + inner + mark)
}

// table renders rows as a Markdown table; the first row is the header.
func (w *mdWriter) table(n *html.Node) {
	var rows [][]string
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.ElementNode && x.DataAtom == atom.Tr {
			var cells []string
			for c := x.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
					cells = append(cells, TableCell(HTMLToMarkdown(renderChildren(c))))
				}
			}
			if len(cells) > 0 {
				rows = append(rows, cells)
			}
			return
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	if len(rows) == 0 {
		return
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	for i, r := range rows {
		for len(r) < cols {
			r = append(r, "")
		}
		w.b.WriteString("| " + strings.Join(r, " | ") + " |\n")
		if i == 0 {
			w.b.WriteString("|" + strings.Repeat(" --- |", cols) + "\n")
		}
	}
}

// TableCell makes a value safe for one Markdown table cell.
func TableCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", "")
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}

func inlineText(n *html.Node) string {
	w := &mdWriter{}
	w.children(n)
	return strings.ReplaceAll(w.b.String(), "\n", " ")
}

func renderChildren(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&b, c)
	}
	return b.String()
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

// resolveURL makes TAPD's site-relative URLs absolute and drops script URLs.
func resolveURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	if !u.IsAbs() {
		base, _ := url.Parse(WebBaseURL + "/")
		u = base.ResolveReference(u)
	}
	return strings.ReplaceAll(strings.ReplaceAll(u.String(), "(", "%28"), ")", "%29")
}

func escapeBrackets(s string) string {
	return strings.NewReplacer("[", `\[`, "]", `\]`).Replace(s)
}
