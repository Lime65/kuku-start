# kuku-start

macOS 全局热键启动器：按下 `⌘⇧O` 打开 Safari，`⌃⌥T` 打开终端。
无 GUI、不需要辅助功能授权，TOML 配置，可选用 TUI 编辑。

## 环境要求

- macOS 13+
- 从源码构建需要 Go 1.26+

## 安装

```bash
git clone https://github.com/Lime65/kuku-start.git
cd kuku-start
make build
sudo make install          # 装到 /usr/local/bin/kuku
```

不想用 sudo：

```bash
make install PREFIX=$HOME/.local
export PATH="$HOME/.local/bin:$PATH"   # 建议写进 ~/.zshrc
```

初始化并添加第一条热键：

```bash
kuku init
kuku add cmd+shift+o --app com.apple.Safari
```

前台试运行（保持终端开着）：

```bash
kuku run
```

按一次 `⌘⇧O`，Safari 会启动或切到前台。确认可用后 `Ctrl-C` 停掉，装成登录自启：

```bash
kuku install
kuku status
```

> `make install` 把二进制放进 `PATH`，让你能直接敲 `kuku`；
> `kuku install` 安装 LaunchAgent，让守护进程登录后自动运行。两者互不替代。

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
| `kuku install [--dry-run]` | 安装登录自启 |
| `kuku uninstall` | 移除登录自启 |
| `kuku version` | 版本信息 |

### 配置

默认路径 `~/Library/Application Support/kuku-start/config.toml`，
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

```bash
kuku uninstall                                        # 移除自启
sudo make uninstall                                   # 移除 /usr/local/bin/kuku
# 卸载到 ~/.local 的用：make uninstall PREFIX=$HOME/.local
rm -rf "$HOME/Library/Application Support/kuku-start" "$HOME/Library/Logs/kuku-start"
```

## 注意

- 不需要任何隐私权限。
- 系统保留组合键（`⌘Space`、`⌘Tab`、`⌃↑` 等）无法覆盖。
- 热键按物理键位匹配，非 US 布局请按位置理解。
- 密码输入框期间系统不派发热键。
- 与其它热键工具使用同一组合键时，两边都会触发。
