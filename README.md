<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/horizontal-dark.png">
    <img src="docs/brand/horizontal.png" width="414" alt="Harness Terminal">
  </picture>
</h1>

<p align="center">在终端安装、升级和运行工具，按需锁定版本。</p>

[标识与下载](docs/brand/README.md) · [更新记录](CHANGELOG.md) · [插件目录](docs/catalog.json)

[![CI](https://github.com/hongmengchen/harness-terminal/actions/workflows/ci.yml/badge.svg)](https://github.com/hongmengchen/harness-terminal/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/hongmengchen/harness-terminal)](https://github.com/hongmengchen/harness-terminal/releases)
[![License](https://img.shields.io/github/license/hongmengchen/harness-terminal)](LICENSE)

![Harness Terminal 工具列表](docs/screenshot.png)

*当前 TUI 界面使用隔离的示例配置；截图不含真实凭据。*

Harness Terminal 沿用 `hmck` 命令、安装位置和配置目录。用它管理 CLI、安装或升级 TUI 插件，打开工具后退出即可回到列表。每个插件也能单独运行。

## 开始使用

[npm 安装](https://www.npmjs.com/package/@hongmengchen/harness-terminal) · [原生插件协议](docs/plugins.md) · [版本记录](CHANGELOG.md)

```sh
npm update -g @hongmengchen/harness-terminal  # npm 安装的用户更新管理器
hmck plugin list          # 查看三个插件的安装、启用和锁定状态
hmck install kube-token   # 首次安装一个工具
hmck                      # 选中工具，按 Enter 打开，退出后回到原位置
```

在列表中按 `e` 启用或停用插件，按小写 `l` 锁定当前版本或解锁。`u` 更新所选工具，`U` 更新全部可升级工具。停用保留配置，锁定会阻止自动和手动替换。

```sh
hmck plugin lock kube-token
hmck plugin disable npm-token
hmck plugin enable npm-token
hmck plugin unlock kube-token
hmck upgrade kube-token npm-token argo-token  # 只更新已安装的工具
hmck plugin list --json
```

目前托管：

| 工具 | 作用 |
| --- | --- |
| [kube-token](https://github.com/hongmengchen/kube-token) | 粘贴新 token 替换 kubeconfig 里的旧值 |
| [npm-token](https://github.com/hongmengchen/npm-token) | 检查并更新 `~/.npmrc` 里的 registry token |
| [argo-token](https://github.com/hongmengchen/argo-token) | 配置 Argo CD 服务器和只读 token；用官方 `argocd` CLI 验它还能不能用 |
| [glab](https://gitlab.com/gitlab-org/cli) | GitLab 官方 CLI：MR、issue、流水线都在终端里；装了就能看登录状态 |
| [kubectl](https://kubernetes.io/docs/reference/kubectl/) | Kubernetes 命令行（`dl.k8s.io` 发版）：看当前 context、API server、连不连得上 |
| [argocd](https://github.com/argoproj/argo-cd) | Argo CD 命令行：应用、同步、回滚都在终端里 |
| [hmck](https://github.com/hongmengchen/harness-terminal) | 它自己——npm 安装的版本由 `npm update -g` 更新 |

能装什么由一份线上目录说了算：hmck 仓库里的 [`docs/catalog.json`](docs/catalog.json)，加个工具只改这份 JSON，不用发新版 hmck。TUI 里按 `n` 打开[工具目录](#工具目录)，挑一个 `enter` 就加入并开装；目录里没有的，还能现场按仓库添加。

列表按三栏排：**官方 CLI**（glab、kubectl、argocd，hmck 帮你看版本、装、升级）、**自己的工具**（kube-token、npm-token、argo-token、hmck，除了版本还能直接打开用）、**自己加的**（本机 `hmck add` 进来的）。`hmck list --json` 的每条也带 `kind`（`official` / `own` / `added`）。

```
$ hmck
▜▙      Harness Terminal  hmck
  ▌     7 个工具 · 2 个可更新
▟▛ ▗▄▖  a 自动下载最新版 [开]    A 自动安装最新版 [开]

  官方 CLI · 3 个
▌ ▗▙  ▟▖  glab        ↑ 1.130.0 → 1.131.0                                             3 天前更新
▌ ▟▛  ▜▙     GitLab 命令行：MR、issue、流水线都在终端里                        ~/.local/bin/glab
▌ ▝▀  ▀▘  gitlab-org/cli
  ────────────────────────────────────────────────────────────────────────────────────────────────
│ ▌▌▛▌▛▘  kubectl     ✓ 1.37.2                                                        1 天前更新
│ ▛▖▛▌▀▌     Kubernetes 命令行：Pod、日志、集群都在终端里                   ~/.local/bin/kubectl
│ ▘▘▀▘▀▘  kubernetes/kubernetes
  ────────────────────────────────────────────────────────────────────────────────────────────────
│ ▗▟▛▜▙▖  argocd      ✓ 3.6.2                                                       2 小时前更新
│   ▙▟       Argo CD 命令行：应用、同步、回滚都在终端里                      ~/.local/bin/argocd
│ ▝▜▌▌▛▘  argoproj/argo-cd

  自己的工具 · 4 个
│  ▟▀▀▙   kube-token  ✓ 0.8.0                                                      10 小时前更新
│ ▐▌  ▐▌     粘贴新 token 替换 kubeconfig 里的旧值                       ~/.local/bin/kube-token
│  ▜▄▄▛   hongmengchen/kube-token
  ────────────────────────────────────────────────────────────────────────────────────────────────
│   ▛▜    npm-token   ✓ 0.5.0                                                       3 小时前更新
│   ▛▜       检查并更新 ~/.npmrc 里的 registry token                      ~/.local/bin/npm-token
│         hongmengchen/npm-token
  ────────────────────────────────────────────────────────────────────────────────────────────────
│ ▗▄      argo-token  ✓ 0.1.0                                                       1 分钟前更新
│ ▌▐▄▄▄▖     配置 Argo CD 服务器和只读 token                             ~/.local/bin/argo-token
│ ▝▀  ▘▘  hongmengchen/argo-token
  ────────────────────────────────────────────────────────────────────────────────────────────────
│ ▜▙      hmck        ↑ 0.10.6 → 0.10.7                                             1 分钟前更新
│   ▌        管理这些命令行小工具，包括它自己                                  ~/.local/bin/hmck
│ ▟▛ ▗▄▖  hongmengchen/harness-terminal

  ↑↓ 选择  ·  enter 打开  ·  p 右侧打开  ·  n 工具目录  ·  u 升级  ·  U 全部更新  ·  i 信息  ·  g 更新日志
  d 卸载  ·  s 装 skill  ·  r 重新检查  ·  q 退出
```

打开后先列出本地工具（版本、安装位置），最新版在后台查询；查到哪个就刷新哪张卡片，查询期间那一格显示转圈，不用对着一个空白的加载页等网络。每一栏有个标题，栏内每个工具占一块，中间用淡线隔开：左边是该工具自己的招牌，右边三行分别是「名称和版本」「它干什么 / 装在哪」「仓库和最近一版改了什么」。

「值班员」系列把终端光标画成一双眼睛。首页在空间充足时使用 12 列 × 6 行的 H 机器人，窄屏和工具卡片使用 6 列 × 3 行的紧凑版。工具列表从 [点阵 SVG](docs/logos) 渲染象限字符，在无彩色输出时保留实心块。自定义条目仍按名称首字母显示。

| 工具 | 独立运行与插件 |
| --- | --- |
| <img src="docs/logos/argo-token.svg" width="24" alt=""> [Argo Token](https://github.com/hongmengchen/argo-token) | 配置 Argo CD CLI 的服务器和只读凭据。 |
| <img src="docs/logos/kube-token.svg" width="24" alt=""> [Kube Token](https://github.com/hongmengchen/kube-token) | 管理 kubeconfig 凭据，查看到期状态并手动更新。 |
| <img src="docs/logos/npm-token.svg" width="24" alt=""> [npm Token](https://github.com/hongmengchen/npm-token) | 检查和更新 .npmrc 中的 registry 凭据。 |

三款工具也可在 [Harness Desk](https://github.com/hongmengchen/harness-desk) 的「插件 → 发现」中安装。

第三行的更新日志预览是启动时顺手从各仓库的 `CHANGELOG.md` 抓回来的（没有就退到 release notes），失败也不影响列表。自定义工具用同款方框放名字首字母。

状态只用一个图标表示，不再和版本号重复写「最新」：

| 图标 | 含义 |
| --- | --- |
| `✓` | 已是最新 |
| `↑` | 可更新，显示成 `旧版 → 新版`（新版标黄） |
| `↓` | 新版已下载好，按 `u` 安装 |
| `○` | 没装，按 `enter` 安装 |
| `!` | 查不到最新版，或这台机器没有对应平台的发布 |

第一行最右边是**上一次版本更新时间**：hmck 自己装上/升级成功时记进 `state.json`（和 `config.json` 同目录），显示成「刚刚更新 / 3 小时前更新 / 12 天前更新」，超过一个月给日期。不是 hmck 装的（手动替换、从别处拷过来的），就用二进制文件的修改时间兜底，所以每个装好的工具都有时间可看。

`enter` 和底部的提示都跟着选中的那一行走，不会摆按了没反应的键：自己的工具（kube-token / npm-token / argo-token）是**打开**，整块终端交给它的 TUI，用完退出就回到 hmck；没装的是**安装**；选到 hmck 自己时是**升级**；官方 CLI（glab / kubectl / argocd）是**信息**——它们不带参数只会打印帮助再退出，以前按下去看着像什么都没发生，现在直接进信息页。`n` 打开工具目录，挑一个 `enter` 加入并安装（已加入的直接装/升级），目录里按 `a` 才是按仓库新增，填仓库（`owner/name` 或 GitHub 链接）、key 和说明，`enter` 存进配置并直接开始安装；`u` 升级选中的工具；`U` 把所有可更新的工具（包括 hmck 自己）按顺序升一遍，结果页逐个列出 `旧版 → 新版`；`i` 看当前状况（glab 的登录状态、kubectl 的集群状态、argo-token 的 token 还能不能用都在这一页）；`g` 看选中工具的更新日志；`y` 打开[多端同步](#多端同步)页；`d` 卸载；`s` 安装/刷新 agent skill；`r` 重新查一遍版本。

### 分栏和全屏

在列表中选中已安装并启用的 TUI 工具，按 `p` 在右侧打开。需要至少 80 列 × 16 行。Windows 使用系统自带的 ConPTY（Windows 10 1809、Server 2019 起），Unix 使用 PTY。如果系统缺少接口或空间不足，仍可用 `Enter` 直接全屏启动。

| 操作 | 效果 |
| --- | --- |
| `Tab` | 在列表和工具间切换焦点，保留输入和运行状态 |
| `F6` | 在分栏和全屏间切换，继续使用同一进程 |
| 列表里对同一工具按 `Enter` | 全屏继续当前会话 |
| 工具中按 `F7` | 向工具发送 Tab。方向键、Shift+Tab、Esc 和 Ctrl+C 等直接交给工具 |
| 回到列表后按 `Esc` 或 `p` | 关闭面板并结束进程。建议先在工具内保存并正常退出 |

窗口变窄时只显示当前有焦点的一侧。重新拉宽会恢复分栏，主动选择的全屏可按 `F6` 返回。工具自行退出后，分栏保留最后画面和退出状态。进入其他管理页、启动另一工具、停用当前插件或退出 hmck 会关闭会话。需要把 Tab、F6 和 F7 全部交给工具时，关闭分栏后用 `Enter` 直接启动。

终端不高时列表自动换成**紧凑版**：一个工具一行，招牌和分隔线收起来，标题、同步状态和按键提示始终留在屏幕上。工具多到一屏还放不下时，只画光标附近那几行，上下注明「上面/下面还有 N 行」。

### 更新日志

`g` 打开一页版本说明：左边是所选工具的招牌，右边标出「当前 / 最新」，下面是最近 5 个版本的小节和条目（`↑↓` 滚动、`pgup/pgdn` 翻页、`r` 重新拉取、`esc` 返回）。内容优先读仓库里的 `CHANGELOG.md`（`main` 分支，最全），没有这个文件就退到 release notes（GitHub 工具读 GitHub API，glab 这类 GitLab 工具读 GitLab API）；带 `GH_TOKEN` / `GITHUB_TOKEN` 时请求会带上，免得撞 API 限流。

命令行里也能看，适合脚本和 agent：

```bash
hmck changelog kube-token            # 最近 5 个版本
hmck changelog kube-token --versions 2
```

### 自动下载 / 自动安装

两个开关用 `a` / `A` 切换，立即生效并写进配置：

| 开关 | 键 | 行为 |
| --- | --- | --- |
| 自动下载最新版 | `a` | 检查完把新版下载并校验到缓存，卡片显示「已下载，按 u 安装」 |
| 自动安装最新版 | `A` | 检查完直接下载并替换；隐含自动下载，关掉自动下载会一起关 |

自动行为只在 TUI 里跑，`hmck list --json` 这类脚本用法不会偷偷改系统。开关存在和 `tools.json` 同目录的 `config.json`。

### 信息页

`i` 打开一页当前状况，最要紧的排最上面（`esc` 返回）。装了 glab 时第一行就是登录状态：

- `✓ 已登录 alice@git.example.com`——跟着是主机、账号、凭证从哪来（系统钥匙串 / 配置文件 / 环境变量）、git 和 API 各用什么协议、REST 与 GraphQL 的地址；
- `○ 还没登录`——提示在终端里跑 `glab auth login`；
- 登录过多台主机时，其余主机用「其他主机」一行列出来。

装了 kubectl 时第一行是集群状态（只读，不打印 kubeconfig 里的证书和 token）：

- `✓ 已连通 Sought`——跟着是当前 context、集群、API server 地址、服务端版本；
- `! Sought 连不上`——说明是 token 过期、超时还是地址不通（token 过期会提示用 `kube-token` 换新）；
- `○ 没有当前 context`——提示在终端里跑 `kubectl config use-context`。

argo-token 配好以后，第一行是这个 token 现在还能不能用——hmck 拿官方 `argocd` CLI 问一次 `account get-user-info`（只读）：

- `✓ token 可用（alice）`——跟着是服务器、账号、签发方、token 文件位置、grpc-web 开关；
- `! token 不可用 · 重新运行 argo-token`——CLI 连上了服务器，但服务器不认这个 token（过期、被撤销或抄错）；
- `! 验证没通过：连接超时…`——区分超时、连不上服务器、TLS 握手失败，说明写在「说明」一行；
- `已配置 · 没装 argocd，没法验证`——配置和 token 都在，但本机没有官方 CLI；`hmck install argocd` 之后就能验；
- `○ 还没配置 · 运行 hmck run argo-token 填写`——配置里还没有服务器或 token。

token 只从子进程的 `ARGOCD_AUTH_TOKEN` 环境变量进去，不放进命令行参数（`ps` 看不到），也不写进 hmck 的输出；验证时 `--config` 指向一个临时空路径，不读、不刷新、不改写你平时 `argocd login` 那个 context。

再往下是每个工具都有的：已装版本、最新版、装在哪、上次更新时间、PATH 上的其他副本、仓库。hmck 只跑 `glab auth status`、`kubectl config view` / `kubectl version` 和 `argocd account get-user-info`，不读 token、证书本身。

```bash
hmck info glab               # 终端里看同一份；--json 给脚本用
hmck info kubectl            # 当前 context、API server、服务端版本、连通性
hmck info argo-token         # Argo 服务器、token 还在不在、官方 CLI 怎么说
```

### 卸载

列表里按 `d`（信息页里也行）先进确认页：摊开「删什么、留什么」，再把工具名敲一遍、按 `enter` 才动手，`esc` 算了。敲错名字不会删，只会提示重敲。所有工具都能卸，hmck 自己也能——卸载自己时进程还在，看完结果页按任意键退出。

hmck 只删自己装出来的那一份：

- 二进制（`~/.local/bin/<tool>`；hmck 自己删的是正在运行的那个文件，Windows 上先改名成 `.old`）；
- agent skill（只删带 `SKILL.md` 的 `~/.claude/skills/<tool>/`，`--keep-skill` 可以留着）；
- 只属于它的预下载缓存；
- 它的版本更新时间记录。

不动的：PATH 上别人装的同名程序（brew 的 glab 之类，确认页里列出来并注明「不是 hmck 装的」）、自定义工具的配置（要删用 `hmck rm`）、`~/.npmrc`、kubeconfig 这些工具自己的配置。

```bash
hmck uninstall glab              # 先摊开要删的清单，再敲一遍工具名
hmck uninstall glab --keep-skill # 二进制删掉，skill 留着
hmck uninstall glab --yes        # 不再确认，直接删（脚本 / agent 用）
```

命令行和 TUI 一样要二次确认：打印清单后，输入工具名回车才删，敲错或直接回车都算取消。
stdin 不是终端时（脚本、agent）不会停下来问，也不删，要删必须显式加 `--yes`。

## 工具目录

hmck 能装什么，由仓库里的 [`docs/catalog.json`](docs/catalog.json) 说了算——这份文件在 `main` 分支上，
hmck 每次打开目录页或跑 `hmck catalog` 时现拉，所以加一个工具只用提交这份 JSON，不用等新版 hmck。

TUI 里按 `n`：

- 每行一个工具，右边是本机的状态：版本号、`未添加`、`未安装`、本平台没有包、或 `PATH 上 1.130.0`
- `enter` 就是加入并安装；已经加入过的直接走安装/升级
- `a` 打开按仓库添加的表单，目录里没有的工具走这条
- `r` 重新拉一遍目录，`esc` 回列表

命令行里看同一份（只查本机，不联网）：

```bash
hmck catalog                 # 表格：工具、本机状态、说明、仓库
hmck catalog --json          # 给脚本和 agent 用
```

**目录读不到怎么办**：同一份 JSON 也编进了程序，线上拉不到（离线、GitHub 不通、文件被删）就退回这份
内置副本，并在页面上注明是「内置副本」和拉不到的原因；`HMCK_CATALOG_URL` 可以把地址指到自己的镜像（内网或测试环境）。

**加一条**：在 `tools` 数组里加一项，字段和 `hmck add` 认的一样——`key`、`name`、`desc`、`repo` 必填，
其余可省（`platforms` 不写就按六个常见平台记）：

| 字段 | 作用 |
| --- | --- |
| `key` | 程序名，也是 `hmck install <key>` 用的名字；小写字母、数字、`-` |
| `repo` | `owner/name`；GitLab 工具写 `owner/project` |
| `host` | `github`（默认）、`gitlab`、`kubernetes`（走 `dl.k8s.io`） |
| `name` / `desc` | 列表里显示的名字和一句话说明 |
| `platforms` | `goos/goarch` 列表，本机不在里面就标「本平台没有」，不去下载 |
| `checksums` | 发布里带校验文件时为 `true` |
| `checksums_file` | 校验文件的名字，默认 `checksums.txt`；argo-cd 用 `cli_checksums.txt` |
| `asset` / `archive` | 资产名模板（`{ver}`、`{goos}`、`{goarch}`、`{ext}`），以及要不要解压 |
| `bin_path` | 压缩包里二进制的路径 |
| `skill` / `post_install` | 装完要不要配 agent skill、跑什么后置命令 |
| `version_args` | 问已装版本时传的参数，默认 `version` |

写坏了不会连累整份目录：单条不合法（key 写错、仓库写错、`host` 不认识、跟前面重复）会被跳过并计数，
页面上提示「目录里有 N 条读不懂」。内置工具的 key 一律以程序里的定义为准——目录里写 `glab` 也改不了它从哪装、怎么校验。

## 安装

macOS / Linux：

```bash
curl -fsSL https://raw.githubusercontent.com/hongmengchen/harness-terminal/main/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/hongmengchen/harness-terminal/main/install.ps1 | iex
```

安装脚本需要 Node.js 和 npm，实际执行 `npm install -g @hongmengchen/harness-terminal`。可用 npm 的 prefix 配置调整安装位置。

有 Go 环境可以直接 `go install github.com/hongmengchen/hmck@latest`。

通过 npm 安装的 `hmck` 命令由 npm 管理；它安装的其他工具放在 `~/.local/bin`（Windows 为 `%USERPROFILE%\.local\bin`）。npm 校验包的完整性后再安装。

需要 agent 用法说明时，可运行 `hmck skill` 写入 `~/.claude/skills/`。

## 用法

```bash
hmck                      # 打开管理界面
hmck list                 # 纯文本表格；--json 给脚本用
hmck catalog              # 在线工具目录，带本机状态；--json 给脚本用
hmck run npm-token        # 直接启动，后面的参数原样传过去
hmck install npm-token    # 安装最新版
hmck upgrade              # 升级已安装的工具
npm update -g @hongmengchen/harness-terminal  # 升级 npm 管理的 hmck
hmck upgrade npm-token    # 只升一个
hmck upgrade --force      # 已是最新也重装一遍
hmck changelog npm-token  # 看最近几个版本改了什么（--versions N）
hmck info glab            # 版本、位置，glab 还有登录状态（--json 给脚本）
hmck info kubectl         # 当前 context、API server、服务端版本、连不连得上
hmck uninstall npm-token  # 卸掉 hmck 装的那份（先敲工具名确认；--yes 跳过）
hmck skill                # 给 hmck 和已安装的工具装 agent skill
hmck sync                 # 多端同步状态（GitHub 私有仓库，加密）
hmck sync push            # 把本机配置加密后推上去；第一次会建仓库、设密码
hmck sync pull            # 换台机器，用同一个密码拉下来
hmck sync add ~/.npmrc    # 额外同步一个文件
```

版本检测：四个自有工具从 npm 查询最新版和包；其他工具仍使用其原来的发布渠道。kubectl 走 `dl.k8s.io`，不连当前集群。

安装位置：npm 管理的 hmck 将新工具放到 `~/.local/bin`（Windows 是 `%USERPROFILE%\.local\bin`）；独立二进制仍使用原有规则。工具已经在 PATH 里就在原位置升级。

glab 和 kubectl 是个例外（brew / apt 装的 glab、Docker Desktop 自带的 kubectl 太多）：hmck 只认自己目录里的那一份，不接管 PATH 上别人装的副本——卡片上会注明「PATH 上已有一份」，`hmck uninstall glab` 也只删自己那份。按 `enter` 打开的是信息页——版本、位置、登录状态，看的就是它这一份（hmck 自己装过的话它排在前面，没有也不另装第二个副本——两个 glab 并存会把人和 agent 一直在用的那份顶掉）；要跑命令用 `hmck run glab`，按 `u` 只说明它归谁管、该用谁升级。状态照样读得出来：glab 看登录，kubectl 看集群。卸不卸由你按 `d` 决定。

从旧版升级（Windows 以前装在 `%LOCALAPPDATA%\<tool>`）时，第一次运行新版 hmck 会把二进制搬到统一目录，并把用户 PATH 里的旧目录换成新目录。配置不在安装目录里，`%AppData%\hmck`、`%AppData%\kube-token`、`~/.npmrc` 和 `~/.claude/skills` 都原样保留，不需要重新配置。

升级安全：先下载到缓存目录（`~/Library/Caches/hmck/downloads` 或 `~/.cache/hmck/downloads`），
自有工具校验 npm 包的 SHA-512；其他渠道按其发布的校验文件验证。复制到目标目录后原子替换，校验或下载失败不会动原文件。
同一个版本下载过一次，之后安装直接复用缓存。

独立二进制安装的 hmck 可以通过自身更新；npm 安装的 hmck 请使用 `npm update -g @hongmengchen/harness-terminal`，以保持 npm 的包记录与命令入口一致。

## 多端同步

`hmck sync` 把本机的工具配置放进一个 **GitHub 私有仓库**，换台机器用同一个密码拉下来。
仓库里只有密文：PBKDF2-HMAC-SHA256（60 万次）从密码派生密钥，AES-256-GCM 加密，
GitHub（以及任何拿到仓库的人）看到的是一个 `.enc` 文件。

**登录借 gh CLI**：hmck 用 `gh auth token` 拿 token，不另外保存 GitHub 凭据。
没装或没登录就先 `gh auth login`。不想自己装也没关系：TUI 同步页检测到 gh 不在时，
最上面会多出「安装 GitHub CLI」和「登录 GitHub CLI」两项——装了就用现成的包管理器装
（winget / scoop / choco / Homebrew / apt / dnf / pacman），没有就打开 <https://cli.github.com/>；
登录直接把终端交给 `gh auth login`，回来自动重新检测。

```bash
hmck sync push            # 第一次：自动建 <你的用户名>/hmck-config（私有）、设置同步密码
hmck sync                 # 看状态：仓库、上次推送/拉取、参与同步的设备、会同步哪些文件
hmck sync pull            # 另一台机器：输同一个密码，把配置写回来
hmck sync pull --dry-run  # 逐文件看文本差异，不动本机
hmck sync add ~/.npmrc    # 额外同步一个文件（config:… / home:… 也行）
hmck sync rm ~/.npmrc     # 不再同步它
hmck sync off             # 本机忘掉仓库和密码（远端数据不动）
```

**TUI 里也能同步**：列表按 `y` 打开同步页。上半页是本机状态（GitHub CLI 装没装/登没登录、
仓库、密钥记没记住、会同步多少个文件、参与同步的设备、上次推送/拉取），下半页是能做的事：推送、
拉取、预览逐文件的文本差异、刷新设备列表、管理各工具同步、强制推送/拉取、添加要同步的路径、忘掉本机密钥
（按两次 `enter` 才执行）。逐工具管理在首次连接前也能打开；选中工具按 `enter` 切换本机开关。
gh 没装或没登录时，菜单最前面先放「安装 GitHub CLI」/「登录 GitHub CLI」，按提示走完回到页面就自动重新检测，
也可以随时按 `r` 再查一遍。本机还没记住密钥时，同步密码直接在页面里输入（掩码显示；首次推送输两遍），
只用于这一次请求，不写盘、不进命令行参数、不上传。拉取成功后列表和开关会从磁盘重新读一遍，不用退出重开。

**预览变更内容**：`hmck sync pull --dry-run` 和 TUI 预览会按文件列出新增/变更状态及文本行差异，
不会写本机文件或同步状态；TUI 预览页支持滚动。常见凭据文件及含疑似凭据的文件不展示差异内容，
二进制文件也不展示内容；终端控制字符会转义。若本机存在冲突，预览会提示普通 pull 会拒绝覆盖；需要明确使用 `--force` 才能应用。

**看得到有哪些设备**：每台机器第一次推送/拉取时会给自己生成一个固定 ID，连同主机名、系统、
最近一次推送/拉取时间一起记进设备表，加密后随同步数据走。`hmck sync` 在「设备」那几行列出来
（本机标「这台」），TUI 同步页同样有一块设备列表，页面矮的时候压成一行；别的设备推过之后选
「刷新设备列表」就从远端解密更新一遍，不动本机文件、也不影响冲突提示。`hmck sync --json` 里是
`device_id` 和 `devices` 两个字段，脚本直接读。

**默认同步哪些文件**：hmck 自己的 `config.json`、`tools.json`，加上每个工具声明的配置
（kube-token 的 `config.yaml`，npm-token 的 `config.json`，argo-token 的 `config.json` 和
`~/.argocd/token`）。本机没有的文件跳过；手工加的路径存在 `sync.json` 里一起走。

**跨系统只同步数据本身**：Windows 和 macOS/Linux 之间来回同步时，配置文件里那些「只对这台机器
成立」的内容不会原样搬过去——

- 路径字段（argo-token 的 `token_file`、npm-token 的 `file`）推上去时换成 `home:…` / `config:…`
  的写法，拉下来再展开成本机路径。所以在 Windows 上写的 `~\.argocd\token` 到了 macOS 仍然落到
  `~/.argocd/token`；对不上的外来绝对路径（另一台的 `C:\Users\…`）留空，由工具回到自己的默认值。
- 纯本机数据不同步：npm-token 的 `updated_at` 这类时间戳、argo-token 从配置生成的
  `~/.argocd/env` 都不上传，换台机器由那边的工具自己重写。
- 没有规则的普通文件照原样逐字节同步（kube-token 的 `config.yaml` 就是这样）。
在 TUI 的「管理各工具同步」里可以逐个关闭本机不想同步的工具：关闭后该工具在本机 push 和 pull 都会跳过，
本机文件不会上传或被覆盖，远端已有的加密数据也保留；重新开启后即可恢复同步。偏好保存在本机 `sync.json`
的 `disabled_tools`，不会传到其他设备；新设备默认所有支持的工具都开启。单文件最大 2 MiB，整包最大 8 MiB。

**什么时候推**：保存之后自动推，不用惦记——`hmck run <工具>` 退出后、TUI 里改完配置或
新增/删除工具后都会顺手推一次；配置没变就跳过。同步没开启时什么都不做，推送失败只提示，不影响命令本身的退出码。
**拉取是手动的**：另一台机器上 `hmck sync pull` 一次。拉之前本机有没推上去的改动会先提醒，
确认覆盖加 `--force`。

**多台机器不会互相抹配置**：push 会先解开远端、把别的设备独有的文件合进来再上传；
同名文件以本机为准。远端被别的设备推过新版本时，会提示先 `pull`，确实要覆盖再加 `--force`。
从远端写回的文件一律 0600。

同步状态和密钥存在配置目录的 `sync.json`（0600，不进同步）：记住的是派生后的密钥而不是密码，
所以后面 push/pull 不用重复输入；新设备仍然需要同一个密码。忘了密码、或另一台设备换过密码时，
`hmck sync off` 后重新 `pull` 或 `push` 即可。测试用的仓库地址可以用 `HMCK_GITHUB_API` 指走。

## 新增一个工具

**想让装了 hmck 的人都能用：加进[工具目录](#工具目录)。** 在 `docs/catalog.json` 的 `tools` 里加一条，提交到 `main` 就行，
下次谁按 `n` 就能看到，不用发新版 hmck。

**只给自己用：写进本机配置，不用碰代码。**

TUI 里在工具目录页按 `a` 就能填：仓库必填，key 不填按仓库名取，说明可空；`enter` 存进配置，读完发布信息就接着装。
命令行的话：

```bash
hmck add owner/my-tool          # 自动推断 key、平台、有没有 checksums.txt
hmck add https://github.com/owner/my-tool --desc "一句话说明"
hmck add owner/my-tool --key my-tool --platforms darwin/arm64,linux/amd64 --checksums --skill
hmck install my-tool            # 加完就能装
hmck rm my-tool                 # 只删配置，不删已装的二进制
```

配置位置：

| 系统 | 路径 |
| --- | --- |
| macOS | `~/Library/Application Support/hmck/tools.json`、`config.json` |
| Linux | `~/.config/hmck/tools.json`、`config.json` |
| Windows | `%AppData%\hmck\tools.json`、`config.json` |

`hmck add` 会去读最新 release，从资产名里推断支持的平台；读不到（没发版、网络不通、API 限流）
就先按六个常见平台记录，装的时候真实平台不支持会明确报错。内置工具的 key 不能被覆盖。

**约定**（新仓库照着做就能被 hmck 管理）：

1. tag 形如 `v1.2.3`，资产名 `<key>_<goos>_<goarch>[.exe]`，例如
   `my-tool_linux_arm64`、`my-tool_windows_amd64.exe`；
2. 可选但推荐发 `checksums.txt`（`sha256sum * > checksums.txt`），hmck 会校验；
3. 可选 `<tool> skill [--quiet] [--print] [--dir DIR]` 子命令 + 仓库里的
   `.claude/skills/<key>/SKILL.md`，这样 `hmck skill` 和安装后的自动刷新都能覆盖它
   （`hmck add` 时加 `--skill`）；
4. `<tool> version` 的输出里要有一个像版本号的词（`1.2.3` / `v1.2.3`），
   hmck 按样子找第一个，不要求是最后一个字段；都没有才退回取最后一个字段。

**备选：内置。** 在 [tools.go](tools.go) 的 `registry` 里加一条，发新版 hmck：

```go
{
    Key:       "my-tool",
    Desc:      "一句话说明",
    Repo:      "you/my-tool",
    Binary:    "my-tool",
    Platforms: []string{"darwin/arm64", "linux/amd64", "windows/amd64"},
    Checksums: true, // 发布里有 checksums.txt 就打开
    Skill:     true, // 支持 <tool> skill --quiet
},
```

发布在 GitLab 的加 `Host: "gitlab"`（最新版、下载、更新日志都走 GitLab API，见 glab 那条）；
`kubectl` 那条用的是内置的 `Host: "kubernetes"`（最新版读 `dl.k8s.io/release/stable.txt`，资产和 `.sha256` 也在 `dl.k8s.io`），自定义工具一般用不到；
资产名不是 `<key>_<goos>_<goarch>` 的用 `Asset` 模板（`{ver}` `{goos}` `{goarch}` `{archive}` 等），
发压缩包的开 `Archive`；只想管自己装的那份、不接管 PATH 上别人装的（brew 一类）就开 `OwnDir`。

## Agent skill

```bash
hmck skill              # hmck 自己的 + 所有已安装工具的 skill
hmck skill --print      # 只看 hmck 的 SKILL.md
hmck skill --no-tools   # 只装 hmck 自己的
```

默认写到 `~/.claude/skills/<tool>/SKILL.md`；`-dir` 只改变 hmck 自身的写入目录，其他工具仍使用各自的默认目录。内容随二进制走；升级工具时会尝试刷新，若刷新失败请检查命令输出。每个工具的 skill 里都写了 CLI 用法、退出码、回滚方式和「不要回显 token / 不要手改真实配置」这类约束。

## 开发

Skill 的唯一维护源是 [skills 仓库](https://github.com/hongmengchen/skills/tree/main/hmck)。本仓库跟踪 `.agents/skills/hmck/` 中由工具生成的锁定版本，供源码构建和 `go install` 使用，不要手工修改。更新 skill 时应通过 skills 工具同步，并同时提交生成副本与锁文件。发布的二进制仍内嵌该版本的 skill。

使用 Node.js 22.20.0+ 校验或恢复锁定版本：

```bash
npx --yes skills@1.10.1 install --frozen-lockfile --agent claude-code
```

完整测试仅在不挂载用户目录、凭据或配置的隔离环境中运行，不要在 Windows 主机上直接执行：

```bash
gofmt -l .
go vet ./...
go test ./...
go build -o hmck .
```

push / PR 会跑 CI，发版前也会先跑测试。

## 参与

- [CHANGELOG](CHANGELOG.md) · [CONTRIBUTING](CONTRIBUTING.md)
- 安全问题请按 [SECURITY](SECURITY.md) 走私密报告，不要公开贴真实配置或内部地址

## License

本项目采用 [MIT](LICENSE) 协议，Copyright (c) 2026 chenliang。
