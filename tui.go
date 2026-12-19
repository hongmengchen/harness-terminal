package main

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

var (
	pal    = theme.Slate()
	styles = theme.New(pal)

	// 卡片里各列自己的样式：名称、版本、路径、分隔线
	styleNameOff = lipgloss.NewStyle().Foreground(pal.Text).Bold(true)
	styleNameOn  = lipgloss.NewStyle().Foreground(pal.Accent).Bold(true)
	styleVer     = lipgloss.NewStyle().Foreground(pal.Text)
	styleVerOld  = lipgloss.NewStyle().Foreground(pal.Dim)
	styleVerNew  = lipgloss.NewStyle().Foreground(pal.Warn).Bold(true)
	stylePath    = lipgloss.NewStyle().Foreground(pal.Dim)
	styleRule    = lipgloss.NewStyle().Foreground(pal.Line)
	// 分栏标题：比卡片淡，但加粗，扫一眼知道下面这一栏是什么
	styleGroup = lipgloss.NewStyle().Foreground(pal.Text).Bold(true)

	// 进度条：填充用主色，底槽用卡片分隔线那种深色，整条看着是实的，不是一串点
	styleBarFill  = lipgloss.NewStyle().Foreground(pal.Accent)
	styleBarEmpty = lipgloss.NewStyle().Foreground(pal.Line)

	// 选中的卡片用一条实心竖条，和未选中的细线一眼能分开
	styleCardOn = lipgloss.NewStyle().
			Border(lipgloss.Border{Left: "▌"}, false, false, false, true).
			BorderForeground(pal.Accent).
			PaddingLeft(1)
)

type tuiState int

const (
	list tuiState = iota
	working
	result
	notes
	infoPage
	confirmUninstall
	addTool
	catalog
	syncPage
)

type resultLine struct {
	text string
	ok   bool
}

type tuiModel struct {
	states []toolState
	cursor int
	state  tuiState

	width, height int
	spin          spinner.Model
	checkedAt     time.Time

	workText    string
	resultLines []resultLine
	configErr   string

	cfg    appConfig         // 自动下载 / 自动安装开关
	cfgErr string            // 开关保存失败时的提示
	staged map[string]string // 已预下载的版本：tool key -> version

	syncLine string // 多端同步状态/结果，只在开启过同步时显示

	// 本地扫完就上图，远端最新版在后台逐个回来
	localReady bool
	pending    map[string]bool
	chkCh      chan tea.Msg
	chkGen     int
	scanGen    int // local scan and changelog previews share a generation

	// 一键更新/预下载的进度通道；updGen 防止上一次的残留消息串进来
	updCh       chan tea.Msg
	updGen      int
	batchAction string // “更新”或“预下载”

	// 下载进度条的状态：progIndex/progTotal 是一键更新里第几个（单个工具为 0），
	// progDone/progBytes 是当前文件已下载和总字节数，progBytes 为 0 表示长度未知
	progIndex, progTotal int
	progDone, progBytes  int64

	chg  map[string]changelogState // 更新日志缓存：tool key -> 最近的几个版本
	note notesView                 // 正在看的更新日志页
	info infoView                  // 正在看的信息页

	confirm      uninstallView // 正在确认卸载哪个工具
	exitOnResult bool          // 卸载了 hmck 自己：结果页按任意键退出

	add addView // 正在填「新增工具」的表单

	cat    catalogView // 线上工具目录
	catGen int         // 目录也认代次，连按 r 不会让旧结果盖掉新的

	sync syncView // 多端同步页

	pane *pane // 右侧半屏跑着的工具 TUI；nil 表示没开
}

type syncMode int

const (
	syncIdle      syncMode = iota // 菜单
	syncPass                      // 在页面里输入同步密码
	syncPath                      // 在页面里输入要同步的路径
	syncDiff                      // 查看远端文件内容差异
	syncToolsMode                 // 管理逐工具同步开关
)

// syncView 是多端同步页的状态。密码只在当前这次 push/pull 里用，
// 输入完交给后台命令后就清掉，不写盘、不进命令行参数。
type syncView struct {
	mode          syncMode
	cursor        int
	busy          bool              // 正在和 GitHub 通信
	msg           string            // 上次动作的结果
	err           string            // 上次动作失败的原因
	preview       []syncPreviewFile // 最近一次预览的文件差异
	previewScroll int

	action    string // 等密码回来后要执行的动作
	pass      string // 正在输入的密码
	passFirst string // 需要输两遍时，第一遍记在这里
	confirm   bool   // 这次密码要输两遍

	path     string // 正在输入的同步路径
	offArmed bool   // 忘掉密钥要按两次：第一次只是提醒

	toolCursor int // 逐工具同步开关页的光标
	toolScroll int // 逐工具同步开关页的滚动位置

	ghChecked bool   // 已经问过本机的 gh 了
	ghFound   bool   // gh 装没装
	ghLogin   bool   // gh 登录没登录
	ghVer     string // gh 版本号
	ghRetry   string // 刚做过 install / login，等重新检测后好接一句提示
	setupErr  error  // 装/登录那一步的退出错误，用来把提示说清楚
}

// catalogView 是工具目录页：线上目录里的工具 + 本机自己加的自定义工具
type catalogView struct {
	rows    []tool // 线上目录那份；本机自定义的拼在 catalogRows 里
	cursor  int
	loaded  bool // 至少试过读一次
	loading bool
	source  string // online / bundled
	err     string // 线上没读到的原因，或操作时的一句提示
	skipped int    // 目录里读不懂、跳过的条数
}

// addView 是新增工具的表单：仓库必填，名字和说明可以不填。
// 作用和三件事的 CLI 版 `hmck add <repo>` 一样，只是添加完顺手装好
type addView struct {
	repo, key, desc string
	field           int // 0 仓库，1 名字，2 说明
	err             string
}

// value 是当前这一格的值；输入、退格都写这里
func (a *addView) value() *string {
	switch a.field {
	case 1:
		return &a.key
	case 2:
		return &a.desc
	}
	return &a.repo
}

// maxAddField 是单格的字符上限：仓库地址再长也到不了这么长，挡一下粘贴进来的大段文字
const maxAddField = 120

func (a *addView) insert(s string) {
	v := a.value()
	if r := []rune(*v); len(r) < maxAddField {
		*v = string(append(r, []rune(s)...))
	}
}

func (a *addView) backspace() {
	if r := []rune(*a.value()); len(r) > 0 {
		*a.value() = string(r[:len(r)-1])
	}
}

// uninstallView 是卸载确认页的状态：带上整个 toolState，
// 页面上才能说清删哪一份、PATH 上还有哪份要留着。
// typed 是已经敲进去的字，敲出的名字和工具名对上了才真删——手滑按一下不该删掉东西
type uninstallView struct {
	tool  toolState
	typed string
	err   string // 名字没敲对时的提醒
}

// nameMatches 判断敲进来的字是不是这个工具名：忽略大小写和首尾空格
func (v uninstallView) nameMatches() bool {
	return strings.EqualFold(strings.TrimSpace(v.typed), v.tool.Tool.Key)
}

// infoView 是信息页的状态：只记看的是哪个工具，内容每次从 states 现算，
// 后台查回来的最新版本、重新扫出来的路径会直接反映到页面上
type infoView struct {
	tool tool
}

// changelogState 是一个工具更新日志的缓存
type changelogState struct {
	entries []changeEntry
	err     string
	at      time.Time
}

// notesView 是更新日志页的状态
type notesView struct {
	tool    tool
	current string // 已装版本
	latest  string // 最新版本
	entries []changeEntry
	err     string
	loading bool
	scroll  int
	gen     int
}

type localDoneMsg struct {
	gen    int
	states []toolState
	err    error
}

type latestDoneMsg struct {
	gen int
	key string
	ver string
	err error
}

type latestClosedMsg struct{ gen int }

type skillDoneMsg struct{ lines []resultLine }

type installDoneMsg struct {
	key, from, version string
	err                error
}

type execDoneMsg struct{ err error }

// syncDoneMsg 是工具退出后自动推送的结果；失败只占状态栏一行，不打断使用
type syncDoneMsg struct {
	msg string
	err error
}

// syncActionMsg 是同步页上 push/pull/off 跑完的结果；
// reload 表示远端可能改了配置和工具清单，页面要重新读一遍
type syncActionMsg struct {
	action  string
	msg     string
	err     error
	reload  bool
	preview []syncPreviewFile
}

// ghCheckMsg 是同步页开工前看一眼本机 GitHub CLI 的结果
type ghCheckMsg struct {
	found, loggedIn bool
	version         string
}

// ghSetupMsg 是装 gh / 登录 gh 那一步退出后的结果；how 是 install / login / page
type ghSetupMsg struct {
	how string
	err error
}

type uninstallDoneMsg struct{ res uninstallResult }

type installResult struct {
	key, from, to string
	err           error
}

type batchProgressMsg struct {
	gen, index, total int
	key               string
}

// progMsg 是下载中的字节进度。index/total 是一键更新里进行到第几个（单个工具是 0/0），
// done/bytes 是当前这个文件下了多少、一共多大（对方没给长度时 bytes 为 0）
type progMsg struct {
	gen, index, total int
	done, bytes       int64
}

type batchDoneMsg struct {
	gen     int
	results []installResult
}

type batchClosedMsg struct{ gen int }

type downloadResult struct {
	key, ver string
	err      error
}

type downloadDoneMsg struct {
	gen     int
	results []downloadResult
}

// changelogMsg 是更新日志取回来的结果；prefetch 为 true 时只填列表卡片上的预览
type changelogMsg struct {
	key      string
	entries  []changeEntry
	err      error
	gen      int
	prefetch bool
}

func newTUIModel() tuiModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.Accent
	cfg, err := loadConfig()
	m := tuiModel{
		state: list, spin: sp, cfg: cfg,
		staged:  map[string]string{},
		pending: map[string]bool{},
		chg:     map[string]changelogState{},
	}
	if err != nil {
		m.cfgErr = err.Error()
	}
	m.refreshSyncLine()

	// 工具清单只读本机配置，先摆出来；版本和路径随后补上
	tools, terr := allTools()
	if terr != nil {
		m.configErr = terr.Error()
	}
	m.states = make([]toolState, len(tools))
	for i, t := range tools {
		m.states[i] = toolState{Tool: t}
	}
	return m
}

func (m tuiModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick, localInspectCmd(m.toolList(), m.scanGen)}
	// 顺手把每个工具的更新日志抓回来，卡片第三行能预览最近改了什么
	if c := m.prefetchChangelogs(); c != nil {
		cmds = append(cmds, c)
	}
	return tea.Batch(cmds...)
}
