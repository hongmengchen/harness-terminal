package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/hongmengchen/tui/theme"
)

// 右侧面板：把工具自己的 TUI 放进一个伪终端里跑，输出喂给一台虚拟终端，
// 再把虚拟终端的屏幕接在列表右边。两种进法——enter 全屏（整块终端交给它，
// 跟以前一样），p 就在右边开半屏，跟列表并排看。
//
// 已打开的面板可以切换全屏，只改变视口和键盘焦点，不重新启动工具。

// lines 是面板要画的每一行。逐格取单元格再拼回带样式的字符串：
// 这样光标能画成一个反色的格子，输入密码时也看得见自己在哪。
func (p *pane) lines() []string {
	p.screen.Lock()
	defer p.screen.Unlock()
	w, h := p.width, p.height
	if w <= 0 || h <= 0 {
		return nil
	}
	cur := p.term.CursorPosition()
	cx, cy := cur.X, cur.Y
	showCursor := p.focused && !p.exited && !p.term.CursorHidden()
	out := make([]string, h)
	for y := 0; y < h; y++ {
		line := uv.NewLine(w)
		for x := 0; x < w; x++ {
			if c := p.term.CellAt(x, y); c != nil {
				line[x] = *c
				line[x].Link = uv.Link{} // 不向外层终端转发子进程的 OSC 8 链接
			}
		}
		if showCursor && y == cy && cx >= 0 && cx < w {
			line[cx].Style.Attrs ^= uv.AttrReverse
		}
		out[y] = line.Render()
	}
	return out
}

// paneLayout 是左右两栏各占多少：面板取右半边，左边列表至少留 36 列，
// 底部提示和它们上面那条空行优先占位。
type paneLayout struct {
	leftW int
	paneW int
	rows  int // 两栏共同的高度，含面板标题行
	hints string
}

// paneFits 只看终端够不够宽够不够高，不排内容——提示栏要用它，
// 不能反过来让排版去问提示栏（会绕成环）。
func (m tuiModel) paneFits() bool {
	return paneSupported && m.width >= 80 && m.height >= 16
}

func (m tuiModel) paneLayout() (paneLayout, bool) {
	if !m.paneFits() {
		return paneLayout{}, false
	}
	paneW := m.width / 2
	if paneW > 84 {
		paneW = 84
	}
	leftW := m.width - paneW - 3 // 中间 " │ " 三列
	if leftW < 36 || paneW < 36 {
		return paneLayout{}, false
	}
	hints := m.listHints()
	hintLines := strings.Count(hints, "\n") + 1
	rows := m.height - 2 - hintLines - 1
	if rows < 2 {
		return paneLayout{}, false
	}
	return paneLayout{leftW: leftW, paneW: paneW, rows: rows, hints: hints}, true
}

// paneColumn 是右侧那一栏：第一行写工具名和状态，下面就是子进程的屏幕
func (m tuiModel) paneColumn(l paneLayout) []string {
	p := m.pane
	title := styles.Key.Render(p.tool.Key)
	switch {
	case p.exited:
		title += styles.Warn.Render("  已退出")
		if p.err != nil {
			title += styles.Dim.Render(" · " + oneLine(p.err.Error()))
		}
	case p.busy.Load():
		title += styles.Warn.Render("  输入过快，请重试")
	case p.err != nil:
		title += styles.Warn.Render("  调整大小失败")
	case p.focused:
		title += styles.Good.Render("  运行中 · 按键直接发过去")
	default:
		title += styles.Dim.Render("  运行中")
	}
	out := []string{title}
	screen := p.lines()
	for i := 0; i < l.rows-1; i++ {
		if i < len(screen) {
			out = append(out, screen[i])
		} else {
			out = append(out, "")
		}
	}
	return out
}

// viewSplit 把列表（左）和面板（右）并排拼起来，底部提示照旧横跨整屏
func (m tuiModel) viewSplit(l paneLayout) string {
	left := m.listBodyWithin(l.leftW, l.rows)
	right := m.paneColumn(l)
	bar := styles.Dim.Render(" │ ")
	var b strings.Builder
	for i := 0; i < l.rows; i++ {
		ls, rs := "", ""
		if i < len(left) {
			ls = left[i]
		}
		if i < len(right) {
			rs = right[i]
		}
		b.WriteString(fitWidth(ls, l.leftW))
		b.WriteString(bar)
		b.WriteString(fitWidth(rs, l.paneW))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(l.hints)
	return b.String()
}

// oneLine 把出错信息压成一行，标题行放得下
func oneLine(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	return theme.Truncate(s, 36)
}

// fitWidth 把一行补/裁到正好 w 列，ANSI 样式不占宽度
func fitWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if s != "" {
		if lipgloss.Width(s) > w {
			s = ansi.Truncate(s, w, "…")
		}
	}
	if n := lipgloss.Width(s); n < w {
		s += strings.Repeat(" ", w-n)
	}
	return s
}

// listBodyWithin 在 width×rows 的框里画列表本体（不含底部提示），
// 放不下时跟整屏一样先退紧凑版、再退只画光标附近
func (m tuiModel) listBodyWithin(width, rows int) []string {
	cp := m
	cp.width = width + 4 // contentWidth 会减掉 4
	body := cp.viewListBody(false, 0)
	if strings.Count(body, "\n") > rows {
		body = cp.viewListBody(true, 0)
	}
	if strings.Count(body, "\n") > rows {
		body = cp.viewListBody(true, max(rows-1, 1))
	}
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

// openPane 在右边开一份工具的 TUI。先关掉原来那份，键盘直接交给新的
func (m tuiModel) openPane(st toolState) (tea.Model, tea.Cmd) {
	bin := toolCopy(st)
	if bin == "" {
		return m, nil
	}
	// 初始尺寸按打开后的焦点提示计算，避免刚起进程就再 resize 一次。
	layout := m
	layout.pane = &pane{tool: st.Tool, focused: true}
	l, ok := layout.paneLayout()
	if !ok {
		return m, nil
	}
	m.closePane()
	p, err := startPane(st.Tool, bin, l.paneW, l.rows-1)
	if err != nil {
		m.state = result
		m.resultLines = []resultLine{
			{text: st.Tool.Key + " 没能在这里打开: " + err.Error(), ok: false},
			{text: "换 enter 全屏打开试试", ok: false},
		}
		return m, nil
	}
	p.focused = true
	m.pane = p
	return m, p.wait()
}

// closePane 收起右侧面板，子进程一起结束
func (m *tuiModel) closePane() {
	if m.pane == nil {
		return
	}
	m.pane.close()
	m.pane = nil
}

func (m tuiModel) paneFullscreen() bool {
	p := m.pane
	return p != nil && p.focused && (p.full || !m.paneFits())
}

// Fullscreen inside an existing PTY reserves one row for the way back.
// Don't add the normal list margins: a TUI expects the entire reported area.
func (m tuiModel) viewPaneFullscreen() string {
	if m.width < 1 || m.height < 1 {
		return ""
	}
	lines := m.pane.lines()
	if len(lines) > m.height-1 {
		lines = lines[:m.height-1]
	}
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(fitWidth(line, m.width))
		b.WriteByte('\n')
	}
	hint := "Tab 回到列表 · F7 发送 Tab"
	if m.paneFits() {
		hint = "Tab 回到列表 · F6 分栏 · F7 发送 Tab"
	}
	if m.pane.busy.Load() {
		hint = "输入过快，请重试 · " + hint
	} else if m.pane.err != nil {
		hint = "调整大小失败 · " + hint
	}
	b.WriteString(styles.Dim.Render(fitWidth(hint+" · "+m.pane.tool.Key, m.width)))
	return b.String()
}

// A narrow window temporarily shows just the focused side. Keep the PTY
// alive at its last size when hidden, including during a 0×0 minimize.
func (m *tuiModel) syncPaneSize() {
	if m.pane == nil || m.state != list || m.pane.exited {
		return
	}
	if m.paneFullscreen() {
		m.pane.resize(m.width, m.height-1)
	} else if l, ok := m.paneLayout(); ok {
		m.pane.resize(l.paneW, l.rows-1)
	}
}
