package main

import (
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// syncItems 按本机是否已经连过同步给出菜单：没连过只留「开始」和「接上」，
// 免得第一屏就摆一堆还用不上的强制覆盖。gh 没装或没登录时，最上面先放
// 「安装 / 登录 GitHub CLI」——这两步不做，后面的推送拉取都没法开始。
func (m tuiModel) syncItems() []syncItem {
	var head []syncItem
	switch {
	case m.sync.ghChecked && !m.sync.ghFound:
		plan := ghInstaller()
		head = append(head, syncItem{"ghsetup", plan.label, plan.desc})
	case m.sync.ghChecked && m.sync.ghFound && !m.sync.ghLogin:
		head = append(head, syncItem{"ghlogin", "登录 GitHub CLI", "在页面里跑 gh auth login，浏览器里确认一下"})
	}

	st, _ := loadSyncState()
	if !syncEnabled(st) {
		return append(head,
			syncItem{"push", "开始同步（首次推送）", "在 GitHub 建私有仓库，把配置加密后推上去；要设一个同步密码"},
			syncItem{"pull", "从已有仓库拉取", "另一台设备推过之后，在这里输入同一个密码接上"},
			syncItem{"tools", "管理各工具同步", "逐个选择本机要推送和拉取的工具配置"},
		)
	}
	return append(head,
		syncItem{"push", "推送本机配置", "把本机改动加密后推上去"},
		syncItem{"pull", "拉取远端配置", "把远端较新的配置写回本机"},
		syncItem{"preview", "预览远端文件变更", "逐文件查看内容差异；不写本机，凭据内容隐藏"},
		syncItem{"devices", "刷新设备列表", "从远端解密看一眼参与同步的设备，不动文件"},
		syncItem{"tools", "管理各工具同步", "逐个选择本机要推送和拉取的工具配置"},
		syncItem{"forcepush", "强制推送（覆盖远端）", "远端有别的设备的新版本时也拿本机覆盖"},
		syncItem{"forcepull", "强制拉取（覆盖本机）", "本机有没推上去的改动也覆盖"},
		syncItem{"addpath", "添加要同步的文件", "额外同步 config:… / home:… / ~/… 下的文件"},
		syncItem{"off", "忘掉本机的仓库和密钥", "远端仓库里的数据不动"},
	)
}

// handleSyncKey 管同步页：菜单、密码输入、路径输入三种状态
func (m tuiModel) handleSyncKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.sync.busy {
		return m, nil // 正在和 GitHub 通信：等结果，ctrl+c 仍然能退出
	}
	switch m.sync.mode {
	case syncPass:
		return m.handleSyncPassKey(k)
	case syncPath:
		return m.handleSyncPathKey(k)
	case syncDiff:
		return m.handleSyncPreviewKey(k)
	case syncToolsMode:
		return m.handleSyncToolsKey(k)
	}

	items := m.syncItems()
	if m.sync.cursor >= len(items) {
		m.sync.cursor = len(items) - 1
	}
	if m.sync.cursor < 0 {
		m.sync.cursor = 0
	}
	switch k.String() {
	case "esc":
		m.state = list
		m.sync = syncView{}
	case "q":
		return m, tea.Quit
	case "r":
		// 重新看一眼 gh：手动装完、或者刚才检测失败时用
		m.sync.err, m.sync.msg = "", ""
		return m, ghCheckCmd()
	case "up", "k":
		if m.sync.cursor > 0 {
			m.sync.cursor--
		}
		m.sync.offArmed = false
	case "down", "j":
		if m.sync.cursor < len(items)-1 {
			m.sync.cursor++
		}
		m.sync.offArmed = false
	case "enter":
		return m.syncChoose(items[m.sync.cursor])
	}
	return m, nil
}

func (m tuiModel) handleSyncToolsKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	tools, err := syncableTools()
	if err != nil {
		m.sync.err = "读取可同步工具失败: " + err.Error()
		return m, nil
	}
	if len(tools) == 0 {
		m.sync.toolCursor, m.sync.toolScroll = 0, 0
	} else {
		m.sync.toolCursor = clampInt(m.sync.toolCursor, 0, len(tools)-1)
		visible := m.syncToolsVisibleRows()
		if m.sync.toolCursor < m.sync.toolScroll {
			m.sync.toolScroll = m.sync.toolCursor
		}
		if m.sync.toolCursor >= m.sync.toolScroll+visible {
			m.sync.toolScroll = m.sync.toolCursor - visible + 1
		}
	}

	switch k.String() {
	case "esc":
		m.sync.mode = syncIdle
		m.sync.err = ""
		return m, nil
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.sync.toolCursor > 0 {
			m.sync.toolCursor--
		}
	case "down", "j":
		if m.sync.toolCursor < len(tools)-1 {
			m.sync.toolCursor++
		}
	case "home":
		m.sync.toolCursor = 0
	case "end":
		m.sync.toolCursor = max(len(tools)-1, 0)
	case "enter":
		if len(tools) == 0 {
			return m, nil
		}
		st, err := loadSyncState()
		if err != nil {
			m.sync.err = "读取本机同步设置失败: " + err.Error()
			return m, nil
		}
		t := tools[m.sync.toolCursor]
		enabled := !syncToolEnabled(st, t.Key)
		setSyncToolEnabled(&st, t.Key, enabled)
		if _, err := saveSyncState(st); err != nil {
			m.sync.err = "保存本机同步设置失败: " + err.Error()
			return m, nil
		}
		m.sync.err = ""
		if enabled {
			m.sync.msg = t.Key + " 已开启本机推送和拉取"
		} else {
			m.sync.msg = t.Key + " 已关闭本机推送和拉取；远端数据保留"
		}
	}
	if len(tools) > 0 {
		visible := m.syncToolsVisibleRows()
		if m.sync.toolCursor < m.sync.toolScroll {
			m.sync.toolScroll = m.sync.toolCursor
		}
		if m.sync.toolCursor >= m.sync.toolScroll+visible {
			m.sync.toolScroll = m.sync.toolCursor - visible + 1
		}
	}
	return m, nil
}

func (m tuiModel) syncToolsVisibleRows() int {
	if m.height <= 0 {
		return 12
	}
	return max(m.height-14, 1)
}

func (m tuiModel) handleSyncPreviewKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxScroll := max(len(syncPreviewLines(m.sync.preview))-m.syncPreviewHeight(), 0)
	switch k.String() {
	case "esc", "enter":
		m.sync.mode = syncIdle
		m.sync.preview = nil
		m.sync.previewScroll = 0
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.sync.previewScroll--
	case "down", "j":
		m.sync.previewScroll++
	case "pgup", "b":
		m.sync.previewScroll -= m.syncPreviewHeight()
	case "pgdown", "f", " ":
		m.sync.previewScroll += m.syncPreviewHeight()
	case "home":
		m.sync.previewScroll = 0
	case "end":
		m.sync.previewScroll = maxScroll
	}
	m.sync.previewScroll = clampInt(m.sync.previewScroll, 0, maxScroll)
	return m, nil
}

func (m tuiModel) syncPreviewHeight() int {
	if m.height <= 0 {
		return 10
	}
	hints := m.viewHints("↑↓", "滚动", "pgup/pgdn", "翻页", "home/end", "跳转", "esc", "返回", "ctrl+c", "退出")
	fixed := 8 + strings.Count(hints, "\n")
	return max(m.height-fixed, 1)
}

func (m tuiModel) syncChoose(it syncItem) (tea.Model, tea.Cmd) {
	switch it.action {
	case "ghsetup":
		plan := ghInstaller()
		m.sync.err, m.sync.msg = "", ""
		m.sync.offArmed = false
		if plan.cmd == nil {
			// 没有能自动装的包管理器：开官方下载页，装完按 r 重新检测
			m.sync.msg = "下载页已经在浏览器里打开；装好以后按 r 重新检测"
			return m, tea.ExecProcess(openURLCommand(ghDownloadURL), func(err error) tea.Msg {
				return ghSetupMsg{how: "page", err: err}
			})
		}
		m.sync.busy = true
		return m, tea.ExecProcess(plan.cmd, func(err error) tea.Msg {
			return ghSetupMsg{how: "install", err: err}
		})
	case "ghlogin":
		path, ok := ghPath()
		if !ok {
			m.sync.err = "没找到 gh；先选「安装 GitHub CLI」"
			return m, nil
		}
		m.sync.err, m.sync.msg = "", ""
		m.sync.offArmed = false
		m.sync.busy = true
		return m, tea.ExecProcess(exec.Command(path, "auth", "login"), func(err error) tea.Msg {
			return ghSetupMsg{how: "login", err: err}
		})
	case "addpath":
		m.sync.mode = syncPath
		m.sync.path = ""
		m.sync.err, m.sync.msg = "", ""
		return m, nil
	case "tools":
		m.sync.mode = syncToolsMode
		m.sync.toolCursor, m.sync.toolScroll = 0, 0
		m.sync.err, m.sync.msg = "", ""
		return m, nil
	case "off":
		// 忘掉密钥是不可逆的（远端数据还在，但密码再也没人记得就解不开了），按两次
		if !m.sync.offArmed {
			m.sync.offArmed = true
			m.sync.err, m.sync.msg = "", "再按一次 enter：只让本机忘掉密钥和仓库，远端数据不动"
			return m, nil
		}
		m.sync.offArmed = false
		m.sync.busy = true
		m.sync.err, m.sync.msg = "", ""
		return m, syncRunCmd("off", "")
	}

	m.sync.offArmed = false
	// 推送/拉取都靠 gh 拿 token：没装或没登录时先去最上面那两项，别让用户白输一遍密码
	if m.sync.ghChecked && !m.sync.ghFound {
		m.sync.msg, m.sync.err = "", "还没装 GitHub CLI；先选「安装 GitHub CLI」"
		return m, nil
	}
	if m.sync.ghChecked && !m.sync.ghLogin {
		m.sync.msg, m.sync.err = "", "GitHub CLI 还没登录；先选「登录 GitHub CLI」"
		return m, nil
	}
	st, _ := loadSyncState()
	if st.Key == "" {
		// 本机没记住密钥：先从密码算出钥匙，再让后台执行
		m.sync.mode = syncPass
		m.sync.action = it.action
		m.sync.pass, m.sync.passFirst = "", ""
		// 第一次推送是设密码，要输两遍；拉取/预览只输一遍
		m.sync.confirm = it.action == "push" || it.action == "forcepush"
		m.sync.err, m.sync.msg = "", ""
		return m, nil
	}
	m.sync.busy = true
	m.sync.err, m.sync.msg = "", ""
	return m, syncRunCmd(it.action, "")
}

// handleSyncPassKey 在页面里收同步密码：掩码显示，输完才交给后台命令。
// 第一次推送输入两遍，确认没打错——密码丢了远端数据就解不开了。
func (m tuiModel) handleSyncPassKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case k.String() == "esc":
		m.sync.mode = syncIdle
		m.sync.pass, m.sync.passFirst = "", ""
		m.sync.confirm = false
		return m, nil
	case k.String() == "enter":
		if strings.TrimSpace(m.sync.pass) == "" {
			m.sync.err = "同步密码不能为空"
			return m, nil
		}
		if m.sync.confirm && m.sync.passFirst == "" {
			m.sync.passFirst = m.sync.pass
			m.sync.pass = ""
			m.sync.err = ""
			return m, nil
		}
		if m.sync.confirm && m.sync.pass != m.sync.passFirst {
			m.sync.passFirst, m.sync.pass = "", ""
			m.sync.err = "两次输入的密码不一样"
			return m, nil
		}
		action, pass := m.sync.action, m.sync.pass
		m.sync.mode = syncIdle
		m.sync.pass, m.sync.passFirst = "", ""
		m.sync.confirm = false
		m.sync.busy = true
		m.sync.err, m.sync.msg = "", ""
		return m, syncRunCmd(action, pass)
	case k.String() == "backspace":
		if r := []rune(m.sync.pass); len(r) > 0 {
			m.sync.pass = string(r[:len(r)-1])
		}
		m.sync.err = ""
		return m, nil
	case k.Type == tea.KeyRunes:
		// 密码不会特别长，挡一下粘贴进来的大段文字
		if r := []rune(m.sync.pass); len(r) < 256 {
			m.sync.pass += string(k.Runes)
		}
		m.sync.err = ""
		return m, nil
	}
	return m, nil
}

func (m tuiModel) handleSyncPathKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case k.String() == "esc":
		m.sync.mode = syncIdle
		m.sync.path = ""
		return m, nil
	case k.String() == "enter":
		name, added, err := addSyncPath(m.sync.path)
		if err != nil {
			m.sync.err = err.Error()
			return m, nil
		}
		m.sync.mode = syncIdle
		m.sync.path = ""
		m.sync.err = ""
		if added {
			m.sync.msg = "已加入同步清单: " + name + "（回到菜单选「推送本机配置」推一次）"
		} else {
			m.sync.msg = name + " 已经在同步清单里了"
		}
		return m, nil
	case k.String() == "backspace":
		if r := []rune(m.sync.path); len(r) > 0 {
			m.sync.path = string(r[:len(r)-1])
		}
		m.sync.err = ""
		return m, nil
	case k.Type == tea.KeyRunes:
		if r := []rune(m.sync.path); len(r) < 512 {
			m.sync.path += string(k.Runes)
		}
		m.sync.err = ""
		return m, nil
	}
	return m, nil
}
