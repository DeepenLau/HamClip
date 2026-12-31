<div align="center">

<img src="website/img/icon.png" width="96" height="96" alt="HamClip 应用图标" />

# HamClip

**复制过的内容，一个快捷键就能找回来。**<br>
纯 Go 编写、本地优先的开源剪贴板管理器。

[English](README.md) · [简体中文](README.zh-CN.md)

<p>
  <a href="https://testflight.apple.com/join/SgCCxzg9"><img src="https://img.shields.io/badge/TestFlight-macOS%20%E6%B5%8B%E8%AF%95%E7%89%88-2563EB?style=flat-square&logo=apple&logoColor=white" alt="TestFlight macOS 测试版" /></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-1E293B?style=flat-square" alt="macOS 14+" />
  <img src="https://img.shields.io/badge/Windows-%E5%8D%B3%E5%B0%86%E6%8E%A8%E5%87%BA-64748B?style=flat-square" alt="Windows 即将推出" />
  <img src="https://img.shields.io/badge/Go-%E7%BA%AF%20Go%20%C2%B7%20%E9%9B%B6%20CGO-00ADD8?style=flat-square&logo=go&logoColor=white" alt="纯 Go 零 CGO" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/%E8%AE%B8%E5%8F%AF%E8%AF%81-GPLv3%20%2F%20%E5%95%86%E4%B8%9A%E5%8F%8C%E8%AE%B8%E5%8F%AF-0F766E?style=flat-square" alt="许可证 GPLv3 / 商业双许可" /></a>
</p>

<p>
  <a href="https://testflight.apple.com/join/SgCCxzg9"><strong>试用 macOS 测试版</strong></a> ·
  <a href="https://hamclip.deepen.dev">官网</a> ·
  <a href="#横竖屏布局">横竖屏布局</a> ·
  <a href="#功能特性">功能特性</a> ·
  <a href="#版本对比">版本对比</a> ·
  <a href="#快捷键">快捷键</a> ·
  <a href="#隐私与安全">隐私与安全</a> ·
  <a href="#从源码构建">从源码构建</a>
</p>

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-dark.png" />
  <img src="docs/images/panel-light.png" alt="HamClip 面板：一排卡片，展示文本、代码、图片、链接和颜色条目" width="900" />
</picture>

<p><sub>按下 <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd> 呼出底部卡片条或竖屏列表。选中卡片直接粘贴到当前应用，全程不抢焦点。</sub></p>

</div>

---

> [!NOTE]
> HamClip 核心源码以 [GNU GPLv3 + 商业双许可](LICENSE) 在 GitHub 公开。从本仓库源码构建即可免费使用全部功能，无付费墙、无账号要求。官网（[hamclip.deepen.dev](https://hamclip.deepen.dev)）、GitHub Releases 与 Mac App Store 提供的官方签名预编译版本用于支持项目持续开发与维护。

## 版本对比

> **元旦限时优惠（2027 年 1 月 1 日至 7 日）**：在 [hamclip.deepen.dev](https://hamclip.deepen.dev) 购买 HamClip Plus 半价，$4.95（原价 $9.9），折扣码 `NEWYEAR2027`。北京时间 1 月 8 日 08:00 截止。

| 版本 | 价格 | 签名与更新 | 说明 |
| :--- | :--- | :--- | :--- |
| **源码自编版**<br><sub>本仓库直接编译</sub> | **免费** | 自行构建，无自动更新 | 按 GPLv3 协议编译，完整无限制，零联网激活校验 |
| **官网 / GitHub Releases**<br><sub>官方直发商业版</sub> | **7 天免费试用**<br>$9.9 一次性买断 | macOS 官方 Developer ID 签名公证，内置签名自动更新 | 最多 3 台个人 macOS/Windows 设备，含 v2.0 之前的全部更新，激活后使用授权无需联网，14 天全额退款（`support@deepen.dev`） |
| **Mac App Store**<br><sub>官方商店版</sub> | **独立销售**<br>Apple StoreKit 买断 | 由 Apple 签名并托管更新 | 当前在 TestFlight 免费公测 macOS 测试版 |

> 官网 / GitHub Releases 版与 Mac App Store 版的付费权益互不相通。同一台 Mac 上，两个版本共用本机剪贴板历史目录。

## 横竖屏布局

除了默认的底部横屏卡片条，还可一键切换为三种竖屏样式，贴近光标位置快速检索与粘贴。

<table>
  <tr>
    <td width="27%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-cards-dark.png" />
        <img src="docs/images/panel-vertical-cards-light.png" alt="HamClip 竖屏卡片流布局" />
      </picture>
      <p><strong>卡片流</strong><br><sub>完整内容纵向卡片</sub></p>
    </td>
    <td width="47%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-split-dark.png" />
        <img src="docs/images/panel-vertical-split-light.png" alt="HamClip 竖屏分栏预览布局" />
      </picture>
      <p><strong>分栏预览</strong><br><sub>左侧紧凑列表，右侧实时预览</sub></p>
    </td>
    <td width="26%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-accordion-dark.png" />
        <img src="docs/images/panel-vertical-accordion-light.png" alt="HamClip 竖屏焦点展开布局" />
      </picture>
      <p><strong>焦点展开</strong><br><sub>紧凑列表，选中项就地展开</sub></p>
    </td>
  </tr>
</table>

## 功能特性

<table>
  <tr>
    <td width="50%" valign="top">
      <h3>顺手粘贴</h3>
      <ul>
        <li><strong>直接粘贴。</strong>按 <kbd>Return</kbd> 粘贴选中卡片，或按 <kbd>⌘</kbd> <kbd>1</kbd> 到 <kbd>⌘</kbd> <kbd>9</kbd> 速贴前九条，支持保留格式或纯文本粘贴。</li>
        <li><strong>粘贴队列。</strong>把多条内容排成队列，按平时粘贴键一次贴一条，也可以调整顺序或一次性全部粘贴。</li>
      </ul>
    </td>
    <td width="50%" valign="top">
      <h3>毫秒级检索</h3>
      <ul>
        <li><strong>六类内容全覆盖。</strong>文本、富文本、链接、图片、文件和颜色。默认保留一个月，可设为一天到永久。</li>
        <li><strong>中日韩全文检索与图片 OCR。</strong>基于 SQLite FTS5，支持按类型、来源应用、日期和收藏夹筛选，并可本机识别搜索图片中的文字。</li>
      </ul>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h3>清晰整理</h3>
      <ul>
        <li><strong>收藏夹。</strong>固定常用片段，清空历史或记录超期时不受影响。</li>
        <li><strong>锁定收藏夹。</strong>隐藏敏感收藏夹，用触控 ID、Windows Hello 或密码解锁后才显示。</li>
        <li><strong>快速预览与编辑。</strong>按 <kbd>Space</kbd> 预览条目，直接编辑文字或旋转图片。</li>
      </ul>
    </td>
    <td width="50%" valign="top">
      <h3>多布局与系统融合</h3>
      <ul>
        <li><strong>横屏与竖屏布局。</strong>支持底部横屏卡片条，也可切为竖屏，提供<strong>卡片流</strong>、<strong>分栏预览</strong>和<strong>焦点展开</strong>三种样式。</li>
        <li><strong>融入系统工作流。</strong>支持卡片拖出、macOS 共享菜单，以及系统“快捷指令”操作。</li>
        <li><strong>原生质感。</strong>GPU 原生绘制，支持浅色与深色外观、中英文切换和自定义快捷键。</li>
      </ul>
    </td>
  </tr>
</table>

<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-dark.png" />
        <img src="docs/images/settings-light.png" alt="HamClip 常规设置窗口与横屏实时预览" />
      </picture>
      <p><sub>常规设置与底部横屏实时预览</sub></p>
    </td>
    <td width="50%" align="center" valign="top">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-layout-dark.png" />
        <img src="docs/images/settings-layout-light.png" alt="HamClip 布局设置窗口与竖屏分栏实时预览" />
      </picture>
      <p><sub>布局设置与贴近光标的竖屏实时预览</sub></p>
    </td>
  </tr>
</table>

## 安装

### macOS 14 及以上（TestFlight 测试版）

1. 从 App Store 安装苹果的 [TestFlight](https://apps.apple.com/app/testflight/id899247664)。
2. 打开 [HamClip 测试版](https://testflight.apple.com/join/SgCCxzg9)，点**安装**。
3. 随便复制一点内容，按下 <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd>。

第一次选择卡片粘贴时，HamClip 会请求 macOS 粘贴权限。不授予也能正常使用，选中卡片后会复制到剪贴板，由你手动粘贴。

<details>
<summary>这项权限在 macOS 的哪里</summary>

<br />

打开**系统设置** > **隐私与安全性**，列表名称随 macOS 版本不同：

| macOS | 权限列表 |
| :--- | :--- |
| 14 到 26 | **辅助功能** |
| 27 | **设备控制和数据访问** |
| 27.3 及以上 | 英文名为 **System & App Protection Override** |

如果只想复制、不要自动粘贴，在 HamClip 设置里关掉**直接粘贴**即可。

</details>

### Windows 10 或 11

即将推出。Windows 版已支持零 CGO 编译，目前待真机实测验证。你现在就可以[从源码构建](#从源码构建)。

## 快捷键

| 操作 | macOS | Windows |
| :--- | :--- | :--- |
| 显示或隐藏面板 \* | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>V</kbd> |
| 粘贴选中卡片 | <kbd>Return</kbd> | <kbd>Enter</kbd> |
| 纯文本粘贴 \* | <kbd>⇧</kbd> <kbd>Return</kbd> | <kbd>Shift</kbd> <kbd>Enter</kbd> |
| 快速粘贴前九条 \* | <kbd>⌘</kbd> <kbd>1</kbd> .. <kbd>⌘</kbd> <kbd>9</kbd> | <kbd>Ctrl</kbd> <kbd>1</kbd> .. <kbd>Ctrl</kbd> <kbd>9</kbd> |
| 开启或关闭粘贴队列 \* | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>C</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>C</kbd> |
| 搜索 | <kbd>⌘</kbd> <kbd>F</kbd> | <kbd>Ctrl</kbd> <kbd>F</kbd> |
| 预览 | <kbd>Space</kbd> | <kbd>Space</kbd> |

<details>
<summary>展开全部快捷键</summary>

<br />

| 操作 | macOS | Windows |
| :--- | :--- | :--- |
| 粘贴队列下一条 | <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>V</kbd> |
| 粘贴整个队列 | <kbd>⌃</kbd> <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>Shift</kbd> <kbd>V</kbd> |
| 只复制，不粘贴 | <kbd>⌘</kbd> <kbd>C</kbd> | <kbd>Ctrl</kbd> <kbd>C</kbd> |
| 上一个 / 下一个收藏夹 \* | <kbd>⌘</kbd> <kbd>←</kbd> / <kbd>⌘</kbd> <kbd>→</kbd> | <kbd>Ctrl</kbd> <kbd>←</kbd> / <kbd>Ctrl</kbd> <kbd>→</kbd> |
| 扩大选择范围 | <kbd>⇧</kbd> <kbd>←</kbd> / <kbd>⇧</kbd> <kbd>→</kbd> | <kbd>Shift</kbd> <kbd>←</kbd> / <kbd>Shift</kbd> <kbd>→</kbd> |
| 编辑条目 | <kbd>⌘</kbd> <kbd>E</kbd> | <kbd>Ctrl</kbd> <kbd>E</kbd> |
| 重命名条目 | <kbd>⌘</kbd> <kbd>R</kbd> | <kbd>Ctrl</kbd> <kbd>R</kbd> |
| 新建文本条目 | <kbd>⌘</kbd> <kbd>N</kbd> | <kbd>Ctrl</kbd> <kbd>N</kbd> |
| 打开链接或文件 | <kbd>⌘</kbd> <kbd>O</kbd> | <kbd>Ctrl</kbd> <kbd>O</kbd> |
| 立即锁定收藏夹 | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>L</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>L</kbd> |
| 删除 / 撤销 | <kbd>Delete</kbd> / <kbd>⌘</kbd> <kbd>Z</kbd> | <kbd>Delete</kbd> / <kbd>Ctrl</kbd> <kbd>Z</kbd> |

</details>

<sub>\* 可在设置中自定义，还可额外绑定一个暂停或恢复记录的快捷键。</sub>

## 隐私与安全

- **历史只存在本机。** 没有账号，没有埋点统计，默认不做云同步。
- **联网请求极简。** 链接预览抓图和检查更新两项均可关闭。官网与 Windows 商业版仅在激活或移除设备授权时联系收款商 Creem，日常使用授权无需联网；源码自编版与 Mac App Store 版不做联网授权核对，App Store 与 TestFlight 版的更新由 Apple 托管。
- **自动跳过密码。** 密码管理器标记为机密或临时的内容不会被记录，也支持按应用排除采集。
- **录屏与共享屏幕隐藏。** 面板默认对截图和录屏不可见，除非你在设置里主动开启。
- **本机文字识别。** 图片 OCR 直接调用 macOS 与 Windows 系统原生能力，不上传图片。

> [!IMPORTANT]
> 历史记录存放在未加密的 SQLite 数据库中。锁定收藏夹后它不会出现在面板、搜索和“快捷指令”里，但能读取数据库文件的进程仍可读到其中内容。macOS 15 及以上的已签名版本会把数据库存放在受系统保护的 App Group 容器中；未签名版本、macOS 14 和 Windows 没有这层系统级隔离保护。

## 从源码构建

需要 [Go](https://go.dev/dl/) 1.27.3 或更高版本。个人自用构建**不需要 C 编译器、Apple 开发者账号或任何付费证书**。

### macOS

```bash
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
./scripts/release-macos.sh --unsigned
codesign --force --deep --sign - dist/macos/HamClip.app
open dist/macos
```

将 `HamClip.app` 拖入 `/Applications` 后打开。执行一次本机 ad-hoc `codesign` 可让 Apple Silicon Mac 正常启动未签名的 Universal 安装包。由于 macOS 将粘贴权限绑定到应用签名，每次重新构建未签名版本后需重新授权一次。“快捷指令”操作依赖完整版 Xcode，未安装时脚本会给出警告并跳过。

如果只想快速从源码运行而不打包 `.app`：

```bash
CGO_ENABLED=0 go run ./cmd/hamclip
```

### Windows

```powershell
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o HamClip.exe ./cmd/hamclip
.\HamClip.exe
```

> 若向他人分发修改后的安装包，请遵守 [LICENSE](LICENSE) 中的 GPLv3 开源义务，并按 [TRADEMARKS.md](TRADEMARKS.md) 更换应用名称、Bundle ID、图标与你自己的签名证书。

## 架构与开发

HamClip 使用纯 Go 零 CGO（`CGO_ENABLED=0`）实现，界面由 [MyGo](https://github.com/egoist/mygo) 在 GPU 上原生绘制，底层存储采用 [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) 与 FTS5。

```bash
export CGO_ENABLED=0
go run ./cmd/hamclip                               # 从源码运行
go test ./...                                      # 运行单元测试
go vet ./...                                       # 静态检查
GOOS=windows go build -o /dev/null ./cmd/hamclip   # 检查 Windows 交叉编译
```

HamClip 同时只能运行一个实例，调试前请先退出已安装版本。设置 `HAMCLIP_DATA_DIR` 指向临时目录即可隔离测试数据，不影响真实剪贴板历史。

<details>
<summary>查看仓库目录结构</summary>

<br />

| 路径 | 职责 |
| :--- | :--- |
| `cmd/hamclip` | 社区自编入口（完整无付费限制） |
| `pkg/hamclip` | 中性扩展门面（`Options` 与能力钩子，零值默认无限制） |
| `internal/domain` | 核心领域模型、内容分类器与面板状态逻辑（零 UI 依赖） |
| `internal/storage` | SQLite WAL 存储、中日韩 FTS5 索引与 Blob 存储（零 UI 依赖） |
| `internal/app` | 剪贴板采集、粘贴服务、链接预览、OCR 与设置 |
| `internal/platform` | macOS 与 Windows 薄系统适配层 |
| `internal/ui` | GPU 面板、横竖屏布局、设置、引导与多语言 |
| `packaging` | macOS 权限声明、图标资源与“快捷指令” Swift 库 |
| `scripts` | 构建、发布、本机安装与性能基准脚本 |
| `website` | 官网 `hamclip.deepen.dev` 静态源码 |

架构与数据库设计详见[技术设计文档](docs/tech-design-p0.md)。

</details>

## 路线图

- 首个 macOS 稳定正式版
- Windows 10/11 真机完整验证
- 通过用户自己的 iCloud 在多台 Mac 之间可选同步（默认关闭）
- 后续推出 iOS 端（Windows 保持单机使用，不做同步）

## 参与贡献与安全反馈

- 提交 PR 前请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)，所有外部 PR 合并前须签署贡献者许可协议（CLA）。
- 发现安全漏洞请通过 [GitHub Security Advisories](https://github.com/DeepenLau/HamClip/security/advisories/new) 私密报告，不要提交公开 issue。

## 许可证与商标

- **源代码：** [GNU GPLv3 + 商业双许可](LICENSE)
- **品牌名称与原创视觉资产：** [TRADEMARKS.md](TRADEMARKS.md)
