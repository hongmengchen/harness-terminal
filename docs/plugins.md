# Harness Terminal 原生插件协议 v1

适用于 Harness Terminal 0.12.0 起的原生 TUI。管理器和三个工具都是独立的 Go 程序。它们通过进程参数、退出码和标准流协作。与 Harness Desk 共用清单和生命周期的设计思路，两种运行时的包无法互装。

| 插件 | 首个支持版本 | 维护仓库 |
| --- | --- | --- |
| Kube Token | 0.9.0 | [kube-token](https://github.com/hongmengchen/kube-token) |
| npm Token | 0.8.0 | [npm-token](https://github.com/hongmengchen/npm-token) |
| Argo Token | 0.2.0 | [argo-token](https://github.com/hongmengchen/argo-token) |

## 使用

- `hmck plugin list --json` 只读本机。停用的插件不会执行版本探测。`protocol` 表示宿主支持的接口版本。
- `hmck install <id>` 安装，`hmck upgrade <id>` 更新。旧版已安装的程序仍能直接打开。
- `hmck run <id> [参数...]` 透传参数、标准流和退出码。列表中 Enter 全屏打开，正常退出后保留选中行，异常退出显示错误。Windows 和 Unix 均支持 [分栏与全屏切换](../README.md#分栏和全屏)。
- `hmck plugin disable <id>` 停止经宿主启动、安装和自动更新。`enable` 恢复。列表中按 `e` 可切换，停用时会收起该插件的活动分栏。
- `hmck plugin lock <id>` 锁定已安装版本，`unlock` 解锁。列表中按小写 `l` 切换。锁定覆盖 `--force`。如果独立更新造成版本变化，解锁后再运行。
- `hmck uninstall <id>` 仍需确认。停用和版本锁定只约束本机宿主，无法阻止直接运行独立程序，也不改变现有的配置同步选择。卸载后如要重装锁定的插件，请先解锁。

策略按插件写在 `hmck/config.json` 同级的 `plugins/<id>.json`。使用系统配置根目录，Windows 默认在 `%APPDATA%`、Linux 默认在 `~/.config`、macOS 默认在 `~/Library/Application Support`。每份策略原子替换，仅含 `disabled` 和 `locked`。文件损坏时禁止执行和更新，需先修复文件。

## 分栏运行约定

沿用 v1 清单和 hmck 的配置目录、版本锁定与停用规则，不需要增加字段。分栏直接启动选定的本机程序，继承工作目录和环境，设置 `HMCK_PLUGIN_PROTOCOL=1` 和 `TERM=xterm-256color`。原生插件以当前用户身份运行，仅运行可信程序。Windows 作业对象用于清理进程树，不提供权限隔离。

插件应按控制台报告的尺寸绘制，响应窗口大小变化，并在退出前保存需要保留的状态。焦点切换会改变提示栏高度。全屏继续已有会话时，宿主保留底部一行快捷键提示。按 Tab、F6 或缩小窗口都不会重启插件。后台版本检查结果会更新列表，运行期间不会自动替换程序。关闭面板后可按 `r` 再检查。正常退出沿用已配置的同步策略，强制关闭不触发退出同步。

Windows 通过 [CreatePseudoConsole](https://learn.microsoft.com/windows/console/creating-a-pseudoconsole-session) 和启动属性创建控制台，直接传入可执行文件路径。读输出、写输入和等待进程退出相互独立。[关闭控制台时继续读取输出](https://learn.microsoft.com/windows/console/closepseudoconsole)，避免管道写满导致关闭卡住。启动失败时返回中文提示，可用 Enter 直接启动。

在 Windows 上运行 `go test -count=1 -run 'TestConPTY|TestPane' -timeout 90s .`。测试使用临时目录里的测试程序副本，包含真实 Bubble Tea 子界面、中文输入、窗口调整、退出码和子进程树回收，不需要安装插件或填写凭据。缺少 ConPTY 的旧系统会跳过需要该接口的用例。

## 接入和更新

1. 以 [Kube Token 清单](../plugins/10-kube-token.json) 为例。工具仓库维护 `plugin.json`，`id` 对应命令和仓库名，`version` 对应去掉 v 的发行标签。声明 `schema: 1`、`runtime: tui`、`engines.harnessTerminal: 1`、`contributes.launch: foreground`、`contributes.skill: true` 和可用平台。
2. 将清单嵌入可执行文件。在加载任何用户配置之前处理 `--plugin-manifest`，向标准输出返回清单 JSON 并成功退出。无参进入 TUI。宿主设置 `HMCK_PLUGIN_PROTOCOL=1`，供工具显示返回提示。独立运行保持原行为。
3. 将六个平台的程序打入 npm 包，并在 GitHub Release 发布供 Harness Desk 使用的 `<id>-plugin.zip`。清单保留在源码并嵌入二进制。HT 通过 npm 包的 SHA-512 和内嵌清单校验程序，再检查缓存；HD 官方目录核对插件 ZIP 与同版本 npm 程序，确认来源、版本和内容一致后才更新。
4. 新插件需要在宿主提交已审查的首版清单 `plugins/NN-<id>.json`，NN 控制顺序，版本定义支持下限。同步更新 `docs/catalog.json` 和测试。后续同协议版本可独立发布。需要额外状态检查或配置同步时，在宿主单独审查相关实现。

原生程序以当前用户身份运行，具有普通本地程序的权限。校验和只用于核对发布内容。请仅安装可信发行者的程序。当前内置插件限 hongmengchen 维护的仓库。`hmck add` 和在线目录仍按普通 CLI 管理，不能注册原生插件。
