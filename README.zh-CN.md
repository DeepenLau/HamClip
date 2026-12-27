<div align="center">

# HamClip

**复制过的内容，一个快捷键就能找回来。**<br>
开源剪贴板管理器，历史记录只存在你自己的电脑上。

[![TestFlight：macOS 测试版](https://img.shields.io/badge/TestFlight-macOS%20%E6%B5%8B%E8%AF%95%E7%89%88-0D96F6.svg)](https://testflight.apple.com/join/SgCCxzg9)
![Windows：即将推出](https://img.shields.io/badge/Windows-%E5%8D%B3%E5%B0%86%E6%8E%A8%E5%87%BA-lightgrey.svg)
[![许可证：GPLv3 / 商业双许可](https://img.shields.io/badge/license-GPLv3%20%2F%20%E5%95%86%E4%B8%9A%E5%8F%8C%E8%AE%B8%E5%8F%AF-blue.svg)](LICENSE)

[English](README.md) · **简体中文**

[**试用 macOS 测试版**](https://testflight.apple.com/join/SgCCxzg9) · [官网](https://hamclip.deepen.dev) · [功能](#功能) · [快捷键](#快捷键) · [隐私](#隐私) · [从源码构建](#从源码构建)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-dark.png">
  <img alt="HamClip 面板：一排卡片，内容有文本、代码、图片、链接和颜色" src="docs/images/panel-light.png">
</picture>

</div>

按 `⇧⌘V`，复制过的内容会以一排卡片出现在屏幕底部。选中一张，HamClip 就把它粘贴到你正在用的应用里，那个应用始终不会失去焦点。

> [!NOTE]
> **开源与发行说明**：HamClip 核心源码在 GitHub 公开（采用 [GPLv3 + 商业双许可](LICENSE)），开发者可按协议自由审计与自行编译完整无限制版本。官网（[hamclip.deepen.dev](https://hamclip.deepen.dev)）与 GitHub Releases 提供的官方预编译安装包为商业发行版，包含官方签名与公证、内置签名自动更新、7 天免费试用以及 $9.9 一次性买断（最多 3 台个人 macOS/Windows 设备，支持 14 天退款，联系 `support@deepen.dev`）。Mac App Store 版通过 Apple StoreKit 独立销售，官网/Releases 版与 Mac App Store 版付费权益互不相通，但同一台 Mac 上两版本共用本机剪贴板历史目录。

## 安装

**macOS 14 及以上。** 测试版在 TestFlight 上免费提供。

1. 从 App Store 安装苹果的 [TestFlight](https://apps.apple.com/app/testflight/id899247664)。
2. 打开 [HamClip 测试版](https://testflight.apple.com/join/SgCCxzg9)，点**安装**。
3. 随便复制点什么，再按 `⇧⌘V`。

第一次选择卡片时，HamClip 会请求允许它替你粘贴。不允许也能用，只是选中卡片后内容只会复制到剪贴板，要自己粘贴。

<details>
<summary>这项权限在 macOS 的哪里</summary>

打开**系统设置**，进入**隐私与安全性**。列表的名称随 macOS 版本不同：

| macOS | 列表 |
|---|---|
| 14 到 26 | **辅助功能** |
| 27 | **设备控制和数据访问** |
| 27.3 及以上 | 英文名为 **System & App Protection Override** |

如果只想复制、不要自动粘贴，在 HamClip 设置里关掉**直接粘贴**。

</details>

**Windows 10 或 11。** 即将推出。Windows 版可以编译，但还没有人在真机上测试过。你可以[从源码构建](#从源码构建)。

## 功能

**粘贴**

- **直接粘贴。** 按 `Return` 粘贴选中的卡片，或按数字粘贴前九张中的一张。格式可以保留，也可以去掉。
- **粘贴队列。** 把几条内容排好，再按平时的粘贴键，按一次贴一条。可以调整顺序，也可以一次全部粘贴。

**查找**

- **各种内容都能存。** 历史里可以有文本、富文本、链接、图片、文件和颜色。默认保留一个月，可以改成一天到永久。
- **全文搜索。** 支持中文、日文和韩文，可以按类型、来源应用、日期和收藏夹筛选。
- **图片里的文字。** 搜图片里的字就能找到图片，还能把这些字存成新条目。

**整理**

- **收藏夹。** 存放常用的内容。清空历史或历史过期时，它们不受影响。
- **锁定收藏夹。** 锁定后隐藏，用触控 ID、Windows Hello 或密码解锁才显示。
- **预览和编辑。** 按 `Space` 查看条目，然后可以编辑文字或旋转图片。

**配合系统**

- **和其他应用配合。** 可以把卡片拖出去，通过 macOS 共享菜单发送，或在“快捷指令”里使用 HamClip 的操作。
- **外观和语言。** 支持浅色和深色外观、英文和简体中文，快捷键可以修改。

<div align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-dark.png">
  <img alt="设置窗口，选项上方有实时预览" src="docs/images/settings-light.png" width="720">
</picture>
</div>

## 快捷键

| 操作 | macOS | Windows |
|---|---|---|
| 显示或隐藏面板 \* | `⇧⌘V` | `Ctrl+Shift+V` |
| 粘贴选中的卡片 | `Return` | `Enter` |
| 以纯文本粘贴 \* | `⇧Return` | `Shift+Enter` |
| 粘贴前九张卡片中的一张 \* | `⌘1` – `⌘9` | `Ctrl+1` – `Ctrl+9` |
| 开启或关闭粘贴队列 \* | `⇧⌘C` | `Ctrl+Shift+C` |
| 搜索 | `⌘F` | `Ctrl+F` |
| 预览 | `Space` | `Space` |

<details>
<summary>其他快捷键</summary>

| 操作 | macOS | Windows |
|---|---|---|
| 粘贴队列里的下一条 | `⌘V` | `Ctrl+V` |
| 粘贴整个队列 | `⌃⌥⌘V` | `Ctrl+Alt+Shift+V` |
| 只复制，不粘贴 | `⌘C` | `Ctrl+C` |
| 上一个或下一个收藏夹 \* | `⌘←` / `⌘→` | `Ctrl+←` / `Ctrl+→` |
| 扩大选择范围 | `⇧←` / `⇧→` | `Shift+←` / `Shift+→` |
| 编辑 | `⌘E` | `Ctrl+E` |
| 重命名 | `⌘R` | `Ctrl+R` |
| 新建文本条目 | `⌘N` | `Ctrl+N` |
| 打开链接或文件 | `⌘O` | `Ctrl+O` |
| 立即锁定收藏夹 | `⇧⌘L` | `Ctrl+Shift+L` |
| 删除、撤销 | `Delete`、`⌘Z` | `Delete`、`Ctrl+Z` |

</details>

\* 可以在设置里修改。设置里还能另外指定一个暂停记录的快捷键。

## 隐私

- **历史只存在你的电脑上。** 没有账号，没有统计，没有同步。
- **联网请求极简。** HamClip 仅为复制的链接抓取标题和预览图，以及检查更新，两项均可关闭。官网与 Windows 商业发行版在首次输入激活码或移除设备授权时会联网校验一次，之后本地离线验签，日常 0 联网；源码自编版与 Mac App Store 版不访问激活服务器，App Store 与 TestFlight 版的更新由 Apple 托管。
- **跳过密码。** 密码管理器标为机密或临时的内容不会记录。你也可以排除任何应用。
- **共享屏幕时看不到面板。** 截图和录屏里也没有它，除非你允许。
- **文字识别在本机完成。** 用的是 macOS 和 Windows 自带的功能。

> [!IMPORTANT]
> 历史记录是一个 SQLite 数据库，没有加密。锁定收藏夹后，它不会出现在面板、搜索和“快捷指令”里，但能读取数据库文件的人仍然能读到其中的内容。在 macOS 15 及以上，已签名的版本会把文件放在其他应用读不到的位置。未签名的版本、macOS 14 和 Windows 没有这层保护。

## 从源码构建

需要 [Go](https://go.dev/dl/) 1.27.3 或更高版本，不需要 C 编译器。

**macOS**

```bash
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
./scripts/release-macos.sh --unsigned
open dist/macos
```

把 `HamClip.app` 拖到“应用程序”里再打开。macOS 的粘贴权限和应用签名绑定，所以每次重新构建未签名版本后都要再授权一次。“快捷指令”的操作需要完整安装 Xcode 才能构建。没有 Xcode 时，脚本会给出警告并跳过这部分。

**Windows**

```powershell
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o HamClip.exe ./cmd/hamclip
.\HamClip.exe
```

## 开发

HamClip 用纯 Go 编写，不使用 cgo。界面由 [MyGo](https://github.com/egoist/mygo) 在 GPU 上绘制，存储使用 [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) 和 FTS5。

```bash
export CGO_ENABLED=0
go run ./cmd/hamclip   # 从源码运行
go test ./...            # 运行测试
go vet ./...
GOOS=windows go build -o /dev/null ./cmd/hamclip   # 检查 Windows 版能否编译
```

HamClip 同时只能运行一份，所以要先退出已安装的版本。把 `HAMCLIP_DATA_DIR` 设为一个临时文件夹，测试时就不会动到你真实的历史记录。

| 路径 | 内容 |
|---|---|
| `cmd/hamclip` | 社区自编入口（完整无付费限制） |
| `pkg/hamclip` | 中性扩展门面（`Options` 与能力钩子，零值默认无限制） |
| `internal/domain` | 核心类型和状态逻辑，不依赖界面 |
| `internal/storage` | SQLite、搜索索引和文件存储，不依赖界面 |
| `internal/app` | 剪贴板记录、粘贴、链接预览和设置 |
| `internal/platform` | macOS 和 Windows 系统调用 |
| `internal/ui` | 面板、设置、新手引导和翻译 |
| `packaging` | macOS 权限声明，以及“快捷指令”操作用的 Swift 库 |
| `scripts` | 发布、本机安装和性能测试脚本 |
| `website` | 官网 hamclip.deepen.dev |

架构和数据库设计见[技术设计文档](docs/tech-design-p0.md)。

## 路线图

- 第一个 macOS 正式版
- 在 Windows 真机上测试
- 通过你自己的 iCloud 在多台 Mac 之间同步，默认关闭，由你开启

以后可能会做 iOS 版。Windows 版只在单机使用，不做同步。

## 参与贡献

欢迎反馈问题和提交 PR。提交 PR 前请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。所有外部 PR 在合并前都必须签署 [CONTRIBUTING.md](CONTRIBUTING.md) 中的贡献者许可协议（CLA）。

发现安全问题请通过[私密报告表单](https://github.com/DeepenLau/HamClip/security/advisories/new)告诉我们，不要开公开的 issue。

## 许可证与商标

- 源代码：[GNU GPLv3 + 商业双许可](LICENSE)
- 品牌名称与原创视觉资产：[TRADEMARKS.md](TRADEMARKS.md)
