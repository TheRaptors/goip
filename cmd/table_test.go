package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"

	"goip/internal/source"
)

func TestDisplayWidth(t *testing.T) {
	cases := []struct {
		s    string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"数据源", 6},
		{"运营商 / 组织", 13},
		{"AS15169 Google LLC", 18},
		{"✗ 请求超时", 10},
		{"美国 加利福尼亚州 圣克拉拉", 26},
		{"IBM 美国", 8},
	}
	for _, c := range cases {
		if got := displayWidth(c.s); got != c.want {
			t.Errorf("displayWidth(%q) = %d, want %d", c.s, got, c.want)
		}
	}

	// 每个宽字符补齐后显示宽度应一致
	padded := padRight("数据源", 10)
	if padded != "数据源    " {
		t.Errorf("padRight(%q, 10) = %q", "数据源", padded)
	}
	if displayWidth(padded) != 10 {
		t.Errorf("padded width = %d, want 10", displayWidth(padded))
	}
}

func TestWrapLine(t *testing.T) {
	cases := []struct {
		s     string
		width int
		want  []string
	}{
		{"abc", 5, []string{"abc"}},
		{"abc def", 10, []string{"abc def"}},
		{"美国 加利福尼亚州 圣克拉拉", 12, []string{"美国", "加利福尼亚州", "圣克拉拉"}},
		{"abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"Google LLC / Google Public DNS", 20, []string{"Google LLC / Google", "Public DNS"}},
	}
	for _, c := range cases {
		got := wrapLine(c.s, c.width)
		if len(got) != len(c.want) {
			t.Errorf("wrapLine(%q, %d) = %q, want %q", c.s, c.width, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("wrapLine(%q, %d) = %q, want %q", c.s, c.width, got, c.want)
				break
			}
		}
		for _, l := range got {
			if displayWidth(l) > c.width {
				t.Errorf("wrapLine(%q, %d) line %q width %d exceeds limit", c.s, c.width, l, displayWidth(l))
			}
		}
	}
}

func TestRenderResultTableAligned(t *testing.T) {
	color.NoColor = true
	results := []source.Result{
		{
			Source: "ip.sb",
			OK:     true,
			Data: &source.Record{
				IP:      "8.8.8.8",
				Country: "United States",
				Region:  "California",
				City:    "Mountain View",
				ASN:     "AS15169",
				ASName:  "Google LLC",
				ISP:     "Google",
			},
		},
		{
			Source: "ipinfo.io",
			OK:     true,
			Data: &source.Record{
				IP:          "8.8.8.8",
				CountryCode: "US",
				Region:      "California",
				City:        "Mountain View",
				Org:         "AS15169 Google LLC",
				Hostname:    "dns.google",
			},
		},
		{
			Source: "cip.cc",
			OK:     true,
			Data: &source.Record{
				IP:       "8.8.8.8",
				Location: "美国 加利福尼亚州 圣克拉拉",
				ISP:      "谷歌公司DNS服务器",
			},
		},
		{
			Source: "rdap",
			OK:     true,
			Data: &source.Record{
				IP:          "8.8.8.8",
				CountryCode: "US",
				Org:         "Google LLC",
				Extra: map[string]any{
					"network":    "GOGL",
					"range":      "8.8.8.0 - 8.8.8.255",
					"type":       "DIRECT ALLOCATION",
					"registered": "2023-12-28",
					"abuse":      "arin-contact@google.com",
				},
			},
		},
		{
			Source: "ipwho.is",
			OK:     false,
			Error:  "请求超时",
		},
	}
	tbl := newResultTable(results)
	var buf bytes.Buffer
	tbl.render(&buf)
	out := buf.String()

	// 所有行（边框、表头、数据行、折行后的续行）显示宽度必须完全一致
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 6 {
		t.Fatalf("unexpected output:\n%s", out)
	}
	wantW := displayWidth(lines[0])
	if !strings.HasPrefix(lines[0], "┌") {
		t.Errorf("first line = %q, want top border", lines[0])
	}
	for i, l := range lines {
		for _, r := range l {
			if r < 0x20 {
				t.Errorf("line %d contains control char %q", i, r)
			}
		}
		if wd := displayWidth(l); wd != wantW {
			t.Errorf("line %d width = %d, want %d: %q", i, wd, wantW, l)
		}
		if (strings.HasPrefix(l, "│") || strings.HasPrefix(l, "├")) && !strings.HasSuffix(l, "│") && !strings.HasSuffix(l, "┤") {
			t.Errorf("line %d border misaligned: %q", i, l)
		}
	}
	if !strings.HasPrefix(lines[len(lines)-1], "└") {
		t.Errorf("last line = %q, want bottom border", lines[len(lines)-1])
	}

	for _, want := range []string{"数据源", "归属地", "运营商 / 组织", "备注", "ip.sb", "谷歌公司DNS服务器", "dns.google", "✗ 请求超时", "GOGL"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}

	// 错误行跨列显示
	for _, l := range lines {
		if strings.Contains(l, "✗ 请求超时") {
			if !strings.Contains(l, "ipwho.is") {
				t.Errorf("error row missing source name: %q", l)
			}
		}
	}
}

func TestRenderIPTextWithHeader(t *testing.T) {
	color.NoColor = true
	var buf bytes.Buffer
	renderIPText(&buf, "8.8.8.8", []source.Result{
		{Source: "ip.sb", OK: true, Data: &source.Record{Country: "United States", ASN: "AS15169", ASName: "Google LLC"}},
	})
	out := buf.String()
	if !strings.HasPrefix(out, "8.8.8.8\n┌") {
		t.Errorf("unexpected header/table prefix:\n%s", out)
	}
	if !strings.Contains(out, "AS15169 Google LLC") {
		t.Errorf("missing network cell:\n%s", out)
	}
}

// 备注列应包含主机名与 rdap 扩展字段，cip.cc 的数据二/数据三不进入备注。
func TestNotesCell(t *testing.T) {
	r := &source.Record{
		Hostname: "dns.google",
		Extra: map[string]any{
			"数据二":   "中国 | 电信",
			"range": "1.1.1.0 - 1.1.1.255",
		},
	}
	got := notesCell(r)
	if !strings.Contains(got, "主机名: dns.google") || !strings.Contains(got, "号段: 1.1.1.0 - 1.1.1.255") {
		t.Errorf("notesCell = %q", got)
	}
	if strings.Contains(got, "数据二") {
		t.Errorf("notesCell should skip cip.cc extra fields: %q", got)
	}
	if notesCell(&source.Record{}) != "-" {
		t.Errorf("empty record notes = %q, want -", notesCell(&source.Record{}))
	}
}
