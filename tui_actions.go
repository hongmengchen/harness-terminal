package main

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// refresh 原地重扫：先保留当前列表，版本和最新版再一点点补
func (m tuiModel) refresh() (tea.Model, tea.Cmd) {
	m.scanGen++
	m.localReady = false
	m.checkedAt = time.Time{}
	m.chkGen++ // 丢掉上一轮还没回来的结果
	m.pending = map[string]bool{}
	cmds := []tea.Cmd{m.spin.Tick, localInspectCmd(m.toolList(), m.scanGen)}
	if c := m.prefetchChangelogs(); c != nil {
		cmds = append(cmds, c) // 更新日志也一起重抓
	}
	return m, tea.Batch(cmds...)
}

// startLatestCheck 把本地已就绪的工具并发问一遍 GitHub
func (m tuiModel) startLatestCheck() (tea.Model, tea.Cmd) {
	var targets []tool
	m.chkGen++
	m.pending = map[string]bool{}
	for _, st := range m.states {
		if st.Plugin.label() != "" || st.CheckErr != "" {
			continue // 平台不支持，没什么可查的
		}
		targets = append(targets, st.Tool)
		m.pending[st.Tool.Key] = true
	}
	if len(targets) == 0 {
		m.checkedAt = time.Now()
		return m, nil
	}

	m.chkCh = make(chan tea.Msg, len(targets))
	ch, gen := m.chkCh, m.chkGen
	return m, tea.Batch(latestCheckCmd(targets, ch, gen), waitLatest(ch, gen))
}

func (m tuiModel) animating() bool {
	if m.state == working {
		return true
	}
	if m.state == notes {
		return m.note.loading
	}
	if m.state == infoPage {
		return !m.localReady || len(m.pending) > 0 // 信息页上「读取中」的圈也得转
	}
	if m.state == catalog {
		return m.cat.loading
	}
	if m.state == syncPage {
		return m.sync.busy
	}
	return m.state == list && (!m.localReady || len(m.pending) > 0)
}

// startCatalog 去读一遍线上目录。读不到会退回程序自带的那份，页面上注明
func (m tuiModel) startCatalog() (tea.Model, tea.Cmd) {
	m.cat.loading = true
	m.cat.err = ""
	m.catGen++
	return m, tea.Batch(m.spin.Tick, catalogFetchCmd(m.catGen))
}

// catalogRows 是目录页上看到的全部工具：线上目录那份在前，
// 本机自己 hmck add 的不在目录里的补在后面，别让人找不到自己加过的
func (m tuiModel) catalogRows() []tool {
	rows := append([]tool(nil), m.cat.rows...)
	seen := make(map[string]bool, len(rows))
	for _, t := range rows {
		seen[strings.ToLower(t.Key)] = true
	}
	for _, st := range m.states {
		if !seen[strings.ToLower(st.Tool.Key)] {
			rows = append(rows, st.Tool)
		}
	}
	return rows
}

func (m tuiModel) stateOfKey(key string) (toolState, bool) {
	for _, st := range m.states {
		if strings.EqualFold(st.Tool.Key, key) {
			return st, true
		}
	}
	return toolState{}, false
}

// catalogInstall 是目录页上的 enter：已经加入的直接装/升级，
// 还没加入的先写进本机配置再装；本平台没包的提前说清楚，不白下一趟
func (m tuiModel) catalogInstall() (tea.Model, tea.Cmd) {
	rows := m.catalogRows()
	if len(rows) == 0 {
		return m, nil
	}
	if m.cat.cursor >= len(rows) {
		m.cat.cursor = len(rows) - 1
	}
	t := rows[m.cat.cursor]
	if !platformSupported(t) {
		m.state = result
		m.resultLines = []resultLine{{
			text: t.Key + " 没有 " + runtime.GOOS + "/" + runtime.GOARCH + " 的发布",
			ok:   false,
		}}
		return m, nil
	}
	if st, ok := m.stateOfKey(t.Key); ok {
		if !m.localReady {
			m.cat.err = "本机还在检查，稍等一下再按 enter"
			return m, nil
		}
		return m.startInstall(st)
	}
	m.state = working
	m.workText = "正在加入 " + t.Key + "…"
	return m, tea.Batch(m.spin.Tick, catalogAddCmd(t))
}

// catalogStatus 说清目录里这一行现在什么情况：装在哪、能不能升、还是没加进来
func (m tuiModel) catalogStatus(t tool) (string, string) {
	if !platformSupported(t) {
		return "本平台没有", "missing"
	}
	st, ok := m.stateOfKey(t.Key)
	if !ok {
		return "未添加", "missing"
	}
	if !m.localReady {
		return "检查中…", "warn"
	}
	if label := st.Plugin.label(); label != "" {
		return label, "warn"
	}
	if st.Behind() {
		return st.Installed + " → " + st.Latest, "warn"
	}
	if st.Missing() && len(st.Foreign) > 0 {
		if st.ForeignVer != "" {
			return "PATH 上 " + st.ForeignVer, "warn"
		}
		return "PATH 上已有一份", "warn"
	}
	if st.Missing() {
		return "未安装", "missing"
	}
	if st.CheckErr != "" {
		return st.Installed + "（没查到新版）", "warn"
	}
	return st.Installed, "ok"
}

// submitAdd 收起新增表单：和 `hmck add <repo>` 走同一条路——先落进本机配置，
// 再去读发布信息补平台，读到了就直接接着装
func (m tuiModel) submitAdd() (tea.Model, tea.Cmd) {
	a := &m.add
	a.err = ""
	repo, err := parseRepo(a.repo)
	if err != nil {
		a.err = err.Error()
		a.field = 0
		return m, nil
	}
	t := tool{Repo: repo, Desc: a.desc, Custom: true}
	t.Key = strings.TrimSpace(a.key)
	if t.Key == "" {
		t.Key = defaultKeyForRepo(repo)
	}
	if isBuiltin(t.Key) {
		a.err = t.Key + " 是内置工具，换个 key 再加"
		a.field = 1
		return m, nil
	}
	for _, st := range m.states {
		if strings.EqualFold(st.Tool.Key, t.Key) {
			a.err = t.Key + " 已经在列表里了"
			a.field = 1
			return m, nil
		}
	}
	if err := normalizeCustom(&t); err != nil {
		a.err = err.Error()
		return m, nil
	}
	t.Custom = true
	m.state = working
	m.workText = "正在读取 " + repo + " 的发布信息…"
	return m, tea.Batch(m.spin.Tick, addToolCmd(t))
}

func (m tuiModel) startInstall(st toolState) (tea.Model, tea.Cmd) {
	if err := allowPlugin(st.Tool, true); err != nil {
		m.state = result
		m.resultLines = []resultLine{{text: err.Error()}}
		return m, nil
	}
	if st.Installed != "" && st.Latest != "" && !isNewer(st.Latest, st.Installed) {
		m.state = result
		m.resultLines = []resultLine{{text: st.Tool.Key + " " + st.Installed + " 已是最新", ok: true}}
		return m, nil
	}
	m.state = working
	if st.Installed == "" {
		m.workText = "正在下载并安装 " + st.Tool.Key + "…"
	} else {
		m.workText = "正在下载并替换 " + st.Tool.Key + "…"
	}
	m.resetProgress()
	ch, gen := m.newProgressCh()
	return m, tea.Batch(m.spin.Tick, installCmd(st, ch, gen), waitUpd(ch, gen))
}

// newProgressCh 开一条新的进度通道。新开一条而不是复用旧的：
// 上一次没读完的残留消息不带着旧的 gen 进来，界面上就不会突然跳一下
func (m *tuiModel) newProgressCh() (chan tea.Msg, int) {
	m.updGen++
	m.updCh = make(chan tea.Msg, 16)
	return m.updCh, m.updGen
}

// resetProgress 清掉上一个操作的进度，换工具时进度条从 0 开始画
func (m *tuiModel) resetProgress() {
	m.progIndex, m.progTotal = 0, 0
	m.progDone, m.progBytes = 0, 0
}

// upgradeOne 是 u 键。hmck 只查看 PATH 上已有的那份的工具（brew 的 glab），
// 按下升级也只说清楚「用的是哪份」，不再往 hmck 目录里另装一份——
// 多出来的副本会排在 PATH 前面，把用户和 agent 一直在用的那份顶掉
func (m tuiModel) upgradeOne(st toolState) (tea.Model, tea.Cmd) {
	if st.Tool.OwnDir && st.Installed == "" && len(st.Foreign) > 0 {
		ver := st.ForeignVer
		if ver != "" {
			ver = "（v" + ver + "）"
		}
		m.state = result
		m.resultLines = []resultLine{
			{text: st.Tool.Key + " 用的是 PATH 上 " + shortenHome(st.Foreign[0]) + ver, ok: true},
			{text: "这一份归 brew / 系统管，hmck 只查看和启动它，不会另装一份", ok: true},
			{text: "要换版本用它自己的包管理器；确实要 hmck 的副本才用 hmck install " + st.Tool.Key, ok: true},
		}
		return m, nil
	}
	return m.startInstall(st)
}

// startUpgradeAll 一键更新：把所有 Behind 的工具按顺序更新一遍
func (m tuiModel) startUpgradeAll() (tea.Model, tea.Cmd) {
	var targets []toolState
	for _, st := range m.states {
		if st.Behind() {
			targets = append(targets, st)
		}
	}
	if len(targets) == 0 {
		m.state = result
		m.resultLines = []resultLine{{text: "所有工具都已是最新", ok: true}}
		return m, nil
	}

	m.state = working
	m.resetProgress()
	m.batchAction = "更新"
	m.workText = fmt.Sprintf("正在更新 %d 个工具…", len(targets))
	ch, gen := m.newProgressCh()
	return m, tea.Batch(m.spin.Tick, upgradeAllCmd(targets, ch, gen), waitUpd(ch, gen))
}

// afterInspect 检查完按开关决定：直接装，或先把新版下载到缓存
func (m tuiModel) afterInspect() (tea.Model, tea.Cmd) {
	if m.cfg.AutoInstall && m.hasBehind() {
		return m.startUpgradeAll()
	}
	if m.cfg.AutoDownload && m.hasBehind() {
		return m.startAutoDownload()
	}
	return m, nil
}

// startAutoDownload 把可更新工具的新版下载到缓存，不替换
func (m tuiModel) startAutoDownload() (tea.Model, tea.Cmd) {
	var targets []toolState
	for _, st := range m.states {
		if !st.Behind() {
			continue
		}
		if ver, ok := m.staged[st.Tool.Key]; ok && ver == st.Latest {
			continue // 这个版本已经下好了
		}
		targets = append(targets, st)
	}
	if len(targets) == 0 {
		return m, nil
	}

	m.state = working
	m.resetProgress()
	m.batchAction = "预下载"
	m.workText = fmt.Sprintf("正在下载 %d 个工具的新版…", len(targets))
	ch, gen := m.newProgressCh()
	return m, tea.Batch(m.spin.Tick, downloadAllCmd(targets, ch, gen), waitUpd(ch, gen))
}

// ---------- 更新日志 ----------

func (m tuiModel) startNotes() (tea.Model, tea.Cmd) {
	return m.startNotesFor(m.states[m.cursor].Tool)
}

// startNotesFor 打开指定工具的更新日志；从列表和信息页都能进来
func (m tuiModel) startNotesFor(t tool) (tea.Model, tea.Cmd) {
	st := m.stateOf(t.Key)
	m.state = notes
	m.note = notesView{tool: t, current: st.Installed, latest: st.Latest}
	if c, ok := m.chg[t.Key]; ok && len(c.entries) > 0 {
		m.note.entries = c.entries
		return m, nil
	}
	return m.loadNotes()
}

// startInfo 打开信息页：装在哪、是不是最新、登录成了谁
func (m tuiModel) startInfo() (tea.Model, tea.Cmd) {
	m.state = infoPage
	m.info = infoView{tool: m.states[m.cursor].Tool}
	return m, nil
}

func (m tuiModel) setPlugin(st toolState, action string) (tea.Model, tea.Cmd) {
	p, err := changePolicy(st.Tool, action, st.Installed)
	if err != nil {
		m.state = result
		m.resultLines = []resultLine{{text: err.Error()}}
		return m, nil
	}
	if p.Disabled && m.pane != nil && m.pane.tool.Key == st.Tool.Key {
		m.closePane()
	}
	m.states[m.cursor].Plugin = p
	return m.refresh()
}

// enterSelected 是 enter 这一下的全部去向，和 enterHint 一一对应：
// 自己的 TUI 才「打开」，官方 CLI 开信息页（无参跑一下只会打印帮助再弹回来，
// 看着像没反应），本机什么都没有的才装
func (m tuiModel) enterSelected() (tea.Model, tea.Cmd) {
	st := m.states[m.cursor]
	if st.Plugin.Disabled {
		return m.setPlugin(st, "enable")
	}
	// Same tool: keep its process, working state and terminal buffers.
	// A fresh Enter still hands the real terminal to the executable.
	if m.pane != nil && !m.pane.exited && m.pane.tool.Key == st.Tool.Key {
		m.pane.focused, m.pane.full = true, true
		return m, nil
	}
	m.closePane()
	switch {
	case st.Tool.Self:
		// 选到自己时不启动自己，只走升级/已是最新
		return m.startInstall(st)
	case st.Tool.TUI:
		if bin := toolCopy(st); bin != "" {
			return m, launchCmd(st.Tool, bin)
		}
		return m.startInstall(st)
	case st.Missing() && len(st.Foreign) == 0:
		return m.startInstall(st)
	case toolKind(st.Tool) == kindOfficial:
		return m.startInfo()
	default:
		// 本机上有哪份就启动哪份：hmck 装的那份优先，其次才是 PATH 上
		// 别人装的（brew 的 glab）。启动永远不会顺手装一份新的
		if bin := toolCopy(st); bin != "" {
			return m, launchCmd(st.Tool, bin)
		}
		return m.startInstall(st)
	}
}

// startUninstall 按 d 之后先进确认页：删哪一份、留哪一份，看完把工具名敲一遍才动手。
// hmck 目录里没有这个工具就直接说清楚，不开一个空确认页
func (m tuiModel) startUninstall(st toolState) (tea.Model, tea.Cmd) {
	if managedCopy(st.Tool) == "" {
		m.state = result
		m.resultLines = []resultLine{{text: "hmck 目录里没有 " + st.Tool.Key + "，没什么可卸载的", ok: false}}
		for _, p := range st.Foreign {
			m.resultLines = append(m.resultLines,
				resultLine{text: "  PATH 上的 " + shortenHome(p) + "（不是 hmck 装的，不归 hmck 删）", ok: true})
		}
		return m, nil
	}
	m.state = confirmUninstall
	m.confirm = uninstallView{tool: st}
	return m, nil
}

// stateOf 按 key 找当前状态；找不到就返回一个只有工具信息的空壳
func (m tuiModel) stateOf(key string) toolState {
	for _, st := range m.states {
		if st.Tool.Key == key {
			return st
		}
	}
	if m.info.tool.Key == key {
		return toolState{Tool: m.info.tool}
	}
	return toolState{}
}

func (m tuiModel) loadNotes() (tea.Model, tea.Cmd) {
	m.note.loading = true
	m.note.err = ""
	m.note.scroll = 0
	m.note.gen++
	return m, tea.Batch(m.spin.Tick, changelogCmd(m.note.tool, changelogVersionLimit, m.note.gen, false))
}

func (m tuiModel) reloadNotes() (tea.Model, tea.Cmd) {
	delete(m.chg, m.note.tool.Key)
	return m.loadNotes()
}

func (m tuiModel) hasBehind() bool {
	for _, st := range m.states {
		if st.Behind() {
			return true
		}
	}
	return false
}

func (m *tuiModel) saveCfg() {
	if _, err := saveConfig(m.cfg); err != nil {
		m.cfgErr = err.Error()
		return
	}
	m.cfgErr = ""
	// 开关也是同步内容：保存后顺手推一下（没开同步时什么都不做）
	autoSyncAsync()
}

func (m *tuiModel) clampCursor() {
	if m.cursor >= len(m.states) {
		m.cursor = len(m.states) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// ---------- 渲染 ----------
