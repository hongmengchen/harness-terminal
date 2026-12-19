package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

// notesHeight 是日志正文能占几行：留出三行招牌、空行和底部提示
func (m tuiModel) notesHeight() int {
	return max(m.height-7, 3)
}

// notesMaxScroll 是最多能往下滚几行
func (m tuiModel) notesMaxScroll() int {
	return max(len(m.notesLines(m.contentWidth()))-m.notesHeight(), 0)
}

// notesLines 把版本列表排成一行行文字；滚动按这个算
func (m tuiModel) notesLines(w int) []string {
	if m.note.loading {
		return []string{"  " + m.spin.View() + "  " + styles.Dim.Render("正在读取更新日志…")}
	}
	if m.note.err != "" {
		return []string{
			"  " + styles.Warn.Render(theme.Truncate("没读到更新日志: "+m.note.err, w-2)),
			"  " + styles.Dim.Render("按 r 重试，或看 "+m.note.tool.Repo+" 的 Releases"),
		}
	}
	if len(m.note.entries) == 0 {
		return []string{"  " + styles.Dim.Render("这个工具还没写更新日志")}
	}

	var lines []string
	for i, e := range m.note.entries {
		head := "  " + styles.Accent.Render("v"+e.Version)
		if e.Date != "" {
			head += "  " + styles.Dim.Render(e.Date)
		}
		switch {
		case i == 0 && e.Version == m.note.current:
			head += "  " + styles.Good.Render("当前 · 最新")
		case i == 0:
			head += "  " + styles.Warn.Render("最新")
		case e.Version == m.note.current:
			head += "  " + styles.Good.Render("当前")
		}
		lines = append(lines, head)
		for _, s := range e.Sections {
			if s.Title != "" {
				lines = append(lines, "    "+styles.Dim.Render(s.Title))
			}
			for _, it := range s.Items {
				lines = append(lines, wrapBullet(it, w-8)...)
			}
		}
		lines = append(lines, "")
	}
	return lines
}

// wrapBullet 把一条说明折成多行，续行缩进对齐在破折号后面
func wrapBullet(item string, width int) []string {
	if width < 12 {
		width = 12
	}
	parts := strings.Split(lipgloss.NewStyle().Width(width).Render(item), "\n")
	out := make([]string, 0, len(parts))
	for i, p := range parts {
		if i == 0 {
			out = append(out, "      - "+p)
		} else {
			out = append(out, "        "+p)
		}
	}
	return out
}

func (m tuiModel) contentWidth() int {
	w := m.width - 4
	if w < 40 {
		w = 40
	}
	if w > 110 {
		w = 110
	}
	return w
}

func runTUI() int {
	p := tea.NewProgram(newTUIModel(), tea.WithAltScreen())
	final, err := p.Run()
	// A program quit or terminal error can bypass the list's key handler.
	if m, ok := final.(tuiModel); ok {
		m.closePane()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "TUI 出错: "+err.Error())
		return 2
	}
	return 0
}
