package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

func (m tuiModel) View() string {
	var body string
	switch m.state {
	case list:
		if m.pane != nil {
			if m.paneFullscreen() {
				return m.viewPaneFullscreen()
			}
			if l, ok := m.paneLayout(); ok {
				body = m.viewSplit(l)
				break
			}
		}
		body = m.viewList()
	case working:
		body = m.viewList()
	case result:
		body = m.viewResult()
	case notes:
		body = m.viewNotes()
	case infoPage:
		body = m.viewInfo()
	case confirmUninstall:
		body = m.viewConfirm()
	case addTool:
		body = m.viewAdd()
	case catalog:
		body = m.viewCatalog()
	case syncPage:
		body = m.viewSync()
	}
	return "\n" + body + "\n"
}

// withLogo 保留设置页预留的三行高度。
func (m tuiModel) withLogo(lines ...string) string {
	logo := toolLogo(tool{Key: "hmck"})
	var b strings.Builder
	for i, l := range logo {
		b.WriteString(l)
		if i < len(lines) && lines[i] != "" {
			b.WriteString("  " + lines[i])
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m tuiModel) viewList() string {
	hints := m.listHints()
	tail := "\n" + hints
	// 提示行不在列表本体里：并排半屏时要横跨整屏，这里统一接在下面
	hintLines := strings.Count(hints, "\n") + 1
	body := m.viewListBody(false, 0)
	if m.height <= 0 || strings.Count(body, "\n")+hintLines+2 <= m.height {
		return body + tail
	}
	// 终端不够高：先换成「一行一个工具」的紧凑版
	compact := m.viewListBody(true, 0)
	if strings.Count(compact, "\n")+hintLines+2 <= m.height {
		return compact + tail
	}
	// 还是放不下（工具很多）：只画光标附近那几行，标题和提示始终留在屏上。
	// 窗口行数是估的（「上面/下面还有」多占一行），算完再按实际行数收一收
	budget := max(m.height-2-m.listFixedLines(), 1)
	body = m.viewListBody(true, budget)
	if limit := m.height - 4 - hintLines; strings.Count(body, "\n") > limit && budget > 1 {
		budget = max(budget-(strings.Count(body, "\n")-limit), 1)
		body = m.viewListBody(true, budget)
	}
	return body + tail
}

// listFixedLines 是列表区以外固定要占的行：招牌 3 行、同步/错误提示、
// 列表上下各一个空行、按键提示（按键提示窄屏会折行，按实际行数算）
func (m tuiModel) listFixedLines() int {
	n := logoRowsN + 2
	if m.syncLine != "" {
		n++
	}
	if m.configErr != "" {
		n++
	}
	if m.cfgErr != "" {
		n++
	}
	n += strings.Count(m.listHints(), "\n") + 1
	return n
}

// selectedState 是光标所在那行；列表还没读出来时没有选中项
func (m tuiModel) selectedState() (toolState, bool) {
	if !m.localReady || len(m.states) == 0 || m.cursor < 0 || m.cursor >= len(m.states) {
		return toolState{}, false
	}
	return m.states[m.cursor], true
}

// enterHint 说 enter 这一下会做什么，跟着选中的行变
func enterHint(st toolState) string {
	if st.Plugin.Disabled {
		return "启用"
	}
	switch {
	case st.Tool.Self:
		return "升级"
	case st.Tool.TUI:
		if toolCopy(st) != "" {
			return "打开"
		}
		return "安装"
	case st.Missing() && len(st.Foreign) == 0:
		return "安装"
	case toolKind(st.Tool) == kindOfficial:
		// glab / kubectl / argocd 无参只会打印帮助再退出，按下去看着像没反应；
		// 它们的用处在这里是「看它现在什么样」，所以 enter 开信息页
		return "信息"
	default:
		return "启动"
	}
}

// listHints 只列选中这一行真能做的事：官方 CLI 不摆「启动」、没装的不摆「升级」、
// PATH 上别人那份不归 hmck 删就不摆「卸载」，免得按下去没反应
func (m tuiModel) listHints() string {
	if m.state == working {
		return m.viewWorking()
	}
	// 半屏开着且键盘在它那边：列表的键都发不过去，就只留怎么回来
	if m.pane != nil && m.pane.focused {
		return m.viewHints("tab", "回到列表", "F6", "全屏", "F7", "发送 Tab", "输入", "直接发给 "+m.pane.tool.Key)
	}
	pairs := []string{"↑↓", "选择"}
	st, ok := m.selectedState()
	if !ok {
		return m.viewHints(append(pairs, "n", "工具目录", "y", "同步", "r", "重新检查", "q", "退出")...)
	}
	hint := enterHint(st)
	if m.pane != nil && !m.pane.exited && m.pane.tool.Key == st.Tool.Key && !st.Plugin.Disabled {
		hint = "全屏继续"
	}
	pairs = append(pairs, "enter", hint)
	if st.Tool.PluginSince != "" {
		if st.Plugin.Disabled {
			pairs = append(pairs, "e", "启用")
		} else {
			pairs = append(pairs, "e", "停用")
		}
		if st.Plugin.Locked != "" {
			pairs = append(pairs, "l", "解锁")
		} else if !st.Plugin.Disabled && st.Installed != "" {
			pairs = append(pairs, "l", "锁定")
		}
	}
	switch {
	case m.pane != nil && m.pane.exited:
		pairs = append(pairs, "p", "收起")
	case m.pane != nil && !m.paneFits():
		pairs = append(pairs, "tab", "继续 "+m.pane.tool.Key, "p", "收起")
	case m.pane != nil:
		pairs = append(pairs, "tab", "到右侧", "p", "收起")
	case !st.Plugin.Disabled && st.Tool.TUI && toolCopy(st) != "" && m.paneFits():
		// 终端太窄、或者平台没有伪终端时，不摆这个按不动的键
		pairs = append(pairs, "p", "右侧打开")
	}
	if st.Behind() || (st.Plugin.label() == "" && st.Latest != "" && m.staged[st.Tool.Key] == st.Latest) {
		pairs = append(pairs, "u", "升级")
	}
	if m.hasBehind() {
		pairs = append(pairs, "U", "全部更新")
	}
	pairs = append(pairs, "i", "信息", "g", "更新日志")
	// 只有 hmck 自己装的那份才谈得上卸载；PATH 上别人装的归 brew / 系统管
	if managedCopy(st.Tool) != "" {
		pairs = append(pairs, "d", "卸载")
	}
	return m.viewHints(append(pairs, "n", "工具目录", "y", "同步", "s", "装 skill",
		"r", "重新检查", "q", "退出")...)
}

// listRow 是紧凑列表里的一行：分组标题或某个工具
type listRow struct {
	kind string // 非空 = 分组标题
	idx  int    // 工具下标；标题行是 -1
}

// viewListBody 画列表。compact 时一个工具一行；budget > 0 时只画窗口里那几行，
// 光标所在行和它的分组标题尽量留在窗口里。
func (m tuiModel) viewListBody(compact bool, budget int) string {
	var b strings.Builder
	w := m.contentWidth()
	cols := m.cardCols()

	behind, missing, disabled, locked := 0, 0, 0, 0
	for _, st := range m.states {
		if st.Plugin.Disabled {
			disabled++
			continue
		}
		if st.Plugin.Locked != "" {
			locked++
			continue
		}
		if st.Behind() {
			behind++
		}
		// PATH 上已经有一份的（brew 的 glab）不算「未安装」：本机明明能跑
		if st.Missing() && len(st.Foreign) == 0 {
			missing++
		}
	}
	summary := fmt.Sprintf("%d 个工具", len(m.states))
	if behind == 0 && missing == 0 && disabled == 0 && locked == 0 && !m.checkedAt.IsZero() {
		summary += " · 全部已是最新"
	} else {
		if behind > 0 {
			summary += fmt.Sprintf(" · %d 个可更新", behind)
		}
		if missing > 0 {
			summary += fmt.Sprintf(" · %d 个未安装", missing)
		}
		if disabled > 0 {
			summary += fmt.Sprintf(" · %d 个已停用", disabled)
		}
		if locked > 0 {
			summary += fmt.Sprintf(" · %d 个已锁定", locked)
		}
	}
	if !m.checkedAt.IsZero() {
		summary += " · 检查于 " + m.checkedAt.Format("15:04:05")
	}
	header := []string{
		styles.Title.Render("Harness Terminal") + styles.Dim.Render("  hmck"),
		styles.Dim.Render(summary),
		m.viewSwitches(),
	}

	// 同步状态单独占一行。
	if m.syncLine != "" {
		line := styles.Dim.Render(theme.Truncate(m.syncLine, w-2))
		if strings.HasPrefix(m.syncLine, "同步失败") {
			line = styles.Warn.Render(theme.Truncate(m.syncLine, w-2))
		}
		b.WriteString("  " + line)
		b.WriteString("\n")
	}
	if m.configErr != "" {
		b.WriteString(styles.Warn.Render("  自定义工具配置有问题: " + theme.Truncate(m.configErr, w)))
		b.WriteString("\n")
	}
	if m.cfgErr != "" {
		b.WriteString(styles.Warn.Render("  开关没保存: " + theme.Truncate(m.cfgErr, w)))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// 分栏：官方 CLI / 自己的工具 / 自己加的；标题带上这一栏有几个
	counts := map[string]int{}
	for _, st := range m.states {
		counts[toolKind(st.Tool)]++
	}
	if compact {
		m.writeCompactList(&b, cols, counts, budget)
	} else {
		lastKind := ""
		for i, st := range m.states {
			kind := toolKind(st.Tool)
			if kind != lastKind {
				if i > 0 {
					b.WriteString("\n")
				}
				b.WriteString("  " + styleGroup.Render(kindTitle(kind)) +
					styles.Dim.Render(fmt.Sprintf(" · %d 个", counts[kind])))
				b.WriteString("\n")
				lastKind = kind
			}
			b.WriteString(m.renderCard(st, i == m.cursor, cols))
			b.WriteString("\n")
			// 同一栏里工具之间用一条淡线隔开；换栏时靠标题和空行分，不再画线
			if i < len(m.states)-1 && toolKind(m.states[i+1].Tool) == kind {
				b.WriteString("  " + styleRule.Render(strings.Repeat("─", w)))
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("\n")
	spare := 0
	if !compact && m.height > 0 {
		// listFixedLines already includes sync/error lines. Count the rendered body once.
		spare = m.height - 2 - strings.Count(m.listHints(), "\n") - 1 - logoRowsN - strings.Count(b.String(), "\n")
	}
	return brandHeader(m.width, spare, header...) + b.String()
}

func (m tuiModel) writeCompactList(b *strings.Builder, cols cardCols, counts map[string]int, budget int) {
	var rows []listRow
	lastKind := ""
	for i, st := range m.states {
		kind := toolKind(st.Tool)
		if kind != lastKind {
			rows = append(rows, listRow{kind: kind, idx: -1})
			lastKind = kind
		}
		rows = append(rows, listRow{idx: i})
	}
	cur := 0
	for i, r := range rows {
		if r.idx == m.cursor {
			cur = i
			break
		}
	}

	start, end := 0, len(rows)
	topHidden, bottomHidden := 0, 0
	if budget > 0 && len(rows) > budget {
		n := budget
		start = cur - n/2
		if start < 0 {
			start = 0
		}
		if start+n > len(rows) {
			start = len(rows) - n
		}
		end = start + n
		// 光标上面那行分组标题能一起放进来就带上，免得看不到自己在哪一栏
		g := -1
		for i := cur; i >= 0; i-- {
			if rows[i].idx < 0 {
				g = i
				break
			}
		}
		if g >= 0 && g < start && cur-g+1 <= n {
			start = g
			end = start + n
			if end > len(rows) {
				end = len(rows)
				start = end - n
			}
		}
		// 提示行占掉的位置从窗口两端让出来，光标那行不会被挤掉
		if start > 0 && start < cur {
			start++
			topHidden = start
		}
		if end < len(rows) && end-1 > cur {
			end--
			bottomHidden = len(rows) - end
		}
	}
	if topHidden > 0 {
		b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↑ 上面还有 %d 行", topHidden)))
		b.WriteString("\n")
	}
	for i := start; i < end; i++ {
		r := rows[i]
		if r.idx < 0 {
			b.WriteString("  " + styleGroup.Render(kindTitle(r.kind)) +
				styles.Dim.Render(fmt.Sprintf(" · %d 个", counts[r.kind])))
			b.WriteString("\n")
			continue
		}
		b.WriteString(m.renderCompactCard(m.states[r.idx], r.idx == m.cursor, cols))
		b.WriteString("\n")
	}
	if bottomHidden > 0 {
		b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("↓ 下面还有 %d 行", bottomHidden)))
		b.WriteString("\n")
	}
}

// renderCompactCard 是紧凑版卡片：一个工具一行，不带招牌、没有分隔线。
// 终端高度不够时用它，标题、分组和按键提示就能留在同一屏里。
func (m tuiModel) renderCompactCard(st toolState, selected bool, cols cardCols) string {
	w := max(m.contentWidth()-2, 24) // 卡片自己占掉左边框和缩进 2 列

	nameStyle := styleNameOff
	if selected {
		nameStyle = styleNameOn
	}
	head := nameStyle.Render(theme.Pad(st.Tool.Key, cols.name)) + "  " +
		theme.Pad(m.versionCell(st), cols.ver)

	desc := st.Tool.Desc
	hint, hintStyle := "", styles.Dim
	switch {
	case !m.localReady:
		desc, hint = "", "  读取中…"
	case st.Plugin.Disabled && st.CheckErr == "":
		hint = "  ·  按 e 启用"
	case st.Plugin.Locked != "" && !st.Plugin.Disabled:
		if st.Installed != st.Plugin.Locked {
			hint, hintStyle = "  ·  版本不符，按 l 解锁", styles.Warn
		}
	case st.Installed == "" && st.CheckErr != "":
		hint, hintStyle = "  "+st.CheckErr, styles.Warn
	case st.Installed == "" && len(st.Foreign) > 0:
		hint = "  ·  PATH 上已有一份"
	case st.Installed == "":
		hint = "  ·  按 enter 安装"
	case st.Latest != "" && m.staged[st.Tool.Key] == st.Latest:
		hint, hintStyle = "  ·  按 u 安装", styles.Good
	case st.CheckErr != "":
		hint, hintStyle = "  ·  "+st.CheckErr, styles.Warn
	}

	p := ""
	if st.Path != "" {
		p = shortenHome(st.Path)
	}
	avail := max(w-lipgloss.Width(head)-2, 10) // 名称和版本之后留给说明和路径
	if p != "" && avail-lipgloss.Width(hint)-12 < lipgloss.Width(p) {
		p = "" // 路径不能把说明挤没
	}
	room := avail - lipgloss.Width(hint) - lipgloss.Width(p) - 2
	if room < 12 && hint != "" {
		hint, hintStyle = "", styles.Dim // 放不下提示就只留说明
		room = avail - lipgloss.Width(p) - 2
	}
	room = max(room, 4)

	line := head + "  " + stylePath.Render(theme.Truncate(desc, room))
	if hint != "" {
		line += hintStyle.Render(hint)
	}
	if p != "" {
		line += strings.Repeat(" ", max(w-lipgloss.Width(line)-lipgloss.Width(p), 2)) +
			stylePath.Render(p)
	}
	if selected {
		return styleCardOn.Render(line)
	}
	return styles.CardOff.Render(line)
}

// viewHints 和 theme.Hints 一样，但窄终端会自动折成两行，不会把最后一个键提示切掉
func (m tuiModel) viewHints(pairs ...string) string {
	const indent, sepW = 2, 5 // "  ·  "
	w := m.contentWidth()
	var lines, line []string
	lineW := indent
	for i := 0; i+1 < len(pairs); i += 2 {
		part := styles.Key.Render(pairs[i]) + styles.Dim.Render(" "+pairs[i+1])
		pw := lipgloss.Width(pairs[i]) + 1 + lipgloss.Width(pairs[i+1])
		if len(line) > 0 && lineW+sepW+pw > w {
			lines = append(lines, "  "+strings.Join(line, styles.Dim.Render("  ·  ")))
			line, lineW = nil, indent
		}
		if len(line) > 0 {
			lineW += sepW
		}
		line = append(line, part)
		lineW += pw
	}
	if len(line) > 0 {
		lines = append(lines, "  "+strings.Join(line, styles.Dim.Render("  ·  ")))
	}
	return strings.Join(lines, "\n")
}

func (m tuiModel) viewSwitches() string {
	state := func(on bool) string {
		if on {
			return styles.Good.Render("[开]")
		}
		return styles.Dim.Render("[关]")
	}
	return styles.Key.Render("a") + styles.Dim.Render(" 自动下载最新版 ") + state(m.cfg.AutoDownload) +
		"    " + styles.Key.Render("A") + styles.Dim.Render(" 自动安装最新版 ") + state(m.cfg.AutoInstall)
}

// cardCols 是所有卡片共用的列宽：名称列和版本列左对齐，后面的路径才好排
type cardCols struct {
	name int
	ver  int
}

func (m tuiModel) cardCols() cardCols {
	c := cardCols{name: 6, ver: 8}
	for _, st := range m.states {
		if n := lipgloss.Width(st.Tool.Key); n > c.name {
			c.name = n
		}
		if n := lipgloss.Width(m.versionCell(st)); n > c.ver {
			c.ver = n
		}
	}
	if c.name > 20 {
		c.name = 20
	}
	if c.ver > 24 {
		c.ver = 24
	}
	return c
}

// statusIcon 用一个符号说清状态，颜色再补一层；
// 不再写「已是最新」这类和版本号重复的话，版本号本身就能说明问题
func (m tuiModel) statusIcon(st toolState) (string, lipgloss.Style) {
	switch {
	case st.Installed == "" && st.CheckErr != "":
		return "!", styles.Bad // 这台机器上装不了
	case st.Installed == "" && len(st.Foreign) > 0:
		// 用的是 PATH 上别人装的那份（brew 的 glab）：本机明明能跑，就跟 hmck 装的
		// 一样给 ✓，版本号照常显示；「是哪一份」交给第二行说。它归 brew / 系统管，
		// hmck 不能替它升级，所以这里不拿「有新版」打扰用户
		if st.ForeignVer == "" {
			return "·", styles.Dim
		}
		return "✓", styles.Good
	case st.Installed == "":
		return "○", styles.Warn
	case st.CheckErr != "":
		return "!", styles.Warn // 版本有了，最新版没查到
	case st.Latest != "" && m.staged[st.Tool.Key] == st.Latest:
		return "↓", styles.Good // 已下载，按 u 就能装
	case st.Behind():
		return "↑", styles.Warn
	default:
		return "✓", styles.Good
	}
}

// versionCell 是版本那一格：状态图标 + 版本号（可更新时是 旧 → 新）
func (m tuiModel) versionCell(st toolState) string {
	if !m.localReady {
		value := st.Installed
		if value == "" {
			value = st.ForeignVer
		}
		if value == "" {
			value = "读取中…"
		}
		return styles.Dim.Render(m.spin.View()) + " " + styleVerOld.Render(value)
	}
	if label := st.Plugin.label(); label != "" {
		return styles.Warn.Render(label)
	}
	icon, iconStyle := m.statusIcon(st)
	verStyle := styleVer
	if m.pending[st.Tool.Key] {
		// 最新版还没回来，先转圈；已装版本照常显示
		icon, iconStyle, verStyle = m.spin.View(), styles.Dim, styleVerOld
	}
	switch {
	case st.Installed == "" && st.ForeignVer != "":
		// hmck 这边没装，但 PATH 上有一份能用的：跟已装的一样只写版本号，
		// 版本号是从那份 CLI 自己问来的（glab version / argocd version --client）
		return iconStyle.Render(icon) + " " + verStyle.Render(st.ForeignVer)
	case st.Installed == "" && len(st.Foreign) > 0:
		// 有一份，但问不出它的版本：只说清是哪一份
		return iconStyle.Render(icon) + " " + styleVerOld.Render("PATH 上的那份")
	case st.Installed == "":
		return iconStyle.Render(icon) + " " + styleVerOld.Render("未安装")
	case st.Latest == "":
		return iconStyle.Render(icon) + " " + verStyle.Render(st.Installed)
	case isNewer(st.Latest, st.Installed):
		return iconStyle.Render(icon) + " " + styleVerOld.Render(st.Installed) +
			styleVerOld.Render(" → ") + styleVerNew.Render(st.Latest)
	default:
		return iconStyle.Render(icon) + " " + verStyle.Render(st.Installed)
	}
}

// renderCard 左边是这个工具的招牌，右边三行：
// 名称 · 版本 · 上次更新时间 / 作用 · 路径 / 仓库 · 最近一版改了什么。
// 路径贴右边，版本那几列不会因为路径长短而跑位
func (m tuiModel) renderCard(st toolState, selected bool, cols cardCols) string {
	logo := toolLogo(st.Tool)
	gutter := lipgloss.Width(logo[0]) + 2
	// 卡片自己占掉左边框和缩进 2 列，招牌再占 gutter 列
	w := m.contentWidth() - 2 - gutter
	if w < 30 {
		w = 30
	}

	nameStyle := styleNameOff
	if selected {
		nameStyle = styleNameOn
	}

	head := nameStyle.Render(theme.Pad(st.Tool.Key, cols.name)) + "  " +
		theme.Pad(m.versionCell(st), cols.ver)

	// 第一行右边标出上一次版本更新时间，窄屏放不下就不显示
	if st.Installed != "" && !st.UpdatedAt.IsZero() {
		t := updatedText(st.UpdatedAt, time.Now())
		if gap := w - lipgloss.Width(head) - lipgloss.Width(t); gap >= 2 {
			head += strings.Repeat(" ", gap) + stylePath.Render(t)
		}
	}

	desc := st.Tool.Desc
	if st.Tool.Custom {
		desc = "自定义 · " + desc
	}
	tail, tailStyle, tailShort := "", styles.Dim, ""
	switch {
	case !m.localReady:
		desc, tail = "正在读取本地安装位置…", ""
	case st.Plugin.Disabled && st.CheckErr == "":
		tail = "  ·  按 e 启用"
	case st.Plugin.Locked != "" && !st.Plugin.Disabled:
		if st.Installed != st.Plugin.Locked {
			tail, tailStyle = "  ·  版本不符，按 l 解锁", styles.Warn
		}
	case st.Installed == "" && st.CheckErr != "":
		tail, tailStyle = "  "+st.CheckErr, styles.Warn
	case st.Installed == "" && len(st.Foreign) > 0:
		// PATH 上已经有一份别人的（brew 装的 glab 之类）：hmck 只查看和启动它，
		// 不接管、不另装一份
		tail, tailStyle = "  ·  PATH 上已有一份，hmck 只查看；按 enter 就用它", styles.Dim
		tailShort = "  ·  PATH 上已有一份"
	case st.Installed == "":
		tail, tailStyle = "  ·  按 enter 安装到 "+shortenHome(m.installHint()), styles.Dim
		tailShort = "  ·  按 enter 安装"
	case st.CheckErr != "":
		tail, tailStyle = "  ·  "+st.CheckErr, styles.Warn
	case st.Latest != "" && m.staged[st.Tool.Key] == st.Latest:
		tail, tailStyle = "  ·  已下载，按 u 安装", styles.Good
	}

	// 第二行：作用在左，路径贴右边。窄屏时依次舍弃：路径 → 提示 → 截短提示
	const indent = "   "
	room := func(tail, p string) int {
		return w - lipgloss.Width(indent) - lipgloss.Width(tail) - lipgloss.Width(p) - 2
	}
	p := ""
	if st.Path != "" {
		p = shortenHome(st.Path)
	}
	if p != "" && room(tail, p) < 16 {
		p = ""
	}
	if tail != "" && tailShort != "" && room(tail, p) < 24 {
		tail = tailShort // 窄屏上先把提示说短，别把说明挤没
	}
	if tail != "" && room(tail, p) < 16 {
		tail = ""
	}
	descRoom := max(room(tail, p), 8)
	line2 := indent + stylePath.Render(theme.Truncate(desc, descRoom))
	if tail != "" {
		line2 += tailStyle.Render(tail)
	}
	if p != "" {
		line2 += strings.Repeat(" ", max(w-lipgloss.Width(line2)-lipgloss.Width(p), 2)) +
			stylePath.Render(p)
	}

	// 第三行：仓库 + 登录状态（glab 这类）+ 最近一版的说明。
	// 登录状态排在日志前面：登没登录比这版改了什么更要紧
	line3 := stylePath.Render(st.Tool.Repo)
	used := lipgloss.Width(st.Tool.Repo)
	if st.Login != "" {
		if avail := w - used - 5; avail >= 12 {
			badge := theme.Truncate(st.Login, avail)
			line3 += styles.Dim.Render("  ·  ") + kindStyle(st.LoginKind).Render(badge)
			used += 5 + lipgloss.Width(badge)
		}
	}
	if c, ok := m.chg[st.Tool.Key]; ok && len(c.entries) > 0 {
		if s := c.entries[0].summary(); s != "" {
			note := "v" + c.entries[0].Version + "  " + s
			if avail := w - used - 5; avail >= 12 {
				line3 += styles.Dim.Render("  ·  " + theme.Truncate(note, avail))
			}
		}
	}

	lines := []string{head, line2, line3}
	// 招牌比文字行高：文字在招牌中间那几行，上下各留一点，看着不像是贴顶了
	top := max((len(logo)-len(lines))/2, 0)
	var b strings.Builder
	for i, l := range logo {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(l)
		if j := i - top; j >= 0 && j < len(lines) {
			b.WriteString("  ")
			b.WriteString(lines[j])
		}
	}

	body := b.String()
	if selected {
		return styleCardOn.Render(body)
	}
	return styles.CardOff.Render(body)
}

func (m tuiModel) installHint() string {
	if dir, err := installDir(); err == nil {
		return dir
	}
	return "PATH"
}
