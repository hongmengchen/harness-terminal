package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

func (m tuiModel) viewSyncPreview() string {
	w := m.contentWidth()
	lines := syncPreviewLines(m.sync.preview)
	budget := m.syncPreviewHeight()
	start := clampInt(m.sync.previewScroll, 0, max(len(lines)-budget, 0))
	end := min(start+budget, len(lines))

	var b strings.Builder
	b.WriteString(styles.Title.Render("同步变更预览") + "\n")
	summaryStyle := styles.Good
	if strings.Contains(m.sync.msg, "冲突") {
		summaryStyle = styles.Warn
	}
	b.WriteString("  " + summaryStyle.Render(theme.Truncate(m.sync.msg, max(w-2, 8))) + "\n")
	b.WriteString("  " + styles.Dim.Render("+ 远端新增 · - 本机将被替换；凭据文件内容会隐藏") + "\n\n")
	for _, line := range lines[start:end] {
		style := styles.Dim
		switch {
		case strings.HasPrefix(line, "    + "):
			style = styles.Good
		case strings.HasPrefix(line, "    - "):
			style = styles.Warn
		}
		b.WriteString(theme.Truncate(style.Render(line), w-2) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(m.viewHints("↑↓", "滚动", "pgup/pgdn", "翻页", "home/end", "跳转", "esc", "返回", "ctrl+c", "退出"))
	return b.String()
}

func (m tuiModel) viewSyncTools() string {
	w := m.contentWidth()
	tools, err := syncableTools()
	st, stErr := loadSyncState()
	if err == nil {
		err = stErr
	}

	var b strings.Builder
	b.WriteString(m.withLogo(
		styles.Title.Render("逐工具同步设置"),
		styles.Dim.Render("仅保存在本机，不会同步到其他设备"),
		styles.Dim.Render("关闭后本机跳过推送和拉取；远端数据保留"),
	))
	b.WriteString("\n")
	if err != nil {
		b.WriteString("  " + styles.Bad.Render(theme.Truncate("读取设置失败: "+err.Error(), max(w-2, 10))) + "\n")
	} else if len(tools) == 0 {
		b.WriteString("  " + styles.Dim.Render("当前没有声明同步路径的工具") + "\n")
	} else {
		m.sync.toolCursor = clampInt(m.sync.toolCursor, 0, len(tools)-1)
		start := clampInt(m.sync.toolScroll, 0, max(len(tools)-1, 0))
		visible := m.syncToolsVisibleRows()
		if m.sync.toolCursor < start {
			start = m.sync.toolCursor
		}
		if m.sync.toolCursor >= start+visible {
			start = m.sync.toolCursor - visible + 1
		}
		end := min(start+visible, len(tools))
		nameW := 0
		for _, t := range tools {
			nameW = max(nameW, lipgloss.Width(t.Key))
		}
		nameW = min(nameW, max(w/4, 10))
		if start > 0 {
			b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↑ 上面还有 %d 个", start)) + "\n")
		}
		for i := start; i < end; i++ {
			t := tools[i]
			marker, nameStyle := "  ", styles.Dim
			if i == m.sync.toolCursor {
				marker, nameStyle = styles.Accent.Render("▌ "), styles.Accent
			}
			state := styles.Good.Render("[开]")
			if !syncToolEnabled(st, t.Key) {
				state = styles.Dim.Render("[关]")
			}
			descW := max(w-2-nameW-12, 8)
			b.WriteString("  " + marker + nameStyle.Render(theme.Pad(theme.Truncate(t.Key, nameW), nameW)) +
				"  " + styles.Dim.Render(theme.Truncate(t.Desc, descW)) + "  " + state + "\n")
		}
		if end < len(tools) {
			b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↓ 下面还有 %d 个", len(tools)-end)) + "\n")
		}
	}
	if m.sync.msg != "" {
		b.WriteString("\n  " + styles.Good.Render(theme.Truncate(m.sync.msg, max(w-2, 10))) + "\n")
	}
	if m.sync.err != "" {
		b.WriteString("\n  " + styles.Bad.Render(theme.Truncate(m.sync.err, max(w-2, 10))) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(m.viewHints("↑↓", "选择", "enter", "切换开关", "esc", "返回菜单", "ctrl+c", "退出"))
	return b.String()
}

// viewSync 是多端同步页：上面是本机状态，下面是能做的事。
// 密码在页面里掩码输入，只用于这一次 push/pull，不落到任何文件里。
func (m tuiModel) viewSync() string {
	if m.sync.mode == syncDiff {
		return m.viewSyncPreview()
	}
	if m.sync.mode == syncToolsMode {
		return m.viewSyncTools()
	}
	w := m.contentWidth()
	st, stErr := loadSyncState()
	items := m.syncItems()
	if m.sync.cursor >= len(items) {
		m.sync.cursor = max(len(items)-1, 0)
	}

	var b strings.Builder
	b.WriteString(m.withLogo(
		styles.Title.Render("多端同步")+styles.Dim.Render("  GitHub 私有仓库，加密存放"),
		styles.Dim.Render(theme.Truncate(m.syncHeadline(st, stErr), w-2)),
		styles.Dim.Render("密码只在输入时用一次，不上传、不落盘明文"),
	))
	b.WriteString("\n")

	repo := st.Repo
	if repo == "" {
		repo = "(还没连；首次推送时自动建成 <用户名>/" + syncRepoName + ")"
	}
	keyLine := "没记住（推送/拉取时在页面里输）"
	if st.Key != "" {
		keyLine = "已记住（本机 sync.json，0600）"
	}
	type field struct{ k, v string }
	fields := []field{
		{"GitHub", m.ghFieldLine()},
		{"仓库", repo},
		{"密钥", keyLine},
	}
	fileCountAdded := false
	if names, err := syncNames(st); err == nil {
		fields = append(fields, field{"文件", fmt.Sprintf("%d 个（含各工具自带的配置）", len(names))})
		fileCountAdded = true
	}
	if len(st.ExtraPaths) > 0 {
		fields = append(fields, field{"额外", strings.Join(st.ExtraPaths, "、")})
	}
	if st.LastPush != "" {
		fields = append(fields, field{"上次推送", st.LastPush})
	}
	if st.LastPull != "" {
		fields = append(fields, field{"上次拉取", st.LastPull})
	}
	if len(st.Devices) > 0 && m.height > 0 && fileCountAdded {
		// 矮屏先给设备名单留一行；菜单增加项目时，文件数可以暂时收起。
		spaceWithFileCount := m.height - 2 - (logoRowsN + 1 + len(fields)) - (1 + len(items) + 4 + 1 + 1)
		if spaceWithFileCount < 1 {
			fields = fields[:len(fields)-1]
		}
	}
	keyW := 4
	for _, f := range fields {
		keyW = max(keyW, lipgloss.Width(f.k))
	}
	for _, f := range fields {
		b.WriteString("  " + styles.Dim.Render(theme.Pad(f.k, keyW)) + "  " +
			theme.Truncate(f.v, max(w-keyW-4, 10)) + "\n")
	}
	if st.LastError != "" {
		b.WriteString("  " + styles.Warn.Render(theme.Truncate("上次失败 "+st.LastError, max(w-2, 10))) + "\n")
	}
	if len(st.Devices) > 0 {
		// 菜单、结果行、提示还要占地方：剩下的行给设备，页面矮就压成一行
		used := strings.Count(b.String(), "\n")
		space := 8
		if m.height > 0 {
			space = m.height - 2 - used - (1 + len(items) + 4 + 1 + 1)
		}
		b.WriteString(m.syncDeviceField(st, keyW, w, space))
	}
	b.WriteString("\n")

	labelW := 0
	for _, it := range items {
		labelW = max(labelW, lipgloss.Width(it.label))
	}
	labelW = min(labelW, max(w/2, 10))
	descW := max(w-2-2-labelW-2, 10)
	for i, it := range items {
		marker, labelStyle := "  ", styles.Dim
		if i == m.sync.cursor {
			marker, labelStyle = styles.Accent.Render("▌ "), styles.Accent
		}
		b.WriteString("  " + marker +
			labelStyle.Render(theme.Pad(theme.Truncate(it.label, labelW), labelW)) + "  " +
			styles.Dim.Render(theme.Truncate(it.desc, descW)) + "\n")
	}

	switch {
	case m.sync.busy:
		busy := "正在和 GitHub 同步…"
		if m.sync.ghRetry != "" {
			busy = "正在检查 GitHub CLI…"
		}
		b.WriteString("\n  " + m.spin.View() + "  " + styles.Dim.Render(busy) + "\n")
	case m.sync.mode == syncPass:
		b.WriteString("\n")
		prompt := "同步密码"
		if m.sync.confirm && m.sync.passFirst != "" {
			prompt = "再输入一次"
		}
		masked := strings.Repeat("•", len([]rune(m.sync.pass)))
		b.WriteString("  " + styles.Accent.Render(prompt) + "  " + styles.Accent.Render("> "))
		if masked == "" {
			b.WriteString(styles.Dim.Render("输入时不显示"))
		} else {
			b.WriteString(theme.Truncate(masked, max(w-18, 8)))
		}
		b.WriteString(styles.Accent.Render("█") + "\n")
	case m.sync.mode == syncPath:
		b.WriteString("\n  " + styles.Accent.Render("路径") + "  " + styles.Accent.Render("> ") +
			theme.Truncate(m.sync.path, max(w-14, 8)) + styles.Accent.Render("█") + "\n")
		b.WriteString("  " + styles.Dim.Render("如 ~/.config/foo/config.yaml、home:.ssh/config、config:foo/config.yaml") + "\n")
	case m.sync.msg != "":
		b.WriteString("\n  " + styles.Good.Render(theme.Truncate(m.sync.msg, max(w-2, 10))) + "\n")
	}
	if m.sync.err != "" {
		b.WriteString("\n  " + styles.Bad.Render(theme.Truncate(m.sync.err, max(w-2, 10))) + "\n")
	}

	b.WriteString("\n")
	switch m.sync.mode {
	case syncPass:
		b.WriteString(m.viewHints("enter", "确认", "esc", "取消", "ctrl+c", "退出"))
	case syncPath:
		b.WriteString(m.viewHints("enter", "加入同步", "esc", "取消", "ctrl+c", "退出"))
	default:
		hints := []string{"↑↓", "选择", "enter", "执行"}
		if m.sync.ghChecked && (!m.sync.ghFound || !m.sync.ghLogin) {
			hints = append(hints, "r", "重新检测")
		}
		hints = append(hints, "esc", "返回", "ctrl+c", "退出")
		b.WriteString(m.viewHints(hints...))
	}
	return b.String()
}

// syncDeviceField 是同步页上的「设备」块：一台一行，页面不够高时压成一行。
// 数据来自本机 sync.json 的缓存，push/pull/刷新设备列表时更新。
func (m tuiModel) syncDeviceField(st syncState, keyW, w, space int) string {
	if len(st.Devices) == 0 || space < 1 {
		return ""
	}
	list := sortSyncDevicesByActivity(st.Devices)
	names := make([]string, len(list))
	for i, d := range list {
		names[i] = deviceDisplayName(d)
		if d.ID != "" && d.ID == st.DeviceID {
			names[i] += "（这台）"
		}
	}
	head := "  " + styles.Dim.Render(theme.Pad("设备", keyW)) + "  "
	if space < 3 {
		return head + styles.Dim.Render(theme.Truncate(
			fmt.Sprintf("%d 台：%s", len(list), strings.Join(names, "、")), max(w-keyW-4, 10))) + "\n"
	}
	pad := "  " + strings.Repeat(" ", keyW) + "  "
	body := space - 1 // 去掉标题那行
	if len(list) > body {
		body-- // 留一行给「还有 N 台」
	}
	show := min(len(list), min(body, 4))

	var b strings.Builder
	b.WriteString(head + styles.Dim.Render(fmt.Sprintf("%d 台", len(list))) + "\n")
	for i := 0; i < show; i++ {
		line := fmt.Sprintf("· %s · %s", names[i], deviceBadge(list[i]))
		b.WriteString(pad + styles.Dim.Render(theme.Truncate(line, max(w-keyW-4, 10))) + "\n")
	}
	if more := len(list) - show; more > 0 {
		b.WriteString(pad + styles.Dim.Render(fmt.Sprintf("还有 %d 台", more)) + "\n")
	}
	return b.String()
}

// ghFieldLine 是同步页上 GitHub CLI 那行：检测中 / 没装 / 没登录 / 已登录
func (m tuiModel) ghFieldLine() string {
	ver := strings.TrimSpace(m.sync.ghVer)
	switch {
	case !m.sync.ghChecked:
		return "检测中…"
	case !m.sync.ghFound:
		return "没装（在下面菜单里可以直接装）"
	case !m.sync.ghLogin:
		if ver != "" {
			return "gh " + ver + " · 没登录"
		}
		return "gh 没登录"
	}
	if ver != "" {
		return "gh " + ver + " · 已登录"
	}
	return "gh 已登录"
}

// syncHeadline 是同步页最上面那一句：连没连（推送/拉取时间在下面几行里）
func (m tuiModel) syncHeadline(st syncState, err error) string {
	if err != nil {
		return "读本机同步状态失败：" + err.Error()
	}
	if !syncEnabled(st) {
		return "这台机器还没连同步"
	}
	return "已连 " + st.Repo
}

// kindStyle 把信息行的 kind 翻成颜色：ok 绿、warn 黄、missing 红，其余用普通版本色
func kindStyle(kind string) lipgloss.Style {
	switch kind {
	case "ok":
		return styles.Good
	case "warn", "behind":
		return styles.Warn
	case "missing":
		return styles.Bad
	}
	return styleVer
}
