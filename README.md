# kuku-start

macOS / Windows（实验性）全局热键启动器：按下 `⌘⇧O` 打开 Safari，`⌃⌥T` 打开终端。
无 GUI、不需要辅助功能授权，TOML 配置，可选用 TUI 编辑。

## 环境要求

- macOS 13+，或 Windows 10+（实验性，尚未真机验证）
- 从源码构建需要 Go 1.26+、git；macOS 还需要 make（Command Line Tools），Windows 用 PowerShell

## 安装

### macOS

前置：Go 1.26+、git、make（Command Line Tools）。不需要 sudo。

```bash
git clone https://github.com/Lime65/kuku-start.git && cd kuku-start
make setup
kuku tui
```

`make setup` 会构建并一次性完成：

- 配置不存在时创建默认配置（已有的绝不覆盖）；
- 把二进制装到 `~/Library/Application Support/kuku-start/bin/`，注册登录自启；
- 把 `kuku` 软链进 `PATH` 里可写的目录（`/opt/homebrew/bin`、`/usr/local/bin`、`~/.local/bin`、`~/bin`）；
- 一个可写目录都没有时，打印一条 `sudo ln -sf ...` 让你自己决定。

最后一条 `kuku tui` 用来加第一条热键；也可以直接用命令：

```bash
kuku add cmd+shift+o --app com.apple.Safari
```

检查：

```bash
kuku status
kuku doctor
```

### 从 Release 安装（macOS）

不想装 Go 的话，直接下载对应架构的包（Apple Silicon 用 `arm64`，Intel 用 `amd64`）：

```bash
tar -xzf kuku-start_*_darwin_arm64.tar.gz
./kuku install
```

从浏览器下载的包会带 quarantine 标记，首次运行如果提示"无法验证开发者"：

```bash
xattr -d com.apple.quarantine ./kuku
```

### Windows（实验性）

前置：Windows 10+、Go 1.26+、git。全程普通用户权限，不需要管理员。

```powershell
git clone https://github.com/Lime65/kuku-start.git
cd kuku-start
.\setup.ps1
```

`setup.ps1` 会构建并安装：编译 `bin\kuku.exe`，复制到
`%APPDATA%\kuku-start\bin\kuku.exe`，写
`HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 自启，把该目录加进用户 `PATH`，
并在后台启动守护进程（输出写到 `%LOCALAPPDATA%\kuku-start\logs\daemon.log`）。

不想用脚本就手动两步：

```powershell
go build -o bin\kuku.exe .\cmd\kuku
.\bin\kuku.exe install
```

**装完要新开一个终端**（PATH 是安装时改的），然后常用命令和 macOS 一样：

```powershell
kuku add ctrl+shift+o --path "C:\Program Files\App\App.exe"
kuku add ctrl+shift+g --url https://github.com
kuku list
kuku validate
kuku doctor
kuku tui
```

文件位置：

| 内容 | 路径 |
| --- | --- |
| 配置 | `%APPDATA%\kuku-start\config.toml` |
| 日志 | `%LOCALAPPDATA%\kuku-start\logs\daemon.log` |
| 二进制 | `%APPDATA%\kuku-start\bin\kuku.exe` |
| 自启 | `HKCU\...\CurrentVersion\Run` 下的 `kuku-start` |

Windows 与 macOS 的差异：

- 没有 bundle id，用 `--path` 指向 `.exe` 或 `.lnk`；`--app` 会直接报错；
- 配置里的 `cmd` 映射为 Win 键，`ctrl` / `opt` / `shift` 不变；
- `status` / `reload` / `pause` / `resume` 暂未实现（改配置仍会自动重载）；
- 热键冲突会直接报错（`RegisterHotKey` 返回 1409），比 macOS 好定位；
- 尚未在真机验证，遇到问题欢迎提 issue。

## 使用

### 命令

| 命令 | 说明 |
| --- | --- |
| `kuku init [--force]` | 创建默认配置 |
| `kuku add <hotkey> --app <id>` | 新增绑定（也支持 `--path` / `--url` / `--arg`） |
| `kuku remove <hotkey>` | 删除绑定 |
| `kuku list` | 列出热键 |
| `kuku validate [--json]` | 校验配置 |
| `kuku run` | 前台运行守护进程 |
| `kuku status [--json]` | 查看运行状态和每条绑定是否生效 |
| `kuku reload` | 让守护进程重读配置 |
| `kuku pause` / `kuku resume` | 暂停 / 恢复热键派发 |
| `kuku tui` | 终端 UI 编辑绑定 |
| `kuku doctor` | 环境体检 |
| `kuku install [--dry-run]` | 初始化配置、安装自启、把 `kuku` 加进 `PATH` |
| `kuku uninstall` | 移除自启和 `PATH` 项 |
| `kuku version` | 版本信息 |

> `status` / `reload` / `pause` / `resume` 目前仅 macOS 可用；Windows 下改配置仍会自动重载。

### 配置

默认路径：macOS 是 `~/Library/Application Support/kuku-start/config.toml`，
Windows 是 `%APPDATA%\kuku-start\config.toml`。
可用 `--config <path>` 或 `KUKU_CONFIG` 覆盖。保存后守护进程自动重载。

```toml
version = 1

[options]
feedback = "none"          # none | sound（启动时播放系统音）
reload_on_change = true
launch_timeout = "5s"

[[bindings]]
hotkey = "cmd+shift+o"
app = "com.apple.Safari"   # bundle id，推荐

[[bindings]]
hotkey = "ctrl+opt+t"
path = "/Applications/Ghostty.app"

[[bindings]]
hotkey = "cmd+shift+g"
url = "https://github.com"
```

### 热键写法

`修饰键+修饰键+主键`，至少一个修饰键。

- 修饰键：`cmd` `ctrl` `opt` `shift`（也接受 `⌘` `⌃` `⌥` `⇧`）
- 主键：`a`–`z`、`0`–`9`、`f1`–`f20`、`space`、`return`、`esc`、`tab`、
  `delete`、方向键、`home`、`end`、`pageup`、`pagedown`、`minus`、`equal`、
  `leftbracket`、`rightbracket`、`semicolon`、`quote`、`comma`、`period`、
  `slash`、`backslash`、`grave`

### 目标写法

```bash
kuku add cmd+shift+o --app com.apple.Safari          # bundle id（推荐）
kuku add ctrl+opt+t --path /Applications/Ghostty.app # .app 绝对路径
kuku add cmd+shift+g --url https://github.com        # http(s) URL
kuku add cmd+shift+c --app com.google.Chrome --arg --incognito
```

### TUI

```bash
kuku tui
```

| 按键 | 作用 |
| --- | --- |
| `↑` `↓` / `j` `k` | 移动选择 |
| `a` | 新增 |
| `e` / `Enter` | 编辑 |
| `d` | 删除（`y` 确认） |
| `r` | 让守护进程重载 |
| `?` | 帮助 |
| `q` | 退出 |

表单填三项：热键、目标、可选参数。目标类型自动推断：`/` 开头是 `.app` 路径，
`http(s)://` 开头是 URL，其余是 bundle id。

## 卸载

macOS：

```bash
kuku uninstall
rm -rf "$HOME/Library/Application Support/kuku-start" "$HOME/Library/Logs/kuku-start"
```

Windows：

```powershell
kuku uninstall
Remove-Item -Recurse -Force "$env:APPDATA\kuku-start", "$env:LOCALAPPDATA\kuku-start" -ErrorAction SilentlyContinue
```

`kuku uninstall` 会移除自启和 `PATH` 项；配置、日志和二进制由第二条命令清理。

## 注意

- 不需要任何隐私权限。
- 系统保留组合键（`⌘Space`、`⌘Tab`、`⌃↑` 等）无法覆盖。
- 热键按物理键位匹配，非 US 布局请按位置理解。
- 密码输入框期间系统不派发热键。
- 与其它热键工具使用同一组合键时，两边都会触发。
