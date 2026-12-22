package tapd

import "testing"

func TestHTMLToMarkdown(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"empty", "  ", ""},
		{"paragraphs and emphasis", "<p>Hello <b>bold</b> and <i>it</i></p><p>Second&nbsp;line</p>", "Hello **bold** and *it*\n\nSecond line"},
		{"nested paragraph and line break", "<p><p><b>Env</b></p><p style=\"padding-left:2em\">dev<br>stage</p></p>", "**Env**\n\ndev\n\nstage"},
		{"relative image and link", `<p><img src="/tfl/captures/a.png"> see <a href="https://example.com/doc">doc</a></p>`, "![](https://www.tapd.cn/tfl/captures/a.png) see [doc](https://example.com/doc)"},
		{"bare link", `<a href="https://example.com/x">https://example.com/x</a>`, "<https://example.com/x>"},
		{"script url dropped", `<a href="javascript:alert(1)">x</a>`, "x"},
		{"lists", "<ol><li>one</li><li>two<ul><li>sub</li></ul></li></ol>", "1. one\n2. two\n  - sub"},
		{"paragraphs inside list items", "<ul><li><p><b>Main</b>: keep</p></li><li><p>Sub</p><p>more</p><ul><li>deep</li></ul></li></ul><ol><li><p>hit</p></li></ol>", "- **Main**: keep\n- Sub\n  more\n  - deep\n\n1. hit"},
		{"heading", "<h2>Title</h2><p>body</p>", "## Title\n\nbody"},
		{"code block", "<pre><code>a := 1\nb := 2</code></pre>", "```\na := 1\nb := 2\n```"},
		{"table", "<table><tr><th>k</th><th>v</th></tr><tr><td>a|b</td><td>c</td></tr></table>", "| k | v |\n| --- | --- |\n| a\\|b | c |"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HTMLToMarkdown(tc.in); got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
