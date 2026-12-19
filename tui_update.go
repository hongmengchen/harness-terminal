package main

import (
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	next := model.(tuiModel)
	if next.pane != nil {
		// Focus, selection and refresh can all change the wrapped footer.
		// Don't recalculate it on every frame from a busy child.
		switch msg.(type) {
		case paneOutputMsg, spinner.TickMsg:
		default:
			next.syncPaneSize()
		}
	}
	return next, cmd
}

func (m tuiModel) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

	case tea.KeyMsg:
		if m.pane != nil && m.state == list {
			if m.handlePaneKey(msg) {
				return m, nil
			}
		}
		if msg.String() == "ctrl+c" {
			m.closePane()
			return m, tea.Quit
		}
		model, cmd := m.handleKey(msg)
		tm := model.(tuiModel)
		// 去了别的页面就不再需要半屏；不给它留在后台偷偷跑
		if tm.state != list {
			tm.closePane()
		}
		return tm, cmd

	case paneOutputMsg:
		if m.pane == nil || msg.p != m.pane {
			return m, nil
		}
		return m, m.pane.wait()

	case paneExitMsg:
		if m.pane == nil || msg.p != m.pane {
			return m, nil
		}
		m.pane.exited = true
		m.pane.focused = false
		m.pane.full = false
		m.pane.err = msg.err
		if msg.err == nil && len(m.pane.tool.SyncPaths) > 0 {
			return m, autoSyncCmd()
		}
		return m, nil

	case spinner.TickMsg:
		if !m.animating() {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case localDoneMsg:
		if msg.gen != m.scanGen {
			return m, nil
		}
		m.states = msg.states
		if msg.err != nil {
			m.configErr = msg.err.Error()
		}
		m.localReady = true
		m.checkedAt = time.Time{}
		m.clampCursor()
		return m.startLatestCheck()

	case latestDoneMsg:
		if msg.gen != m.chkGen {
			return m, nil
		}
		if msg.key != "" {
			for i := range m.states {
				if m.states[i].Tool.Key != msg.key {
					continue
				}
				if msg.err != nil {
					m.states[i].CheckErr = msg.err.Error()
				} else {
					m.states[i].Latest = msg.ver
					m.states[i].CheckErr = ""
				}
			}
			delete(m.pending, msg.key)
		}
		if m.chkCh == nil {
			return m, nil
		}
		return m, waitLatest(m.chkCh, msg.gen)

	case latestClosedMsg:
		if msg.gen != m.chkGen {
			return m, nil
		}
		m.pending = map[string]bool{}
		m.checkedAt = time.Now()
		// A late background check must not replace a running plugin or
		// switch away while the user is typing into its console.
		if m.pane != nil && !m.pane.exited {
			return m, nil
		}
		return m.afterInspect()

	case skillDoneMsg:
		m.state = result
		m.resultLines = msg.lines
		if len(m.resultLines) == 0 {
			m.resultLines = []resultLine{{text: "没有需要处理的 skill", ok: true}}
		}

	case installDoneMsg:
		m.state = result
		m.resultLines = []resultLine{m.installResultLine(msg.key, msg.from, msg.version, msg.err)}
		if msg.err == nil {
			m.markUpdated(msg.key, msg.version)
		}

	case batchProgressMsg:
		if msg.gen != m.updGen || m.state != working {
			return m, nil
		}
		action := m.batchAction
		if action == "" {
			action = "更新"
		}
		m.workText = fmt.Sprintf("正在%s %d/%d：%s…", action, msg.index, msg.total, msg.key)
		// 换工具了，进度条从 0 重画
		m.progIndex, m.progTotal = msg.index, msg.total
		m.progDone, m.progBytes = 0, 0
		// 继续等下一帧，否则后面的进度消息全堵在通道里
		return m, waitUpd(m.updCh, msg.gen)

	case progMsg:
		if msg.gen != m.updGen || m.state != working {
			return m, nil
		}
		if msg.index > 0 {
			m.progIndex, m.progTotal = msg.index, msg.total
		}
		m.progDone, m.progBytes = msg.done, msg.bytes
		return m, waitUpd(m.updCh, msg.gen)

	case batchClosedMsg:
		return m, nil

	case batchDoneMsg:
		if msg.gen != m.updGen {
			return m, nil
		}
		m.state = result
		m.resultLines = nil
		for _, r := range msg.results {
			m.resultLines = append(m.resultLines, m.installResultLine(r.key, r.from, r.to, r.err))
			if r.err == nil {
				m.markUpdated(r.key, r.to)
				delete(m.staged, r.key)
			}
		}

	case downloadDoneMsg:
		if msg.gen != m.updGen {
			return m, nil
		}
		m.state = result
		m.resultLines = nil
		for _, r := range msg.results {
			if r.err != nil {
				m.resultLines = append(m.resultLines, resultLine{text: fmt.Sprintf("%s 下载失败: %v", r.key, r.err), ok: false})
				continue
			}
			m.staged[r.key] = r.ver
			m.resultLines = append(m.resultLines, resultLine{text: fmt.Sprintf("%s %s 已下载，按 U 安装", r.key, r.ver), ok: true})
		}

	case changelogMsg:
		if msg.prefetch && msg.gen != m.scanGen {
			return m, nil
		}
		errText := ""
		if msg.err != nil {
			errText = msg.err.Error()
		}
		if len(msg.entries) > 0 {
			m.chg[msg.key] = changelogState{entries: msg.entries, at: time.Now()}
		}
		if msg.prefetch {
			return m, nil
		}
		if m.state != notes || msg.key != m.note.tool.Key || msg.gen != m.note.gen {
			return m, nil // 用户已经翻了别的工具，或又按了一次 r
		}
		m.note.loading = false
		m.note.err = errText
		if msg.err == nil {
			m.note.entries = msg.entries
		}

	case catalogMsg:
		if msg.gen != m.catGen {
			return m, nil
		}
		m.cat.loading = false
		m.cat.loaded = true
		m.cat.rows = msg.res.tools
		m.cat.source = msg.res.source
		m.cat.err = msg.res.err
		m.cat.skipped = msg.res.skipped
		if n := len(m.catalogRows()); m.cat.cursor >= n {
			m.cat.cursor = max(0, n-1)
		}

	case catalogAddMsg:
		if msg.err != nil {
			m.state = catalog
			m.cat.err = msg.err.Error()
			return m, nil
		}
		st := toolState{Tool: msg.t}
		m.states = append(m.states, st)
		m.cursor = len(m.states) - 1
		m.cat.err = ""
		autoSyncAsync()
		// 挑中就是为了装：写进配置后直接开始下载
		return m.startInstall(st)

	case addToolMsg:
		if msg.err != nil {
			// 没写进配置：回到表单，把填过的留着，改一下再来
			m.state = addTool
			m.add.err = msg.err.Error()
			return m, nil
		}
		st := toolState{Tool: msg.t}
		m.states = append(m.states, st)
		m.cursor = len(m.states) - 1
		m.add = addView{}
		autoSyncAsync()
		// 加进来就是为了用：接着装，不用再按一次 enter
		return m.startInstall(st)

	case uninstallDoneMsg:
		m.state = result
		m.resultLines = msg.res.lines()
		m.confirm = uninstallView{}
		if msg.res.Err == "" {
			m.forgetTool(msg.res.Tool.Key)
			delete(m.staged, msg.res.Tool.Key)
			// 把自己删了：这个进程还在跑，但没有下次了，结果看完就退出
			m.exitOnResult = msg.res.Tool.Self
		}

	case execDoneMsg:
		if msg.err != nil {
			m.state = result
			m.resultLines = []resultLine{{text: "工具退出时出错: " + msg.err.Error(), ok: false}}
			return m, nil
		}
		m.state = list
		return m, autoSyncCmd()

	case syncDoneMsg:
		switch {
		case msg.err != nil:
			m.syncLine = "同步失败：" + msg.err.Error()
		case msg.msg != "":
			m.syncLine = "同步 " + msg.msg
		}

	case syncActionMsg:
		m.sync.busy = false
		if msg.err != nil {
			m.sync.msg = ""
			m.sync.err = msg.err.Error()
			// 刷新设备列表失败不影响同步本身，别把错误挂到列表页的同步状态上
			if msg.action != "devices" {
				m.syncLine = "同步失败：" + msg.err.Error()
			}
		} else {
			m.sync.err = ""
			m.sync.msg = msg.msg
			m.refreshSyncLine()
			if msg.action == "preview" {
				m.sync.preview = msg.preview
				m.sync.previewScroll = 0
				m.sync.mode = syncDiff
			}
		}
		if msg.reload {
			return m, m.reloadConfigFromDisk()
		}

	case ghCheckMsg:
		m.sync.ghChecked = true
		m.sync.ghFound, m.sync.ghLogin, m.sync.ghVer = msg.found, msg.loggedIn, msg.version
		m.sync.busy = false
		retry, setupErr := m.sync.ghRetry, m.sync.setupErr
		m.sync.ghRetry, m.sync.setupErr = "", nil
		switch retry {
		case "install":
			switch {
			case msg.found && msg.loggedIn:
				m.sync.err = ""
				m.sync.msg = "gh 装好了，GitHub 也登录着，可以同步了"
			case msg.found:
				m.sync.err = ""
				m.sync.msg = "gh 装好了；下一步选「登录 GitHub CLI」"
			case setupErr != nil:
				m.sync.err = "安装没成功（" + setupErr.Error() + "）；可以再试一次，或打开下载页手动装"
			default:
				m.sync.err = "装完还没找到 gh；把安装目录加进 PATH 后重开 hmck，或按 r 重新检测"
			}
		case "login":
			if msg.loggedIn {
				m.sync.err = ""
				m.sync.msg = "GitHub 登录好了，可以推送/拉取了"
			} else if setupErr != nil {
				m.sync.err = "登录没完成（" + setupErr.Error() + "）；可以再选一次「登录 GitHub CLI」"
			} else {
				m.sync.err = "还没登录成功；可以再选一次「登录 GitHub CLI」"
			}
		}

	case ghSetupMsg:
		switch msg.how {
		case "page":
			m.sync.busy = false
		default:
			// 安装器返回非零不代表没装上，一律重新看一眼再说话
			m.sync.ghRetry, m.sync.setupErr = msg.how, msg.err
			return m, ghCheckCmd()
		}
	}
	return m, nil
}

func (m *tuiModel) installResultLine(key, from, to string, err error) resultLine {
	if err != nil {
		return resultLine{text: fmt.Sprintf("%s 升级失败: %v", key, err), ok: false}
	}
	switch {
	case to == "":
		return resultLine{text: key + " 已更新", ok: true}
	case from == "":
		return resultLine{text: fmt.Sprintf("%s 已安装 %s", key, to), ok: true}
	case isNewer(to, from):
		return resultLine{text: fmt.Sprintf("%s %s → %s 已更新", key, from, to), ok: true}
	default:
		return resultLine{text: fmt.Sprintf("%s %s 已是最新", key, to), ok: true}
	}
}

func (m *tuiModel) markUpdated(key, newVer string) {
	for i := range m.states {
		if m.states[i].Tool.Key != key {
			continue
		}
		if newVer != "" {
			m.states[i].Installed = newVer
			m.states[i].Latest = newVer
			m.states[i].UpdatedAt = time.Now()
			m.states[i].CheckErr = ""
		}
		if !m.states[i].Tool.Self {
			if p, ok := findTool(m.states[i].Tool); ok {
				m.states[i].Path = p
			}
		}
	}
}

// forgetTool 把刚卸载的工具在列表里改回「没装」。
// 不整表重扫：重扫会把 hmck 自己读回正在运行的旧版本，也会把页面顶回列表
func (m *tuiModel) forgetTool(key string) {
	for i := range m.states {
		if m.states[i].Tool.Key != key {
			continue
		}
		t := m.states[i].Tool
		latest := m.states[i].Latest
		m.states[i] = toolState{Tool: t, Latest: latest}
		if !t.Self {
			// 自己那份删了，PATH 上别人的副本可能还在，卡片上照样说清楚
			m.states[i].Foreign = foreignCopies(t, "")
		}
	}
}
