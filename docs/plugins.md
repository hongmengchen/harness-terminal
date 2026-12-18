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
- `hmck run <id> [参数...]` 透传参数、标准流和退出码。列表中 Enter 全屏打开，正常退出后保留选中行，异常退出显示错误。支持 PTY 的 Unix 终端可按 `p` 右侧打开、Tab 切换焦点。
- `hmck plugin disable <id>` 停止经宿主启动、安装和自动更新。`enable` 恢复。列表中按 `e` 可切换，停用时会收起该插件的活动分栏。
- `hmck plugin lock <id>` 锁定已安装版本，`unlock` 解锁。列表中按小写 `l` 切换。锁定覆盖 `--force`。如果独立更新造成版本变化，解锁后再运行。
- `hmck uninstall <id>` 仍需确认。停用和版本锁定只约束本机宿主，无法阻止直接运行独立程序，也不改变现有的配置同步选择。卸载后如要重装锁定的插件，请先解锁。

策略按插件写在 `hmck/config.json` 同级的 `plugins/<id>.json`。使用系统配置根目录，Windows 默认在 `%APPDATA%`、Linux 默认在 `~/.config`、macOS 默认在 `~/Library/Application Support`。每份策略原子替换，仅含 `disabled` 和 `locked`。文件损坏时禁止执行和更新，需先修复文件。

## 接入和更新

1. 以 [Kube Token 清单](../plugins/10-kube-token.json) 为例。工具仓库维护 `plugin.json`，`id` 对应命令和仓库名，`version` 对应去掉 v 的发行标签。声明 `schema: 1`、`runtime: tui`、`engines.harnessTerminal: 1`、`contributes.launch: foreground`、`contributes.skill: true` 和可用平台。
2. 将清单嵌入可执行文件。在加载任何用户配置之前处理 `--plugin-manifest`，向标准输出返回清单 JSON 并成功退出。无参进入 TUI。宿主设置 `HMCK_PLUGIN_PROTOCOL=1`，供工具显示返回提示。独立运行保持原行为。
3. 将六个平台的程序打入 npm 包，并在 GitHub Release 发布供 Harness Desk 使用的 `<id>-plugin.zip`。清单保留在源码并嵌入二进制。HT 通过 npm 包的 SHA-512 和内嵌清单校验程序，再检查缓存；HD 官方目录核对插件 ZIP 与同版本 npm 程序，确认来源、版本和内容一致后才更新。
4. 新插件需要在宿主提交已审查的首版清单 `plugins/NN-<id>.json`，NN 控制顺序，版本定义支持下限。同步更新 `docs/catalog.json` 和测试。后续同协议版本可独立发布。需要额外状态检查或配置同步时，在宿主单独审查相关实现。

原生程序以当前用户身份运行，具有普通本地程序的权限。校验和只用于核对发布内容。请仅安装可信发行者的程序。当前内置插件限 hongmengchen 维护的仓库。`hmck add` 和在线目录仍按普通 CLI 管理，不能注册原生插件。
