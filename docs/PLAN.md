# kuku-start 技术方案与实施计划

> 一个 macOS 上的「全局热键 → 启动/激活应用」工具。
> 无 GUI，配置文件 + 命令行管理，可选 TUI。实现语言 Go。

当前环境已确认：macOS 14.8.9 (arm64)、Go 1.27.2、Command Line Tools 可用、
`/System/Library/Frameworks/Carbon.framework` 存在。

---

## 1. 目标与边界

### 1.1 目标

- 常驻后台，按下全局热键启动应用；应用已在运行时则切到前台。
- 单一配置文件即事实来源（single source of truth），改完自动生效。
- 命令行完成全部操作：增删改查、校验、安装开机自启、诊断。
- 可选 TUI 做可视化编辑（表格 + 表单）。
- 单二进制、无 cgo、无需辅助功能（Accessibility）授权。

### 1.2 非目标（v1 明确不做）

- 不做键位重映射 / 组合键宏 / 文本展开（那是 Karabiner、skhd 的领域）。
- 不做「按前台应用区分的上下文热键」。
- 不做 GUI 窗口、菜单栏图标。
- 不执行任意 shell（安全边界，见 §10）。
- 不做多设备同步。

---

## 2. 可行性结论

三个关键机制都能在「普通后台进程」里工作，且不需要用户授权任何隐私权限：

| 能力 | 方案 | 权限 | 结论 |
| --- | --- | --- | --- |
| 注册全局热键 | Carbon Event Manager `RegisterEventHotKey` | 无 | 可行，且 2005 年至今 API 未移除 |
| 启动/激活应用 | LaunchServices，通过 `/usr/bin/open -b <bundleID>` | 无 | 可行，已运行则激活 |
| 开机自启 | launchd LaunchAgent（用户级） | 无 | 可行，无需 sudo |
| 进程保活 | `KeepAlive` + `RunAtLoad` | 无 | 可行 |

### 2.1 为什么是 Carbon 而不是 CGEventTap

macOS 上监听全局按键有两条路：

1. **Carbon `RegisterEventHotKey`**：注册「修饰键 + 虚拟键码」，系统在命中时回调。
   - 不需要 Accessibility / Input Monitoring 权限。
   - 只能注册「带修饰键的组合」，无法监听裸键、无法做按键序列、无法录制。
   - API 自 10.8 起标记 deprecated，但 64 位与 Apple Silicon 上仍然可用。
2. **CGEventTap / NSEvent 全局监听**：能力完整，但必须获得「辅助功能」授权，
   且回调超时会被系统禁用（`kCGEventTapDisabledByTimeout`）。

结论：v1 用 Carbon，能力刚好覆盖「热键启动应用」这个需求，用户零授权成本。
把热键后端做成接口（§4），未来需要按键序列/裸键时再加一个 CGEventTap 实现，
不动核心逻辑。

> 注：`golang.design/x/hotkey` v0.6 起 macOS 端改为 CGEventTap，
> 因此需要辅助功能权限（见 [release notes](https://github.com/golang-design/hotkey/releases)）。
> 这与我们「零授权」的目标冲突，所以不直接采用，但它的 API 设计值得参考。

### 2.2 为什么用 purego 调用 Carbon，而不是 cgo

`github.com/ebitengine/purego` 可以在运行时 `dlopen` Carbon 框架并按符号调用，
配合 `NewCallback` 注册 C 回调。收益：

- `CGO_ENABLED=0`，纯静态单二进制，交叉编译/CI 简单，不依赖 Xcode。
- 启动更快，没有 cgo 的线程/信号复杂度。

参考实现：`lmorg/ttyphoon` 的
[`utils/global_hotkeys/macos`](https://pkg.go.dev/github.com/lmorg/ttyphoon/utils/global_hotkeys/macos)
（约 150 行，生产可用，思路一致）。我们不复用它的包（它是应用内部子包，不稳定），
而是按同样思路在自己的 adapter 里实现，接口与错误处理归我们控制。

### 2.3 已确认的硬约束

| 约束 | 影响 | 应对 |
| --- | --- | --- |
| 热键必须由**主线程**的 run loop 派发 | 主 goroutine 要被 `runtime.LockOSThread` 锁定并跑 run loop | `main` 第一行锁定；`run` 子命令内跑 `CFRunLoopRun` |
| 进程必须处于 **Aqua 图形会话** | SSH 里、非 GUI 的 launchd daemon 里注册会失败 | `doctor` 检测并给出人话错误；文档说明 |
| 系统保留组合键无法被覆盖 | 如 `Cmd+Space`、`Cmd+Tab`、`Ctrl+↑` | 文档列出；注册失败记日志并继续其他键 |
| 热键基于**虚拟键码** | 非 US 键盘布局下跟「物理位置」走 | 文档说明；键名表用 `kVK_ANSI_*` 物理键 |
| 安全输入框（密码框）会吞掉热键 | 属系统行为 | 文档说明，不试图绕过 |
| Carbon 长期 deprecation 风险 | 未来 macOS 可能移除 | 后端接口隔离，必要时切 CGEventTap |

---

## 3. 技术选型

| 领域 | 选型 | 理由 |
| --- | --- | --- |
| 语言 | Go ≥ 1.22 | 单二进制、跨架构交叉编译、`log/slog`、`slices` |
| C 互操作 | `github.com/ebitengine/purego` | 免 cgo 调 Carbon/CoreFoundation |
| 热键 | Carbon `RegisterEventHotKey`（自研 adapter） | 零权限、事件驱动、开销可忽略 |
| 应用启动 | `os/exec` 调 `/usr/bin/open -b` / `-a` | 走 LaunchServices，自动「已运行则激活」 |
| 应用发现 | 扫描 `/Applications` 等 + 解析 `Info.plist`（`howett.net/plist`） | 供 TUI 选择；不依赖 Spotlight 索引 |
| 配置格式 | TOML（`github.com/pelletier/go-toml/v2`） | 注释友好、类型清晰、错误定位好、比 YAML 少歧义 |
| CLI | `github.com/spf13/cobra` | 子命令、补全、帮助文本成熟 |
| TUI | `charmbracelet/bubbletea` + `bubbles` + `lipgloss` | 事实标准，表格/输入框现成 |
| 热重载 | `github.com/fsnotify/fsnotify`（debounce 300ms）+ `SIGHUP` | 编辑器保存时常见多次写入 |
| 日志 | 标准库 `log/slog` + 自写按大小轮转（或 `lumberjack`） | 结构化、可 grep |
| 文件锁 | `golang.org/x/sys/unix.Flock` | 单实例保护 |
| 测试 | 标准库 `testing` + 表驱动 + golden 文件 | 核心层零 OS 依赖，可 100% 单测 |
| 静态检查 | `golangci-lint`（errcheck/govet/staticcheck/revive/gosec） | CI 强制 |
| 发布 | `goreleaser` | arm64/amd64、checksums、ad-hoc 签名 |

被否掉的方案：

- **Hammerspoon / skhd / Karabiner 二次封装**：不是自己的产品，分发和配置都受制于人。
- **AppleScript `tell application to activate`**：触发 Automation 授权弹窗，慢且脆。
- **CGEventTap 全量键盘监听**：为了一个启动器索取辅助功能权限，不成比例。
- **`.app` 包 + Swift/ObjC**：违背「Go、无 GUI」的前提。
- **YAML 配置**：缩进歧义、错误信息差，TOML 更适合这种小而扁平的结构。

---

## 4. 架构

### 4.1 风格：端口-适配器（六边形）

依赖方向只有一个：`cmd` 负责装配 `app` 与 `adapter`；`app` 只依赖 `core` 与
`port`；`adapter` 实现 `port` 并只依赖 `core`。`core` 不 import 任何 OS 包。
热键、启动、配置、TUI、launchd 都是可替换的适配器，核心不认识 macOS。

```
┌─────────────────────────────────────────────────────────────┐
│ cmd/kuku (composition root: cobra, 依赖注入, 唯一 os.Exit 点) │
└───────────────┬─────────────────────────────────────────────┘
                │
   ┌────────────▼────────────┐        ┌──────────────────────┐
   │ internal/app            │  uses  │ internal/port        │
   │  Daemon / Registry      │───────▶│  HotkeyRegistrar     │
   │  Doctor / Reload        │        │  Launcher            │
   └────────────┬────────────┘        │  ConfigStore         │
                │                     │  AppCatalog          │
                ▼                     │  Clock / Notifier    │
   ┌─────────────────────────┐        └──────────┬───────────┘
   │ internal/core (纯领域)   │                   │ implemented by
   │  Chord / Binding /      │                   ▼
   │  Config / Validation    │        ┌──────────────────────┐
   └─────────────────────────┘        │ internal/adapter/... │
                                      │  hotkey/carbon       │
                                      │  launch/open         │
                                      │  config/toml         │
                                      │  tui                 │
                                      │  launchd             │
                                      └──────────────────────┘
```

### 4.2 目录结构

```
kuku-start/
├── cmd/kuku/main.go            # 锁主线程、装配依赖、执行 cobra
├── internal/
│   ├── core/                   # 纯领域：无 IO、无 cgo、无第三方 OS 依赖
│   │   ├── chord.go            # Chord{Mods,Key} + Parse/String/Canonical
│   │   ├── key.go              # 逻辑键名枚举（平台无关，可跨平台单测）
│   │   ├── binding.go          # Binding{Chord, Target, Args}
│   │   ├── target.go           # Target 联合类型：bundle id / path / url
│   │   ├── config.go           # Config 模型、默认值、Normalize
│   │   ├── validate.go         # 结构化校验错误（带行号/字段路径）
│   │   └── *_test.go
│   ├── port/                   # 消费者侧接口（小接口，按用途拆）
│   │   ├── hotkey.go
│   │   ├── launcher.go
│   │   ├── store.go
│   │   └── catalog.go
│   ├── app/
│   │   ├── daemon.go           # Run(ctx)：加载→注册→派发→重载→优雅退出
│   │   ├── registry.go         # 配置 diff → 注册/注销，失败回滚
│   │   ├── dispatch.go         # 有界队列 + 超时 + 去重 + panic 恢复
│   │   ├── doctor.go           # 环境/配置/launchd/权限/路径体检
│   │   └── *_test.go           # 全部用 fake 端口，无 OS 依赖
│   ├── adapter/
│   │   ├── hotkey/carbon/      # //go:build darwin；purego + 主 run loop
│   │   │   ├── carbon.go
│   │   │   ├── keymap.go       # core.Key ↔ kVK_* 虚拟键码 + Carbon 修饰位
│   │   │   ├── runloop.go
│   │   │   └── error.go        # OSStatus → 语义错误（冲突/会话不可用）
│   │   ├── launch/open/        # open -b/-a，context 超时，重试一次
│   │   ├── config/toml/        # 原子读写（tmp+rename）、watch、0600
│   │   ├── catalog/darwin/     # 扫描 .app、读 Info.plist、缓存
│   │   ├── tui/                # bubbletea：列表/编辑/删除/校验提示
│   │   └── launchd/            # plist 模板渲染、bootstrap/bootout
│   ├── platform/darwin/
│   │   ├── paths.go            # Application Support / Logs / socket 路径
│   │   └── lock.go             # flock 单实例
│   └── version/version.go      # ldflags 注入
├── docs/PLAN.md
├── .golangci.yml
├── Makefile                    # build/test/lint/snapshot/install
├── .goreleaser.yaml
└── .github/workflows/ci.yml    # macos-14 runner
```

规则：

- `internal/core` 的 import 只允许标准库的 `fmt/errors/strings/slices/sort` 之类。
- 适配器之间不互相 import；跨适配器协作只在 `cmd` 里装配。
- 不用包级可变全局状态（ttyphoon 的实现用了包级 registry，我们改成结构体实例）。
- 所有错误 `fmt.Errorf("...: %w", err)`；库代码不 `os.Exit`、不 `panic` 到顶层。

### 4.3 核心接口

```go
// port/hotkey.go
type Registration interface{ Close() error }

type HotkeyRegistrar interface {
    // 必须在主线程 run loop 运行期间调用；err 为语义错误（冲突/会话不可用）。
    Register(ctx context.Context, c core.Chord, fn func()) (Registration, error)
}

// port/launcher.go
type Launcher interface {
    Launch(ctx context.Context, t core.Target, args []string) error
}

// port/store.go
type ConfigStore interface {
    Load(ctx context.Context) (core.Config, error)
    Save(ctx context.Context, c core.Config) error
    Watch(ctx context.Context, changed func()) error // fsnotify + debounce
}
```

`core.Chord` 自带规范化：`Cmd+Shift+O`、`shift+cmd+o`、`⌘⇧O` 都归一成
`cmd+shift+o`，用于查重与注册。解析失败返回带位置的错误：
`bindings[2].hotkey: unknown key "foo"`。

### 4.4 运行期数据流

```
用户按键
  └─ Carbon 事件（主线程 run loop）
       └─ 共享 EventHandler：按 hotkey id 查表，非阻塞投递到队列（cap 64）
            └─ dispatcher goroutine：带 5s 超时调用 Launcher
                 └─ exec.CommandContext("open", "-b", "com.google.Chrome")
```

设计要点：

- **回调里绝不做重活**：Carbon 回调在 UI 主线程，只做 O(1) 查表 + channel send。
- **背压**：队列满时丢弃并记 warn（连按 100 下不应堆积 100 个进程）。
- **去重**：同一热键 250ms 内的重复触发合并（防抖，也防某些键盘的重复事件）。
- **超时/重试**：登录初期 LaunchServices 可能未就绪，失败后 500ms 重试一次。
- **panic 恢复**：单个 binding 的 dispatch 崩溃不能带走整个守护进程。

### 4.5 重载与失败回滚

```
配置变更 → 读取 → 解析 → 全量校验 → 计算 diff
  ├─ 新增/变更：先注册新键
  │     └─ 任一失败 → 注销本次已注册的新键，保留旧配置继续服务，日志给出冲突键
  └─ 删除：最后注销旧键
```

「先加后减、失败回滚」保证任意时刻热键集合都是可用的，不会出现
「配置写了一半 → 热键全没了」的状态。重载失败不退出进程，`doctor` 能看到原因。

### 4.6 生命周期

- `kuku run`：前台运行，日志到 stderr；launchd 用它拉起。
- 单实例：对 `~/Library/Application Support/kuku-start/daemon.lock` 加 `flock`，
  第二个实例直接退出（退出码 3）并提示。
- 退出：SIGINT/SIGTERM/SIGHUP（重载）→ 注销全部热键 → 停 run loop → 关日志。
- 启动失败（无 Aqua 会话/配置非法/单实例冲突）→ 非零退出码 + 人话错误，
  launchd 按 `KeepAlive.SuccessfulExit=false` 策略重启，日志可查。

---

## 5. 配置

路径：`~/Library/Application Support/kuku-start/config.toml`
（可用 `KUKU_CONFIG` 覆盖，便于测试与多套配置）。

```toml
version = 1

[options]
feedback       = "none"   # none | sound（afplay 系统音，无需权限）
reload_on_change = true
launch_timeout = "5s"

[[bindings]]
hotkey = "cmd+shift+o"
app    = "com.google.Chrome"        # 推荐：bundle id，应用移动/改名不受影响
args   = ["--incognito"]

[[bindings]]
hotkey = "ctrl+opt+t"
path   = "/Applications/Ghostty.app"

[[bindings]]
hotkey = "cmd+shift+g"
url    = "https://github.com"
```

规则：

- 每条 binding 必须有且仅有一个目标：`app` | `path` | `url`。
- `hotkey` 必须是「≥1 个修饰键 + 1 个主键」。
- 热键查重按规范化结果，重复即校验失败并指出两条冲突项。
- `args` 只允许配合 `app`/`path`。
- 写入用 `tmp + rename`，权限 0600；解析错误带行列号。

热键语法：

```
修饰键: cmd | ctrl | opt | shift        （大小写不敏感，⌘⌃⌥⇧ 也接受）
主键:   a-z 0-9 f1-f20
       space tab return esc delete
       left right up down home end pageup pagedown
       - = [ ] ; ' , . / \ `
```

---

## 6. 命令行与 TUI

| 命令 | 作用 | 退出码 |
| --- | --- | --- |
| `kuku init` | 生成带注释的默认配置（已存在则拒绝，`--force` 覆盖） | 0/1 |
| `kuku run` | 前台守护进程（launchd 调用） | 0/1/3 |
| `kuku list` | 表格列出热键与目标 | 0 |
| `kuku add <hotkey> --app <id>` | 追加一条并校验（可选 `--path/--url/--args`） | 0/2/4 |
| `kuku remove <hotkey>` | 删除一条 | 0/2 |
| `kuku validate` | 校验配置；`--json` 给机器读 | 0/2/4 |
| `kuku doctor` | 环境体检：配置、热键冲突试注册、launchd 状态、目标是否存在、Aqua 会话 | 0/1 |
| `kuku tui` | 编辑配置（见下） | 0/1 |
| `kuku install` | 安装/更新 LaunchAgent 并 kickstart | 0/1 |
| `kuku uninstall` | 停止并移除 LaunchAgent | 0/1 |
| `kuku version` | 版本 + commit + 构建时间 | 0 |

TUI（bubbletea）范围：

- 绑定列表（热键 / 目标 / 状态），`a` 新增、`e` 编辑、`d` 删除、`r` 重载、`q` 退出。
- 新增/编辑用文本输入热键并**实时校验**（归一化、查重、目标存在性）。
- 保存后写文件，守护进程通过 fsnotify 自行重载；TUI 不直接操作热键。

> 取舍：不做「按键捕获」。因为守护进程在跑，录制一个已存在的热键会顺带触发
> 应用启动。要做捕获，需要先给守护进程加控制通道（`pause/resume`），
> 那是 v2 的事（§12）。v1 用文本输入，简单且没有副作用。

---

## 7. 实施步骤

每个阶段都有可验收的产出，不做「大爆炸式」集成。

| # | 阶段 | 产出 | 验收标准 | 估时 |
| --- | --- | --- | --- | --- |
| 0 | 可行性 spike | `spike/` 下 100 行：注册 `cmd+shift+o` 打印日志并 `open -b com.apple.Safari` | ① Terminal 里生效 ② 临时 LaunchAgent 里生效 ③ 无任何权限弹窗 ④ 无 Dock 图标 ⑤ 注销重登后仍生效 ⑥ kill 后无残留 | 0.5d |
| 1 | 骨架 | go.mod、目录、Makefile、golangci、CI、version 注入、`kuku version/init` | `make check` 全绿；`make build` 产出 arm64 单文件 | 0.5d |
| 2 | 领域层 | Chord 解析/归一化/格式化、键码表、Config 模型、校验、TOML 读写 | 表驱动测试覆盖所有键名与错误分支；core 覆盖率 ≥ 90%；无 mac 依赖可跑 | 1d |
| 3 | 热键适配器 | Carbon adapter + run loop + OSStatus 错误映射 + fake + Registry diff/回滚 | 20 个键注册/注销循环无泄漏；冲突键返回可读错误；`go test -race` 通过 | 1d |
| 4 | 启动适配器 | `open -b/-a`、超时、重试、AppCatalog 扫描与缓存 | 未运行→启动；已运行→置前；路径不存在→可读错误 | 0.5–1d |
| 5 | 守护进程 + CLI | `run/list/add/remove/validate`、单实例、fsnotify+SIGHUP 重载、slog | 全程只用 CLI 完成增删改；改配置 1s 内生效；重载失败不影响旧键 | 1d |
| 6 | launchd + doctor | plist 渲染、install/uninstall、doctor 体检 | 重启登录后自动可用；`doctor` 能定位 5 类常见故障 | 0.5d |
| 7 | TUI | 列表/编辑/删除/校验/保存 | 新增一条 → 保存 → 立即按键可用 | 1–1.5d |
| 8 | 加固与发布 | 冲突回滚细化、文档、goreleaser、ad-hoc 签名、release CI | 干净机器按 README 5 分钟内跑起来 | 1d |

MVP = 阶段 0–6（约 4–5 人日，不含 TUI）。总工期约 6–7 人日。

建议的开发顺序理由：**先把最不确定的东西（阶段 0）钉死**，再自内向外
（core → adapter → app → cmd）。core 与 app 可以并行写测试，适配器只在
边界处被 mock，集成风险集中在前两个阶段。

---

## 8. 测试策略

| 层次 | 手段 | 说明 |
| --- | --- | --- |
| core | 表驱动 + fuzz | `Parse(String(c)) == c` 往返；非法输入不 panic；fuzz 键名解析 |
| app | fake 端口 | fake registrar 记录注册序列，断言 diff/回滚；fake launcher 断言目标与超时 |
| adapter | 接口契约测试 | 同一组用例跑 fake 与真实现（真实现用 build tag 隔离） |
| darwin 集成 | `go test -tags=integration` | 真实注册/注销若干个键，断言 OSStatus 映射；不模拟按键 |
| 手动 E2E | 清单 | 登录自启、睡眠唤醒、多 Space、全屏应用、安全输入框、冲突键、配置热重载 |
| 静态 | `go vet`、`golangci-lint`、`go test -race` | CI 强制 |
| 构建 | `CGO_ENABLED=0 go build` arm64/amd64 | 保证无 cgo 依赖 |

按键本身无法在 CI 里可靠模拟（`CGEventPost` 需要额外权限），所以
「注册成功 + 回调路由正确」用集成测试覆盖，「真的按下去了」用手动清单。

---

## 9. 风险与对策

| 风险 | 概率 | 影响 | 对策 |
| --- | --- | --- | --- |
| 无 Aqua 会话时注册失败 | 中 | 守护进程空转 | `doctor` 检测 `SSH_CONNECTION`/会话；启动即失败并给明确提示 |
| run loop 泵法不对 | 已排除 | 收不到事件 | 实测：`CFRunLoopRun` 收不到 Carbon 事件，必须 `RunApplicationEventLoop`（见 §14） |
| purego 回调在 arm64 的 ABI 细节 | 低 | 崩溃 | spike 先验证；保留 cgo 版 adapter 作为备选（同接口，build tag 切换） |
| 用户配置了系统保留键 | 高 | 该条不生效 | 注册失败仅影响该条，其余继续；`list` 标记冲突；文档列常见保留键 |
| 上游 `golang.design/x/hotkey` 已改 CGEventTap | — | 若误用会要权限 | 已规避：自研 Carbon adapter |
| Carbon 未来被移除 | 低 | 全盘失效 | 后端接口化，CGEventTap 实现可插拔（需权限，届时提示用户） |
| 应用被移动/删除 | 中 | 该热键失效 | 优先 bundle id；`doctor --check-apps` 报路径失效 |
| 登录瞬间 LaunchServices 未就绪 | 中 | 首次启动失败 | 500ms 后重试一次；仍失败记 error |
| 非 US 键盘布局 | 中 | 按字符理解会困惑 | 文档明确「按物理键位」；键名用 ANSI 物理键 |
| 配置写坏导致守护进程无键可用 | 低 | 功能全失 | 校验失败不重载、保留旧配置；`init --force` 可恢复 |

---

## 10. 安全边界

- 不提供 `shell` 动作类型。若未来要加，必须显式 `danger = true` 且不做字符串拼接。
- 只接受绝对路径或 bundle id / URL scheme 白名单（`http/https` 默认）。
- 配置文件 0600；日志不打印完整命令以外的敏感信息（本来也没有）。
- 不对 `open` 的 stderr 做 shell 解释，原样写日志。
- launchd plist 由程序生成，路径做 XML 转义。

---

## 11. 发布与签名

- `goreleaser`：`darwin/arm64` + `darwin/amd64`，tar.gz，SHA256。
- 构建后 `codesign -s - --force`（ad-hoc）。个人使用足够；
  分发才需要 Developer ID + notarization，属于 v2。
- 安装位置：`~/Library/Application Support/kuku-start/bin/kuku`（无需 sudo），
  README 建议软链到 `~/.local/bin`。
- 卸载：`kuku uninstall` + 删目录；README 给一行清理命令。

---

## 12. v2 候选（不在本次范围）

1. 控制通道：Unix socket，支持 `status` / `pause` / `resume` / `reload`，
   让 TUI 能安全录制热键，也让 `kuku status` 成为可能。
2. 按键序列（`cmd+k cmd+t`）与裸键——需要 CGEventTap，需处理权限与超时。
3. 菜单栏图标（`.app` 包装，`LSUIElement`）。
4. 按前台应用切换的上下文热键。
5. 唤醒后重新注册（NSWorkspace `didWakeNotification`）。
6. 配置迁移（`version` 字段已预留）。
7. 导入/导出、模板（"开发模式"一键切一组键）。

---

## 13. 验收清单（v1 Done）

- [ ] 干净机器：`make build && ./kuku init && ./kuku install` 后按键即用。
- [ ] 全程无隐私权限弹窗。
- [ ] 应用未运行→启动；已运行→切到前台（含全屏/Space）。
- [ ] 改配置文件 1s 内生效；写坏配置不影响已生效的热键。
- [ ] 重复热键、非法键名、失效路径均在保存前被拦住，错误信息可定位。
- [ ] `kuku doctor` 覆盖：配置、冲突、launchd、目标存在性、会话。
- [ ] 退出/重启/注销登录后行为符合预期，无僵尸进程。
- [ ] `go test -race ./...`、`golangci-lint run`、CI 全绿。
- [ ] CGO_ENABLED=0 构建通过，二进制 < 10MB。

---

## 14. 实施记录（阶段 0–6 已完成）

### 14.1 阶段 0 实测结论

用 cgo 版 spike（已删除）在 macOS 14.8.9 / arm64 上验证：

1. `RegisterEventHotKey(kVK_ANSI_O, cmdKey|shiftKey)` 返回 `0`，**无任何授权弹窗**。
2. `InstallEventHandler` + `SendEventToEventTarget` 同步派发，handler 能拿到
   `EventHotKeyID`。
3. **`CFRunLoopRunInMode` 不会派发 Carbon 主事件队列**：`PostEventToQueue` 成功
   （OSStatus 0）但 handler 不触发（count=0）。
4. `RunApplicationEventLoop` 能派发同一事件（count=1），且可用
   `CFRunLoopTimer` + `QuitApplicationEventLoop` 退出。该符号在 64 位 SDK 头文件
   中被 `#if !__LP64__` 隐藏，但 HIToolbox 里存在，purego `dlsym` 可直接调用。
5. `EventHotKeyID` 是 8 字节同构结构体，arm64/amd64 都按值走一个整数寄存器；
   purego 无结构体按值传参，打包成 `uint64(signature) | uint64(id)<<32` 即可。
6. 注册测试 `TestRegisterUnregister` 已纳入常规测试（真实注册后立即注销）。

真实物理按键无法在 CI 中模拟（`CGEventPost` 需要额外授权），留作人工验收。

### 14.2 与计划的偏差

- **冲突检测**：`RegisterEventHotKey` 默认非独占；只有双方都用
  `kEventHotKeyExclusive` 时才会返回 `eventHotKeyExistsErr`。因此与其他热键工具
  的组合键冲突表现为"两边都触发"，无法在启动时探测。`doctor` 的探针只能验证
  "macOS 接受该组合键"，不能证明没有别的应用在监听。
- **新增 `$KUKU_HOME`**：把所有状态（配置、锁、日志、plist、二进制）收进一个目录，
  便于测试与便携使用；默认仍是标准 Library 路径。
- **反馈音**：`options.feedback = "sound"` 用 `afplay` 播放系统音，无权限成本。
- **TUI**：延后到下一阶段；守卫逻辑（暂停守护进程再录制热键）需要控制通道，
  不适合在 v1 里硬塞。

### 14.3 已实现

| 模块 | 状态 |
| --- | --- |
| core（Chord/Key/Target/Config/校验） | 完成，单测覆盖解析、往返、错误分支 |
| Carbon adapter（purego + 主事件循环） | 完成，含真实注册集成测试 |
| config/toml（解码、校验、原子写、fsnotify） | 完成 |
| launch/open（`-b` `-a` url、超时、重试、错误带 stderr） | 完成 |
| app.Daemon（注册、派发、去重、重载回滚、优雅关闭） | 完成，race 测试通过 |
| app.Doctor（配置/目标/会话/launchd/热键探针） | 完成 |
| launchd（plist 渲染、bootstrap/bootout、status） | 完成 |
| catalog（扫描 .app、Info.plist、符号链接） | 完成 |
| CLI（init/list/add/remove/validate/run/doctor/install/uninstall/version） | 完成 |
| 控制通道（Unix socket + JSON，LOCAL_PEERCRED 校验） | 完成 |
| CLI status/reload/pause/resume | 完成 |
| TUI（bubbletea：列表/表单/删除/重载） | 完成 |
| Makefile / golangci / CI / goreleaser | 完成 |

端到端冒烟（`.scratch/`，`KUKU_HOME` 隔离）：init → add → list → validate →
doctor → run → 修改配置触发重载 → SIGTERM 退出，全部符合预期。

### 14.4 阶段 7 记录（控制通道 + TUI）

- 控制通道：`$KUKU_HOME/run.sock`，一连接一请求的 JSON，socket 0600，
  `LOCAL_PEERCRED` 校验同 UID；监听失败只 warn，不影响热键。
- `pause` 在 `handle` 入口短路，`status` 返回每条绑定是否注册成功（含失败原因）。
- **重载语义调整**：原计划的"任一新增失败即整体回滚"会让一条永久冲突的绑定
  阻塞所有后续编辑。改为逐条应用：失败项记录在 `failed` 并在 status 中显示，
  其余照常生效；只有配置本身不合法才不动任何绑定。
- TUI 用 textinput 而非按键捕获：终端收不到 `⌘` 修饰键，录制需要 CGEventTap
  与辅助功能授权，与零授权目标冲突；`pause/resume` 仍保留给脚本与未来录制。
- TUI 目标类型按值推断（绝对路径 / http(s) / bundle id），保存前用 core 校验。

### 14.5 待办

- 人工按一次真实热键，确认 Carbon 回调在 launchd 场景下同样送达。
- TUI 按键录制（依赖授权或终端支持 ⌘）。
- 唤醒后重新注册（NSWorkspace didWake）。
