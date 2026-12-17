package cmd

import (
	"io"
	"strings"
	"unicode"

	"github.com/fatih/color"
)

// tableCell 是表格中的一个单元格；span>1 表示横跨多列。
type tableCell struct {
	text  string
	span  int
	style *color.Color
}

// table 是一个支持 CJK 宽字符对齐、自动折行与跨列的最小终端表格。
type table struct {
	headers   []string
	maxWidths []int // 每列折行上限（显示宽度，0 表示不限制）
	rows      [][]tableCell
}

var (
	styleBorder = color.New(color.FgHiBlack)
	styleHeader = color.New(color.Bold, color.FgCyan)
)

func (t *table) render(w io.Writer) {
	cols := len(t.headers)
	widths := make([]int, cols)
	for i, h := range t.headers {
		widths[i] = displayWidth(h)
	}

	type prepared struct {
		cell  tableCell
		col   int
		span  int
		lines []string
	}
	rows := make([][]prepared, len(t.rows))
	for ri, row := range t.rows {
		col := 0
		for _, c := range row {
			span := c.span
			if span < 1 {
				span = 1
			}
			p := prepared{cell: c, col: col, span: span}
			if span == 1 {
				maxW := 0
				if col < len(t.maxWidths) {
					maxW = t.maxWidths[col]
				}
				p.lines = wrapCell(c.text, maxW)
				for _, l := range p.lines {
					if wd := displayWidth(l); wd > widths[col] {
						widths[col] = wd
					}
				}
			}
			rows[ri] = append(rows[ri], p)
			col += span
		}
	}

	// 跨列单元格可用的内容宽度（被合并掉的内部竖线计入可用空间）
	usableWidth := func(col, span int) int {
		usable := 0
		for j := col; j < col+span && j < cols; j++ {
			usable += widths[j] + 2
		}
		return usable + span - 1 - 2
	}

	writeBorder := func(left, mid, right string) {
		var b strings.Builder
		b.WriteString(left)
		for i, wd := range widths {
			if i > 0 {
				b.WriteString(mid)
			}
			b.WriteString(strings.Repeat("─", wd+2))
		}
		b.WriteString(right)
		io.WriteString(w, styleBorder.Sprint(b.String())+"\n")
	}

	writeBorder("┌", "┬", "┐")

	var hb strings.Builder
	hb.WriteString(styleBorder.Sprint("│"))
	for i, h := range t.headers {
		hb.WriteString(" " + styleHeader.Sprint(padRight(h, widths[i])) + " ")
		hb.WriteString(styleBorder.Sprint("│"))
	}
	io.WriteString(w, hb.String()+"\n")

	writeBorder("├", "┼", "┤")

	for ri, row := range rows {
		height := 1
		for i := range row {
			p := &row[i]
			if p.span > 1 {
				p.lines = wrapCell(p.cell.text, usableWidth(p.col, p.span))
			}
			if len(p.lines) > height {
				height = len(p.lines)
			}
		}
		for li := 0; li < height; li++ {
			var b strings.Builder
			b.WriteString(styleBorder.Sprint("│"))
			for _, p := range row {
				line := ""
				if li < len(p.lines) {
					line = p.lines[li]
				}
				var padded string
				if p.span > 1 {
					padded = padRight(line, usableWidth(p.col, p.span))
				} else {
					padded = padRight(line, widths[p.col])
				}
				if p.cell.style != nil {
					padded = p.cell.style.Sprint(padded)
				}
				b.WriteString(" " + padded + " ")
				b.WriteString(styleBorder.Sprint("│"))
			}
			io.WriteString(w, b.String()+"\n")
		}
		if ri == len(rows)-1 {
			writeBorder("└", "┴", "┘")
		} else {
			writeBorder("├", "┼", "┤")
		}
	}
	if len(rows) == 0 {
		writeBorder("└", "┴", "┘")
	}
}

// padRight 用空格补齐到指定显示宽度；s 中若含 ANSI 颜色序列会干扰计算，
// 因此调用方应先补齐再着色。
func padRight(s string, width int) string {
	if wd := displayWidth(s); wd < width {
		return s + strings.Repeat(" ", width-wd)
	}
	return s
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeDisplayWidth(r)
	}
	return w
}

func runeDisplayWidth(r rune) int {
	if r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if isWideRune(r) {
		return 2
	}
	return 1
}

// isWideRune 判断是否为东亚宽字符（CJK 汉字、假名、谚文、全角符号、emoji 等）。
func isWideRune(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r == 0x2329, r == 0x232a,
		r >= 0x2e80 && r <= 0x303e,
		r >= 0x3041 && r <= 0x33ff,
		r >= 0x3400 && r <= 0x4dbf,
		r >= 0x4e00 && r <= 0x9fff,
		r >= 0xa000 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe30 && r <= 0xfe4f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x3fffd:
		return true
	}
	return false
}

// wrapCell 按显示宽度折行，text 中的换行符保留。
func wrapCell(text string, width int) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		out = append(out, wrapLine(line, width)...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// wrapLine 优先在空格处折行，单个超宽词则按字符硬切。
func wrapLine(s string, width int) []string {
	if width <= 0 || displayWidth(s) <= width {
		return []string{s}
	}
	var lines []string
	var cur []rune
	curW := 0
	flush := func() {
		lines = append(lines, strings.TrimRight(string(cur), " "))
		cur = cur[:0]
		curW = 0
	}
	for _, field := range strings.Fields(s) {
		fw := displayWidth(field)
		if curW > 0 && curW+1+fw > width {
			flush()
		}
		if fw > width {
			for _, r := range field {
				rw := runeDisplayWidth(r)
				if curW > 0 && curW+rw > width {
					flush()
				}
				cur = append(cur, r)
				curW += rw
			}
			continue
		}
		if curW > 0 {
			cur = append(cur, ' ')
			curW++
		}
		cur = append(cur, []rune(field)...)
		curW += fw
	}
	if len(cur) > 0 || len(lines) == 0 {
		lines = append(lines, strings.TrimRight(string(cur), " "))
	}
	return lines
}
