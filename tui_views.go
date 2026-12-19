package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

func (m tuiModel) viewWorking() string {
	out := "  " + m.spin.View() + "  " + styles.Dim.Render(theme.Truncate(m.workText, max(18, m.contentWidth()-6)))
	if bar := m.progressBar(); bar != "" {
		out += "\n" + bar
	}
	return out
}

// progressBar 画下载进度：只装一个工具时就是它自己下到哪了，
// 一键更新时把「第几个」和「这个下到哪」合成一条总进度，还没开始的算 0。
// 下载真正占时间，下载前（查版本）和解压后（替换文件）都没有比例可算，不画条
func (m tuiModel) progressBar() string {
	if m.progBytes <= 0 && m.progDone <= 0 {
		return ""
	}
	// 对方没给 Content-Length、也不是一键更新：画不出比例，只报已下载多少
	if m.progBytes <= 0 && m.progTotal == 0 {
		return "     " + styles.Dim.Render("已下载 "+humanSize(m.progDone))
	}

	inner := 0.0
	if m.progBytes > 0 {
		inner = float64(m.progDone) / float64(m.progBytes)
		inner = min(inner, 1)
	}
	frac := inner
	if m.progTotal > 1 {
		frac = (float64(m.progIndex-1) + inner) / float64(m.progTotal)
	}

	width := 24
	if m.width > 0 {
		width = clampInt(m.width-38, 12, 30)
	}
	filled := int(frac*float64(width) + 0.5)
	bar := styleBarFill.Render(strings.Repeat(barFill, filled)) +
		styleBarEmpty.Render(strings.Repeat(barEmpty, width-filled))

	// 对齐到上面那行字：两个空格缩进 + 转圈的一个字符 + 两个空格
	out := "     " + bar + "  " + styles.Dim.Render(fmt.Sprintf("%3d%%", int(frac*100+0.5)))
	if m.progBytes > 0 {
		out += "  " + styles.Dim.Render(humanSize(m.progDone)+" / "+humanSize(m.progBytes))
	} else {
		out += "  " + styles.Dim.Render("已下载 "+humanSize(m.progDone))
	}
	return out
}

func (m tuiModel) viewResult() string {
	allOK := true
	for _, l := range m.resultLines {
		if !l.ok {
			allOK = false
		}
	}
	head := styles.Bad.Render("✗ 操作失败")
	if allOK {
		head = styles.Good.Render("✓ 完成")
	}

	var b strings.Builder
	b.WriteString(styles.Title.Render("hmck") + "  " + head + "\n\n")
	for _, l := range m.resultLines {
		style := styles.Good
		if !l.ok {
			style = styles.Bad
		}
		b.WriteString("  " + style.Render(l.text) + "\n")
	}
	b.WriteString("\n")
	if m.exitOnResult {
		b.WriteString(styles.Hints("任意键", "退出"))
	} else {
		b.WriteString(styles.Hints("任意键", "返回"))
	}
	return b.String()
}

// viewNotes 是更新日志页：左边是所选工具的招牌，右边是版本号和状态
func (m tuiModel) viewNotes() string {
	var b strings.Builder
	logo := toolLogo(m.note.tool)

	sub := ""
	switch {
	case m.note.current != "" && m.note.latest != "":
		sub = styles.Dim.Render("当前 " + m.note.current + " · 最新 " + m.note.latest)
	case m.note.current != "":
		sub = styles.Dim.Render("当前 " + m.note.current)
	case m.note.latest != "":
		sub = styles.Dim.Render("最新 " + m.note.latest + " · 还没安装")
	default:
		sub = styles.Dim.Render("还没安装")
	}
	head := []string{
		styles.Title.Render(m.note.tool.Key) + styles.Dim.Render("  更新日志"),
		sub,
		styles.Dim.Render(m.note.tool.Repo),
	}
	for i, l := range logo {
		b.WriteString(l)
		if i < len(head) {
			b.WriteString("  " + head[i])
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	lines := m.notesLines(m.contentWidth())
	start := clampInt(m.note.scroll, 0, max(len(lines)-m.notesHeight(), 0))
	end := min(start+m.notesHeight(), len(lines))
	for _, l := range lines[start:end] {
		b.WriteString(l + "\n")
	}
	// 内容不满一屏时补空行，底部提示不会跟着跳
	for i := end - start; i < m.notesHeight(); i++ {
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.viewHints("↑↓", "滚动", "pgup/pgdn", "翻页", "r", "刷新", "esc", "返回"))
	return b.String()
}

// viewInfo 是信息页：左边招牌，右边一句话讲清情况，下面一行行明细。
// 内容每次从 states 现算，所以后台查回来的最新版本会直接出现在页面上
func (m tuiModel) viewInfo() string {
	st := m.stateOf(m.info.tool.Key)
	info := toolInfoFor(st)
	w := m.contentWidth()

	head := []string{
		styles.Title.Render(st.Tool.Key) + styles.Dim.Render("  信息"),
		kindStyle(info.Kind).Render(theme.Truncate(info.Headline, w-4)),
		styles.Dim.Render(st.Tool.Repo),
	}
	var b strings.Builder
	for i, l := range toolLogo(st.Tool) {
		b.WriteString(l)
		if i < len(head) {
			b.WriteString("  " + head[i])
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	if !m.localReady {
		b.WriteString("  " + m.spin.View() + "  " + styles.Dim.Render("正在读取本地安装位置…") + "\n")
	} else {
		keyW := 2
		for _, f := range info.Fields {
			keyW = max(keyW, lipgloss.Width(f.Key))
		}
		keyW = min(keyW, 10)
		for _, f := range info.Fields {
			for i, v := range strings.Split(f.Value, "\n") {
				key := strings.Repeat(" ", keyW)
				if i == 0 {
					key = styles.Dim.Render(theme.Pad(f.Key, keyW))
				}
				b.WriteString("  " + key + "  " +
					kindStyle(f.Kind).Render(theme.Truncate(v, w-keyW-4)) + "\n")
			}
		}
	}
	if info.Err != "" {
		b.WriteString("  " + styles.Bad.Render(theme.Truncate(info.Err, w-2)) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(m.viewHints("g", "更新日志", "u", "升级/安装", "d", "卸载", "r", "重新检查", "esc", "返回"))
	return b.String()
}

// viewConfirm 是卸载确认页：先摊开删什么、留什么，再让人把工具名敲一遍。
// 删列表用的是和 info 页同一套行格式，颜色一眼就能分出「删」和「留」
func (m tuiModel) viewConfirm() string {
	st := m.confirm.tool
	fields := uninstallPreview(st)
	w := m.contentWidth()

	head := []string{
		styles.Title.Render(st.Tool.Key) + styles.Dim.Render("  卸载"),
		styles.Warn.Render("下面这些会被删掉"),
		styles.Dim.Render(st.Tool.Repo),
	}
	var b strings.Builder
	for i, l := range toolLogo(st.Tool) {
		b.WriteString(l)
		if i < len(head) {
			b.WriteString("  " + head[i])
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	keyW := 2
	for _, f := range fields {
		keyW = max(keyW, lipgloss.Width(f.Key))
	}
	for _, f := range fields {
		b.WriteString("  " + styles.Dim.Render(theme.Pad(f.Key, keyW)) + "  " +
			kindStyle(f.Kind).Render(theme.Truncate(f.Value, w-keyW-4)) + "\n")
	}
	if st.Tool.Self {
		b.WriteString("\n")
		b.WriteString("  " + styles.Bad.Render("这是 hmck 自己：删了 hmck 就没了，要装回来得重新下载一次。") + "\n")
	}

	b.WriteString("\n")
	b.WriteString("  " + styles.Dim.Render("输入 ") + styles.Key.Render(st.Tool.Key) +
		styles.Dim.Render(" 再按 enter 删除，esc 取消") + "\n")
	cursor := styles.Accent.Render("> ") + m.confirm.typed + styles.Accent.Render("█")
	if m.confirm.nameMatches() {
		cursor = styles.Good.Render("> ") + styles.Good.Render(m.confirm.typed) + styles.Good.Render("█")
	}
	b.WriteString(cursor + "\n")
	if m.confirm.err != "" {
		b.WriteString("  " + styles.Bad.Render(m.confirm.err) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(m.viewHints("enter", "确认卸载", "esc", "算了", "ctrl+c", "退出"))
	return b.String()
}

// viewCatalog 是工具目录页：一行一个工具，右边是它在本机的状态。
// 选中那一行下面补出仓库和平台，够判断要不要装
func (m tuiModel) viewCatalog() string {
	w := m.contentWidth()
	rows := m.catalogRows()
	added := 0
	for _, t := range rows {
		if _, ok := m.stateOfKey(t.Key); ok {
			added++
		}
	}
	source := "在线目录"
	if m.cat.source == "bundled" {
		source = "随程序内置的一份"
	}

	var b strings.Builder
	b.WriteString(m.withLogo(
		styles.Title.Render("工具目录")+styles.Dim.Render("  线上维护，挑着装"),
		styles.Dim.Render(fmt.Sprintf("%d 个工具 · 已加入 %d 个 · %s", len(rows), added, source)),
		styles.Dim.Render("enter 安装/加入 · a 按仓库添加 · r 刷新目录"),
	))
	b.WriteString("\n")

	if m.cat.loading && !m.cat.loaded {
		b.WriteString("  " + m.spin.View() + "  " + styles.Dim.Render("正在读取在线目录…") + "\n\n")
		b.WriteString(m.viewHints("esc", "返回", "ctrl+c", "退出"))
		return b.String()
	}
	if m.cat.err != "" && len(rows) > 0 {
		b.WriteString("  " + styles.Warn.Render(theme.Truncate(m.cat.err, max(w-2, 8))) + "\n")
	}
	if m.cat.skipped > 0 {
		b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("目录里有 %d 条读不懂，已跳过", m.cat.skipped)) + "\n")
	}
	if len(rows) == 0 {
		b.WriteString("  " + styles.Warn.Render(theme.Truncate("目录读不到："+m.cat.err, max(w-2, 8))) + "\n\n")
		b.WriteString(m.viewHints("a", "按仓库添加", "r", "重试", "esc", "返回"))
		return b.String()
	}
	b.WriteString("\n")

	keyW, statusW := lipgloss.Width("KEY"), lipgloss.Width("状态")
	for _, t := range rows {
		keyW = max(keyW, lipgloss.Width(t.Key))
		status, _ := m.catalogStatus(t)
		statusW = max(statusW, lipgloss.Width(status))
	}
	keyW = min(keyW, 20)
	statusW = min(statusW, max(w/3, 8))
	descW := max(w-2-2-keyW-2-statusW-2, 10)

	// 目录以后会越来越长，只画放得下的那几行，光标走到哪就跟到哪
	perPage := max(m.height-14, 5)
	start := 0
	if m.cat.cursor >= perPage {
		start = m.cat.cursor - perPage + 1
	}
	end := min(len(rows), start+perPage)
	if start > 0 {
		b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↑ 上面还有 %d 个", start)) + "\n")
	}

	for i := start; i < end; i++ {
		t := rows[i]
		status, kind := m.catalogStatus(t)
		marker := "  "
		descStyle := styles.Dim
		if i == m.cat.cursor {
			marker = styles.Accent.Render("▌ ")
			descStyle = lipgloss.NewStyle()
		}
		b.WriteString("  " + marker +
			styles.Key.Render(theme.Pad(t.Key, keyW)) + "  " +
			descStyle.Render(theme.Truncate(t.Desc, descW)) + "  " +
			kindStyle(kind).Render(theme.Pad(theme.Truncate(status, statusW), statusW)) + "\n")
		if i == m.cat.cursor {
			detail := t.Repo
			if host := t.releaseHost(); host != "github" {
				detail = host + " · " + detail
			}
			if p := strings.Join(t.Platforms, ", "); p != "" {
				detail += "  ·  " + p
			}
			if t.Custom {
				detail += "  ·  本机添加"
			}
			b.WriteString("      " + styles.Dim.Render(theme.Truncate(detail, max(w-6, 10))) + "\n")
		}
	}

	if end < len(rows) {
		b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↓ 下面还有 %d 个", len(rows)-end)) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(m.viewHints("↑↓", "选择", "enter", "安装/加入", "a", "按仓库添加", "r", "刷新目录", "esc", "返回"))
	return b.String()
}

// viewAdd 是新增工具页：填一个仓库就够，key 和说明可以留空。
// 资产名得是 <key>_<os>_<arch>，不然推不出该下哪个平台的包
func (m tuiModel) viewAdd() string {
	w := m.contentWidth()
	var b strings.Builder
	b.WriteString(m.withLogo(
		styles.Title.Render("新增工具")+styles.Dim.Render("  加一个让 hmck 管的"),
		styles.Dim.Render("填 GitHub 仓库就能装：owner/name 或直接贴链接"),
		styles.Dim.Render("key 不填就按仓库名取，资产名写成 <key>_<os>_<arch>"),
	))
	b.WriteString("\n")

	fields := []struct {
		label string
		hint  string
		value string
	}{
		{"仓库", "owner/name，也可以直接贴 GitHub 链接", m.add.repo},
		{"key", "不填就按仓库名取", m.add.key},
		{"说明", "列表里那句一句话说明，可以留空", m.add.desc},
	}
	for i, f := range fields {
		active := i == m.add.field
		labelStyle := styles.Dim
		if active {
			labelStyle = styles.Accent
		}
		label := "  " + labelStyle.Render(theme.Pad(f.label, 4)) + "  "
		v := theme.Truncate(f.value, max(w-12, 8))
		switch {
		case active:
			b.WriteString(label + styles.Accent.Render("> ") + v + styles.Accent.Render("█"))
		case v == "":
			b.WriteString(label + styles.Dim.Render(theme.Truncate(f.hint, max(w-12, 8))))
		default:
			b.WriteString(label + v)
		}
		b.WriteString("\n")
	}
	if m.add.err != "" {
		b.WriteString("\n  " + styles.Bad.Render(theme.Truncate(m.add.err, max(w-2, 8))) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(m.viewHints("tab", "换一格", "enter", "添加并安装", "esc", "取消", "ctrl+c", "退出"))
	return b.String()
}
