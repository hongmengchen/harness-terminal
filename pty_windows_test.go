//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

// A private copy of this test executable serves as a real, argument-free
// native TUI. Never run the installed tools, a shell, or the user's profiles.
const probeName = "临时 工具 & probe.exe"

func init() {
	if os.Getenv("HMCK_CONPTY_TEST") == "probe" && filepath.Base(os.Args[0]) == probeName {
		os.Exit(consoleProbe())
	}
}

func consoleProbe() int {
	if len(os.Args) == 2 && os.Args[1] == "sleep" {
		time.Sleep(45 * time.Second)
		return 0
	}
	if len(os.Args) != 1 || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return 30
	}
	if os.Getenv("TERM") != "xterm-256color" || os.Getenv("HMCK_PLUGIN_PROTOCOL") != "1" {
		return 31
	}
	if os.Getenv("HMCK_CONPTY_TUI") == "1" {
		if _, err := tea.NewProgram(probeModel{}, tea.WithAltScreen()).Run(); err != nil {
			return 34
		}
		return 0
	}
	printSize := func() {
		w, h, _ := term.GetSize(int(os.Stdout.Fd()))
		fmt.Printf("size=%dx%d\n", w, h)
	}
	printSize()
	fmt.Println("就绪")
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		switch sc.Text() {
		case "size":
			printSize()
		case "exit":
			fmt.Println("结束")
			return 0
		case "error":
			return 23
		case "tree":
			grandchild := exec.Command(os.Args[0], "sleep")
			grandchild.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
			if err := grandchild.Start(); err != nil {
				return 32
			}
			fmt.Printf("tree=%d,%d;\n", os.Getpid(), grandchild.Process.Pid)
		case "stall":
			fmt.Println("stalled")
			time.Sleep(45 * time.Second)
		case "burst":
			for i := 0; i < 10000; i++ {
				fmt.Println("lots of output to fill the console pipe")
			}
			fmt.Println("flushed")
			return 0
		default:
			fmt.Printf("received=%s\n", sc.Text())
		}
	}
	return 33
}

func consoleProbePath(t *testing.T) string {
	t.Helper()
	if !paneSupported {
		t.Skip("Windows lacks ConPTY")
	}
	t.Setenv("HMCK_CONPTY_TEST", "probe")
	t.Setenv("TERM", "old")
	t.Setenv("HMCK_PLUGIN_PROTOCOL", "old")
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, probeName)
	src, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(out, src)
	if closeErr := out.Close(); err != nil || closeErr != nil {
		t.Fatalf("copy probe: %v, close: %v", err, closeErr)
	}
	return path
}

func probePane(t *testing.T) *pane {
	t.Helper()
	isolateConfig(t)
	p, err := startPane(tool{Key: "probe", TUI: true}, consoleProbePath(t), 60, 15)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.close)
	awaitScreen(t, p, "就绪")
	return p
}

func awaitScreen(t *testing.T, p *pane, want string) string {
	t.Helper()
	deadline := time.After(12 * time.Second)
	for {
		screen := plainText(strings.Join(p.lines(), "\n"))
		if strings.Contains(screen, want) {
			return screen
		}
		select {
		case msg := <-p.ch:
			if exit, ok := msg.(paneExitMsg); ok {
				t.Fatalf("waiting for %q, exited (%v): %s", want, exit.err, screen)
			}
		case <-deadline:
			t.Fatalf("waiting for %q, screen: %s", want, screen)
		}
	}
}

func awaitExit(t *testing.T, p *pane) error {
	t.Helper()
	select {
	case <-p.reaped:
	case <-time.After(15 * time.Second):
		t.Fatal("did not reap console process")
	}
	for len(p.ch) > 0 {
		if exit, ok := (<-p.ch).(paneExitMsg); ok {
			return exit.err
		}
	}
	t.Fatal("no exit notification")
	return nil
}

func TestConPTYInteractive(t *testing.T) {
	p := probePane(t)
	awaitScreen(t, p, "size=60x15")
	p.write(paneKeyBytes(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("中文输入")}))
	p.write(paneKeyBytes(tea.KeyMsg{Type: tea.KeyEnter}))
	awaitScreen(t, p, "received=中文输入")
	p.resize(76, 19)
	p.write([]byte("size\r"))
	awaitScreen(t, p, "size=76x19")
	p.term.Paste("粘贴文本")
	p.write([]byte("\r"))
	awaitScreen(t, p, "received=粘贴文本")
	p.write([]byte("exit\r"))
	if err := awaitExit(t, p); err != nil {
		t.Fatal(err)
	}
	awaitScreen(t, p, "结束")
}

func TestConPTYExitCode(t *testing.T) {
	p := probePane(t)
	p.write([]byte("error\r"))
	if err := awaitExit(t, p); err == nil || !strings.Contains(err.Error(), "23") {
		t.Fatalf("lost exit status: %v", err)
	}
}

func TestConPTYDrainWithoutUI(t *testing.T) {
	p := probePane(t)
	p.write([]byte("burst\r"))
	if err := awaitExit(t, p); err != nil {
		t.Fatal(err)
	}
	awaitScreen(t, p, "flushed")
}

func TestConPTYCloseTree(t *testing.T) {
	p := probePane(t)
	p.write([]byte("tree\r"))
	screen := awaitScreen(t, p, ";")
	_, ids, ok := strings.Cut(screen, "tree=")
	if !ok {
		t.Fatalf("no process IDs: %s", screen)
	}
	ids, _, _ = strings.Cut(ids, ";")
	var handles []windows.Handle
	for _, id := range strings.Split(ids, ",") {
		pid, err := strconv.ParseUint(id, 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h)
		handles = append(handles, h)
	}
	if len(handles) != 2 {
		t.Fatalf("expected two processes: %s", ids)
	}
	go p.close()
	go p.close()
	select {
	case <-p.reaped:
	case <-time.After(10 * time.Second):
		t.Fatal("close blocked")
	}
	for _, h := range handles {
		if event, err := windows.WaitForSingleObject(h, 5000); err != nil || event != windows.WAIT_OBJECT_0 {
			t.Fatalf("process still alive: event %d, err %v", event, err)
		}
	}
}

func TestConPTYInvalidStart(t *testing.T) {
	for _, dims := range [][2]int{{0, 10}, {-1, 1}, {1, 32768}} {
		if _, err := consoleSize(dims[0], dims[1]); err == nil {
			t.Errorf("accepted invalid size %v", dims)
		}
	}
	if _, err := openChild(filepath.Join(t.TempDir(), "不存在.exe"), 50, 12); err == nil {
		t.Fatal("missing executable unexpectedly started")
	}
}

type probeModel struct {
	size, last, text string
}

func (m probeModel) Init() tea.Cmd { return nil }
func (m probeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch k := msg.(type) {
	case tea.WindowSizeMsg:
		m.size = fmt.Sprintf("%dx%d", k.Width, k.Height)
	case tea.KeyMsg:
		if k.Type == tea.KeyEnter {
			return m, tea.Quit
		}
		m.last = k.String()
		if k.Type == tea.KeyRunes {
			m.text += string(k.Runes)
		}
	}
	return m, nil
}

func (m probeModel) View() string {
	return fmt.Sprintf("窗口 %s\n键=%s\n输入=%s", m.size, m.last, m.text)
}

// Drive the host key router all the way through ConPTY to another Bubble Tea
// program. No installed tool, desktop window or user configuration is needed.
func TestConPTYBubbleTea(t *testing.T) {
	m, _ := paneTestModel(t)
	m.closePane()
	m.states[0].Path = consoleProbePath(t)
	t.Setenv("HMCK_CONPTY_TUI", "1")
	send := func(msg tea.Msg) {
		t.Helper()
		next, _ := m.Update(msg)
		m = next.(tuiModel)
	}
	key := func(typ tea.KeyType) { send(tea.KeyMsg{Type: typ}) }
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	p := m.pane
	if p == nil {
		t.Fatalf("pane did not open: %+v", m.resultLines)
	}
	t.Cleanup(p.close)
	checkSize := func() {
		t.Helper()
		awaitScreen(t, p, fmt.Sprintf("窗口 %dx%d", p.width, p.height))
	}
	checkSize()
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("中文")})
	awaitScreen(t, p, "输入=中文")
	for _, tc := range []struct {
		typ  tea.KeyType
		want string
	}{
		{tea.KeyUp, "up"}, {tea.KeyF7, "tab"}, {tea.KeyShiftTab, "shift+tab"},
		{tea.KeyCtrlLeft, "ctrl+left"}, {tea.KeyF1, "f1"}, {tea.KeyEsc, "esc"}, {tea.KeyCtrlC, "ctrl+c"},
	} {
		key(tc.typ)
		awaitScreen(t, p, "键="+tc.want)
	}
	key(tea.KeyTab)
	key(tea.KeyEnter)
	if p != m.pane || !m.paneFullscreen() {
		t.Fatal("Enter restarted the tool")
	}
	checkSize()
	key(tea.KeyF6)
	if m.paneFullscreen() {
		t.Fatal("F6 did not restore split")
	}
	checkSize()
	send(tea.WindowSizeMsg{Width: 58, Height: 15})
	checkSize()
	key(tea.KeyTab)
	if m.paneFullscreen() || p.focused {
		t.Fatal("list inaccessible in narrow terminal")
	}
	key(tea.KeyTab)
	send(tea.WindowSizeMsg{Width: 120, Height: 32})
	checkSize()
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("保活")})
	awaitScreen(t, p, "输入=中文保活")
	key(tea.KeyEnter)
	if err := awaitExit(t, p); err != nil {
		t.Fatal(err)
	}
}

func TestConPTYCloseWhileBlocked(t *testing.T) {
	p := probePane(t)
	p.write([]byte("stall\r"))
	awaitScreen(t, p, "stalled")
	go func() {
		p.write([]byte(strings.Repeat("中", 128*1024)))
		p.close()
	}()
	select {
	case <-p.reaped:
	case <-time.After(10 * time.Second):
		t.Fatal("closing a non-reading client blocked")
	}
}

func TestConPTYCloseImmediately(t *testing.T) {
	isolateConfig(t)
	path := consoleProbePath(t)
	for i := 0; i < 4; i++ {
		p, err := startPane(tool{Key: "probe", TUI: true}, path, 60, 15)
		if err != nil {
			t.Fatal(err)
		}
		p.close()
		p.close()
		if err := p.child.Resize(70, 15); err != os.ErrClosed {
			t.Fatalf("unexpected resize after close: %v", err)
		}
	}
}
