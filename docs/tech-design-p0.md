# HamClip P0 技术设计文档

- 日期：2026-12-22
- 版本：v2.0（跨平台 Go + `egoist/mygo` 架构，基于实机 Spike 数据定稿）
- 适用范围：HamClip P0（macOS 14.0+ 与 Windows 10/11，纯 Go 零 CGO 直接分发）
- 应用标识：`com.deepen.hamclip`
- 命名：界面上的“收藏夹”（Collection）在代码、数据库和设置文件里叫 `pinboard`

## 1. 技术选型与实机 Spike 验证结论

本设计建立在 2026-12-22 于本机（Apple M5，macOS 27.0.1，Go 1.27.4）完成的 `egoist/mygo@v0.11.1` 可行性 Spike 实测数据之上，不是纸面推演：

| 验证项 | 预算目标 | Spike 实测结果 | 选型结论 |
|---|---|---|---|
| 构建与体积 | 零 CGO，单文件轻量 | `CGO_ENABLED=0` 构建 **0.59 s**，二进制 **10.57 MB** | 锁定纯 Go 零 CGO 构建链路 |
| 非激活面板与呼出耗时 | <= 150 ms，不抢前台激活态 | 就绪 **51.99 ms**，`panel.Show()` **16.72 ms**，前台 App 未切换且面板 `focused=true` | 采用 `mygo.WindowOptions{Panel: true, Vibrancy: mygo.VibrancyGlass}` |
| 录屏隐藏与权限引导 | 录屏不可见，macOS 引导授权 | 内置 `panel.SetContentProtection(true)` 与 `plugins/permissionflow`（已适配 macOS 27） | 直接复用框架原生能力 |
| 剪贴板机密标记检测 | 跳过密码管理器写入 | 外部 AppKit 写入 `org.nspasteboard.ConcealedType` 后，`mygo.Clipboard.Formats()` 直接透出并成功拦截 | 直接复用 `mygo.Clipboard` + `transfer` |
| GPU 渲染内存 | <= 150 MB | 2560×310 面板 + 60 卡片 + 调试插件 RSS **109.19 MB**（发布包去调试插件后更低） | 采用 `mygo/ui`（Metal / Direct3D 11），不启用 WebView |
| 10,000 条中英文 FTS5 搜索 | <= 100 ms | 7 轮交替压测：`modernc.org/sqlite` 查询 **3.56 至 3.94 ms**、10k 批量写入 **145 ms**；`mygo/plugins/sqlite` 查询 **1.65 至 1.79 ms**、批量写入 **12.596 s**（受限于无预处理语句复用） | 选用 **`modernc.org/sqlite`**（查询远低于 100 ms 预算，写入快 86 倍且无运行时释放外部库） |

依赖版本约束：

- Go 工具链：`>= 1.27.3`（`egoist/mygo@v0.11.1` 最低要求；CI 与本机固定 `GOTOOLCHAIN` 版本）。
- 核心依赖仅锁定两项：`github.com/egoist/mygo`（固定小版本并在 `go.mod` 锁死）与 `modernc.org/sqlite`；Windows 平台适配补充 `golang.org/x/sys/windows`。
- 风险隔离原则：由于 `egoist/mygo` 处于 `v0.x` 演进阶段且偏个人作者主维护，所有业务领域模型、状态机、SQLite 存储与平台系统钩子必须与 `mygo/ui` 严格解耦。

## 2. 工程结构与模块边界

### 2.1 边界规则

- `internal/domain`：**零外部依赖**（仅 Go 标准库），定义强类型 ID、内容类型与元数据模型、剪贴板主类型判定纯函数、隐私规则判断和面板状态机 `PanelReducer`。
- `internal/storage`：仅依赖 `internal/domain` 与 `modernc.org/sqlite`，负责 WAL 连接管理、Schema 迁移、CJK Bigram FTS5 索引、磁盘 `BlobStore` 和孤儿文件回收。
- `internal/platform`：通过 Go 构建标签（`*_darwin.go`、`*_windows.go`、`*_other.go`）隔离 MyGo 未内置的两项平台系统调用（直接粘贴模拟键入与前台来源应用查询），macOS 用 `github.com/ebitengine/purego/objc`，Windows 用 `golang.org/x/sys/windows`。
- `internal/app`：装配 `ClipboardService`、`PasteService`、`LinkMetaFetcher`、`SettingsStore` 与 `UndoStack`，以接口依赖 `storage` 与 `platform`，可脱离窗口跑完整集成测试。
- `internal/ui`：薄展示层，仅负责把 `domain.PanelState` 渲染为 `mygo/ui` 元素，并把用户输入转为 `domain.PanelAction`。

### 2.2 目录布局

```text
HamClip/
├── go.mod
├── go.sum
├── mygo.json                      # 应用元信息、LSUIElement、图标与 macOS / Windows 打包配置
├── cmd/
│   └── hamclip/
│       ├── main.go                # 单实例锁、Accessory 策略、托盘、全局快捷键与依赖装配
│       └── automation_e2e.go      # //go:build e2e 引入 mygo/plugins/automation（发布包不编译）
├── internal/
│   ├── domain/
│   │   ├── ids.go                 # ClipItemID、PinboardID、BlobHash、AppID 强类型封装
│   │   ├── clip.go                # ClipKind、ClipMetadata、Representation
│   │   ├── classifier.go          # 多格式主类型判定纯函数（File 优先于 Image）
│   │   ├── privacy.go             # 跨平台隐私标记与忽略应用判定纯函数
│   │   ├── search.go              # SearchQuery、SearchFilters、CJK Bigram 分词器
│   │   ├── panel_reducer.go       # PanelState、PanelAction、PanelEffect 纯状态机
│   │   ├── panel_lock.go          # 锁定收藏夹的状态与动作
│   │   └── paste_queue.go         # 粘贴队列
│   ├── storage/
│   │   ├── db.go                  # WAL 读写连接分离、迁移器、PRAGMA 配置
│   │   ├── repo.go                # ClipRepository、PinboardRepository、去重与分页查询
│   │   ├── pin.go                 # 收藏、移动、复制条目与锁定收藏夹
│   │   ├── image_text.go          # 图片文字的读写与索引
│   │   ├── blob_store.go          # 内容寻址 blobs/、thumbs/、app-icons/ 与孤儿 GC
│   │   └── bench_test.go          # 10,000 条中英文 FTS5 性能门禁测试
│   ├── platform/
│   │   ├── platform.go            # FrontmostApp、PasteInjector、AccessibilityChecker 接口
│   │   ├── paste_darwin.go        # purego 调 CGEvent 发送 Cmd-V；权限检查在 paste_access_darwin.go
│   │   ├── frontapp_darwin.go     # purego 调 NSWorkspace.sharedWorkspace.frontmostApplication
│   │   ├── paste_windows.go       # syscall SendInput 发送 Ctrl+V
│   │   ├── frontapp_windows.go    # GetForegroundWindow + QueryFullProcessImageNameW
│   │   ├── ocr_*.go               # 图片文字识别（Vision / Windows.Media.Ocr）
│   │   ├── auth_*.go              # 系统认证（LocalAuthentication / Windows Hello）
│   │   ├── shortcuts_darwin.go    # 加载快捷指令动态库并注册回调
│   │   └── stub_other.go          # 非目标平台编译占位
│   ├── app/
│   │   ├── clipboard_service.go   # 监听 mygo.Clipboard.OnChanged、防回环、去重入库
│   │   ├── paste_service.go       # 多选组装、自写标记写入、隐藏面板、触发注入或降级
│   │   ├── image_text.go          # 后台逐张识别图片文字
│   │   ├── shortcuts.go           # 回应快捷指令动作
│   │   ├── link_fetcher.go        # 异步网页标题/图标/预览图抓取（离线模式彻底短路）
│   │   └── settings.go            # JSON 持久化设置、开机启动与快捷键同步
│   └── ui/
│       ├── panel_window.go        # Bottom Panel 创建、多屏定位、顶边 6pt 拖拽调高
│       ├── panel_view.go          # 顶栏、搜索与多维筛选条、ScrollHorizontal 卡片流
│       ├── card_view.go           # 6 类内容卡片渲染、来源主色头部与 DragData 拖出
│       ├── paste_queue.go         # 队列浮窗、借用系统粘贴键
│       ├── lock.go                # 认证、自动重锁与锁定提示
│       ├── settings_view.go       # 4 标签设置窗口（通用、快捷键、隐私、数据与更新）
│       ├── onboarding_view.go     # macOS 3 步（含 permissionflow）/ Windows 2 步引导
│       └── i18n/                  # zh-Hans、en 文案资源
├── packaging/
│   └── macos/shortcuts/           # 快捷指令动作的 Swift 声明与文案
├── scripts/
│   ├── benchmark.sh               # 运行 10k FTS5 基准与内存校验
│   ├── build-shortcuts-macos.sh   # 编译快捷指令动态库与元数据
│   ├── release-macos.sh           # macOS Universal 构建、Developer ID 签名、公证 DMG、更新清单
│   └── release-windows.ps1        # Windows x64/arm64 构建、签名安装包、更新清单
└── docs/
```

## 3. 核心领域数据模型

使用强类型和受限枚举防止跨参数传错及非法状态组合。

```go
package domain

type ClipItemID string
type PinboardID string
type BlobHash string   // 64 位小写 SHA-256 十六进制字符串，构造时校验
type AppID string      // macOS 为 Bundle ID，Windows 为规范化可执行文件标识

type ClipKind string

const (
	KindText     ClipKind = "text"
	KindRichText ClipKind = "rich_text"
	KindLink     ClipKind = "link"
	KindImage    ClipKind = "image"
	KindFile     ClipKind = "file"
	KindColor    ClipKind = "color"
)

type Representation struct {
	Format     string   // 规范化 MIME / UTI（与 mygo transfer.Format 对齐）
	InlineData []byte   // <= 32 KB 直接内联，与 BlobHash 互斥
	BlobHash   BlobHash // > 32 KB 落盘引用
	ByteSize   int
}
```

### 3.1 剪贴板主类型判定顺序（边界纯函数）

操作系统一次复制往往同时提供多种格式（例如 macOS Finder 复制图片文件时同时携带 `public.file-url` 和文件图标 TIFF，Windows 复制网页文字时同时携带 `text/html` 和 `text/plain`）。`domain.Classify(formats, probe)` 按严格顺序判定主类型：

1. **Color**：存在 `com.apple.cocoa.pasteboard.color`，或纯文本去掉首尾空白后为单行色值（`#RGB`、`#RRGGBB`、`#RRGGBBAA`、`rgb(...)`、`rgba(...)`、`hsl(...)`）。
2. **File**：存在 `transfer.FileList`（macOS `public.file-url` / Windows `CF_HDROP`）且含至少一个有效本地路径（必须在 Image 之前判定，避免文件被误判为图标图片）。
3. **Image**：存在 `transfer.PNG` 或其他图片位图格式，且不含 `transfer.FileList`。
4. **Link**：存在 `transfer.URIList`（排除本地 `file://`），或单行纯文本可解析为含有效 `Host` 的 `http` / `https` URL。
5. **RichText**：存在 `transfer.HTML` 或 `text/rtf` / `public.rtf`，且可提取非空纯文本。
6. **Text**：存在非空 `transfer.Text`。

空白内容或无法解析的私有二进制返回忽略，不落库。

### 3.2 跨平台隐私标记规则（纯函数）

`domain.ShouldIgnoreFormats(formats, opts)` 在调用 `mygo.Clipboard.Read` 之前先检查 `mygo.Clipboard.Formats()`，命中机密或临时标记时直接短路，根本不读取剪贴板内容字节：

- **机密内容（`IgnoreConfidential = true`）**：命中 `org.nspasteboard.ConcealedType`（macOS）或 `ExcludeClipboardContentFromMonitorProcessing`、`CanIncludeInClipboardHistory`（Windows）之一。
- **临时与自动生成内容（`IgnoreTransient = true`）**：命中 `org.nspasteboard.TransientType` 或 `org.nspasteboard.AutoGeneratedType`。
- **自写防回环标记**：命中 `org.hamclip.internal`（HamClip 写回剪贴板时附带）。

## 4. 本地存储与 SQLite + FTS5 Schema

### 4.1 本地目录布局

macOS 把数据放进应用组容器，其他应用读不到；Windows 仍用常规用户数据目录。双端路径如下：

- macOS（已签名版本）：`~/Library/Group Containers/QM2GFFQMAX.com.deepen.hamclip/Library/Application Support/HamClip/`
- macOS（未签名与开发构建）：`~/Library/Application Support/HamClip/`
- Windows：`%APPDATA%\HamClip\`

容器目录的解析规则：

- `platform.ProtectedDataDir()` 读取当前进程自身签名里的 `com.apple.security.application-groups` 条目，取第一个组，再用 `containerURLForSecurityApplicationGroupIdentifier:` 得到容器路径；组标识只写在 `packaging/macos/HamClip.entitlements`，Go 代码不硬编码。
- 没有该 entitlement 时返回空字符串，退回 `~/Library/Application Support/HamClip/`，开发与 e2e 构建照常运行。
- 首次拿到容器目录时，`app.MoveDataDir` 把旧目录整体 `os.Rename` 进去，随后 `mygo.App.SetPath(mygo.PathUserData, dir)` 让 MyGo 自己的文件跟着走。目标已有数据库、源目录没有数据库都直接跳过；搬迁失败只记日志并继续用旧目录，下次启动重试。
- macOS 14 不拦截应用组容器，macOS 15+ 才真正隔离；发布版必须由 entitlement 里同一个团队签名，否则容器换人、历史留在旧目录。
- 分享给其他应用的临时文件写在 `PathCache/share/`，不能放在容器里，否则接收方打不开。

```text
<UserData>/
├── hamclip.sqlite            # SQLite WAL 主库
├── hamclip.sqlite-wal
├── hamclip.sqlite-shm
├── settings.json             # 通用、快捷键、隐私与窗口高度设置
├── blobs/<hh>/<sha256>       # 内容寻址不可变大文件（原图、大 RTF/HTML、网页预览图）
├── thumbs/<hh>/<sha256>.jpg  # 卡片固定宽度缩略图（最长边 480 px）
└── app-icons/<hash>.png      # 来源应用图标缓存（64x64）
```

`source_apps.icon_path` 存的是写入当天的绝对路径，目录搬家后会失效，因此所有读取都经 `BlobStore.AppIconPath` 用文件名重新拼当前目录，不做 schema 迁移。

### 4.2 连接模型与并发控制

`modernc.org/sqlite` 使用两个 `database/sql` 连接池共享同一个 WAL 数据库文件，避免读写互锁：

- **写连接池（`writerDB`）**：`SetMaxOpenConns(1)`，串行化所有插入、去重、重命名、软删除与迁移事务；开启 `PRAGMA journal_mode = WAL`、`PRAGMA foreign_keys = ON`、`PRAGMA synchronous = NORMAL`、`PRAGMA busy_timeout = 5000`。
- **读连接池（`readerDB`）**：`SetMaxOpenConns(4)`，带 `?_pragma=query_only(1)&_pragma=busy_timeout(5000)`，支撑搜索按键实时过滤与分页加载无阻塞并发读取。

### 4.3 数据库表结构

```sql
-- 1. 来源应用缓存表（支撑按应用筛选与卡片头部主色）
CREATE TABLE source_apps (
	app_id TEXT PRIMARY KEY,
	display_name TEXT NOT NULL,
	app_path TEXT NOT NULL DEFAULT '',
	accent_hex TEXT NOT NULL,
	icon_path TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL
);

-- 2. 剪贴板条目主表
CREATE TABLE clip_items (
	id TEXT PRIMARY KEY,
	content_hash TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('text', 'rich_text', 'link', 'image', 'file', 'color')),
	custom_title TEXT,
	plain_text TEXT,
	preview_text TEXT NOT NULL DEFAULT '', -- 截断前 500 字符，卡片列表不读取大文本列
	metadata_json TEXT NOT NULL,
	source_app_id TEXT REFERENCES source_apps(app_id),
	in_history INTEGER NOT NULL DEFAULT 1, -- 清空历史或超期时，收藏夹内条目仅置 0 而保留数据
	created_at INTEGER NOT NULL,           -- 首次复制时间戳（epoch ms）
	updated_at INTEGER NOT NULL,           -- 最近复制/去重顶置时间戳（epoch ms，历史主排序键）
	deleted_at INTEGER                     -- 软删除时间戳，支撑 Mod+Z 撤销；退出时物理清理
);

CREATE INDEX idx_clip_items_history
	ON clip_items(updated_at DESC)
	WHERE deleted_at IS NULL AND in_history = 1;

CREATE INDEX idx_clip_items_hash
	ON clip_items(content_hash)
	WHERE deleted_at IS NULL;

CREATE INDEX idx_clip_items_kind_updated
	ON clip_items(kind, updated_at DESC)
	WHERE deleted_at IS NULL;

CREATE INDEX idx_clip_items_source_updated
	ON clip_items(source_app_id, updated_at DESC)
	WHERE deleted_at IS NULL;

-- 3. 原始剪贴板多格式表示表（粘贴还原时精确写回原始格式）
CREATE TABLE clip_representations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
	format TEXT NOT NULL,
	inline_data BLOB,
	blob_hash TEXT,
	byte_size INTEGER NOT NULL,
	sort_order INTEGER NOT NULL,
	CHECK ((inline_data IS NULL) != (blob_hash IS NULL))
);

CREATE INDEX idx_clip_reps_item ON clip_representations(item_id, sort_order);

-- 4. 收藏夹表
CREATE TABLE pinboards (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	color_hex TEXT NOT NULL,
	sort_order INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);

-- 5. 收藏夹条目关联表（支持多对多归属与独立拖拽排序）
CREATE TABLE pinboard_items (
	pinboard_id TEXT NOT NULL REFERENCES pinboards(id) ON DELETE CASCADE,
	item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	pinned_at INTEGER NOT NULL,
	PRIMARY KEY (pinboard_id, item_id)
);

CREATE INDEX idx_pinboard_items_order ON pinboard_items(pinboard_id, position ASC);

-- 6. Blob 引用表（O(1) 索引化孤儿文件回收）
CREATE TABLE blob_refs (
	blob_hash TEXT NOT NULL,
	item_id TEXT NOT NULL REFERENCES clip_items(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('rep', 'thumb', 'link_preview', 'favicon')),
	PRIMARY KEY (blob_hash, item_id, kind)
);

-- 7. FTS5 全文检索索引表（中英文混合检索）
CREATE VIRTUAL TABLE clip_items_fts USING fts5(
	item_id UNINDEXED,
	custom_title,
	plain_text,
	link_meta,
	file_names,
	source_app_name,
	tokenize = 'unicode61 remove_diacritics 2'
);
```

后续迁移只追加，不改写第 1 版：

```sql
-- 第 2 版：图片里的文字。NULL 表示还没识别，空字符串表示没有文字
ALTER TABLE clip_items ADD COLUMN image_text TEXT;
CREATE INDEX idx_clip_items_unread_images ON clip_items(updated_at DESC)
	WHERE kind = 'image' AND image_text IS NULL AND deleted_at IS NULL;

-- 第 3 版：锁定收藏夹
ALTER TABLE pinboards ADD COLUMN is_locked INTEGER NOT NULL DEFAULT 0;
```

**沙盒下的文件访问（迁移 v4，`file_bookmarks` 表）**：沙盒应用只能在当前进程内读取从剪贴板得到的文件，重启后就会被系统拒绝。因此采集文件条目时，`app.FileAccess` 为每个路径保存一份安全作用域书签；粘贴、打开、分享和拖拽前再用它恢复访问，最多同时保持 256 个条目。书签随条目级联删除。非沙盒版本与 Windows 不需要书签，`NewFileAccess` 返回 `nil`，不写入该表。沙盒版签名需要 `com.apple.security.files.bookmarks.app-scope` 权限。

**导入记录（迁移 v5）**：`import_batches` 是一次导入，`finished_at` 为空表示中途退出。`import_entries` 记录来源条目对应哪个剪贴条目，用来跳过已导入的内容。`import_changes` 记录一次导入新建或改动了哪些条目，以及改动前的时间，用来撤销。`import_pinboards` 和 `import_pins` 记录导入建立的收藏夹和收藏归属。这些表只存标识、时间和哈希。条目被删除时对应记录级联删除，所以可以再次导入。同一次迁移给 `blob_refs` 和 `pinboard_items` 补了 `item_id` 索引，否则批量删除的耗时按条目数的平方增长。

### 4.4 中文 + 英文 FTS5 分词与清理机制

- **CJK Bigram 归一化索引**：`domain.IndexText(s)` 保留英文与数字原词，将连续中文字符切分为单字与相邻双字词元写入 `clip_items_fts`；`domain.BuildFTSQuery(q)` 将 1 字中文转为单字匹配、2 字及以上中文转为双字 `AND` 组合、英文追加 `*` 前缀。Spike 在 10,000 条记录上实测 p50 为 3.56 至 3.94 ms。
- **去重策略**：按 `content_hash` 命中有效记录时，更新 `updated_at = now`、`in_history = 1` 与最新 `source_app_id`，不重复写 Blob。
- **超期与清空历史**：未归属任何收藏夹的记录物理删除（级联清理 `clip_representations`、`blob_refs` 和 `clip_items_fts`）；归属收藏夹的记录仅将 `in_history` 置 `0`。孤儿 Blob 文件在后台定时比对 `blob_refs` 回收。

## 5. 核心状态机设计

### 5.1 主面板状态机（`domain.PanelReducer`）

所有 UI 交互意图统一封装为 `PanelAction`，经纯函数 `Reduce(state, action) -> (nextState, effects)` 推演状态，保证无窗口即可跑全覆盖单测。

```mermaid
stateDiagram-v2
	[*] --> Hidden
	Hidden --> Browsing: 全局快捷键或点击托盘图标
	Browsing --> Browsing: 左右导航、多选、切收藏夹、筛选
	Browsing --> Renaming: Mod-R 或点击卡片标题
	Browsing --> CreatingText: Mod-N 新建纯文本
	Browsing --> Confirming: 清空历史或删除收藏夹
	Renaming --> Browsing: Return保存 或 Esc取消
	CreatingText --> Browsing: 保存新条目 或 Esc取消
	Confirming --> Browsing: 确认执行 或 Esc取消
	Browsing --> Hidden: Esc无搜索词、点面板外、粘贴完成、再按呼出键设为关闭
```

关键不变式：

- `Modal` 为互斥态（`ModalNone`、`ModalRenaming`、`ModalCreatingText`、`ModalConfirming`），避免重命名和确认弹窗同时激活。
- `Selection` 使用有序切片 + 锚点索引 `AnchorIndex`，保障 `⇧←`/`⇧→` 扩展选择与多选粘贴顺序一致。
- `Esc` 分层退出：先退 `Modal`，再清非空搜索词/筛选条件，最后隐藏面板。
- `Mod+Z` 撤销栈：记录软删除的 `[]ClipItemID` 或重命名前旧标题，撤销时立即清除 `deleted_at` 或恢复标题；应用退出时永久清理残留软删除行。

### 5.2 剪贴板采集管道（`app.ClipboardService`）

```mermaid
flowchart TD
	Event["mygo.Clipboard.OnChanged (主线程回调)"] --> Paused{"是否暂停采集?"}
	Paused -->|是| Skip["跳过读取"]
	Paused -->|否| Formats["读取 mygo.Clipboard.Formats()"]
	Formats --> Guard{"含 org.hamclip.internal 或隐私标记?"}
	Guard -->|是| Skip
	Guard -->|否| FrontApp["读取 platform.FrontmostApp()"]
	FrontApp --> Ignored{"命中忽略应用列表?"}
	Ignored -->|是| Skip
	Ignored -->|否| Read["读取所需多格式并进入后台 goroutine"]
	Read --> Classify["domain.Classify + 计算 SHA-256 + 生成缩略图"]
	Classify --> Valid{"有效内容?"}
	Valid -->|否| Skip
	Valid -->|是| Save["storage.Upsert (去重或插入 + FTS5)"]
	Save --> LinkCheck{"类型为 Link 且未关闭外网预览?"}
	LinkCheck -->|是| Meta["异步抓取标题/图标/预览图 (5s 超时)"]
	LinkCheck -->|否| Notify["panel.Update 增量刷新视图"]
	Meta --> Notify
```

说明：读取 `Formats()` 在主线程耗时微秒级且不触发延迟提供者；命中机密标记、自写标记或忽略应用时立刻返回，不读取剪贴板正文；耗时操作（SHA-256、缩略图缩放、SQLite 落盘、网页抓取）全部在后台 goroutine 执行，通过 `panel.Update(...)` 回到主线程刷新 UI。

### 5.3 直接粘贴事务流（`app.PasteService`）

```mermaid
flowchart LR
	Trigger["Return / Shift-Return / Mod-1..9 / Mod-C"] --> Resolve["plainText = alwaysPlainText XOR modifier"]
	Resolve --> Build["组装单条多格式或多选合并 transfer.Data"]
	Build --> WritePB["附带 org.hamclip.internal 写入 mygo.Clipboard.Write"]
	WritePB --> Hide["panel.Hide() 交还焦点给原应用"]
	Hide --> Mode{"仅复制 (Mod-C)?"}
	Mode -->|是| DoneCopy["结束 (可选音效)"]
	Mode -->|否| OS{"目标系统"}
	OS -->|macOS| AX{"platform.CanPaste()?"}
	AX -->|已授权| WaitMac["延迟 35ms 稳定焦点 -> CGEvent 发送 Cmd-V"]
	AX -->|未授权| Fallback["停在剪贴板；面板重新打开，询问「允许直接粘贴」或「仅复制」"]
	OS -->|Windows| WaitWin["延迟 30ms 稳定焦点 -> SendInput 发送 Ctrl+V"]
	WaitMac --> DonePaste["结束"]
	WaitWin --> DonePaste
```

macOS 的权限检查（`internal/platform/paste_access_darwin.go`）：

- 只申请「发送按键」（`IOHIDRequestAccess`），沙盒里也可用。`IOHIDCheckAccess` 的结果在进程运行期间不更新，因此申请过之后再用 `AXIsProcessTrusted` 跟踪开关变化。申请之前不能调用后者：它会把应用登记到辅助功能权限下，系统之后就不再弹出授权框。
- macOS 27.3 起用户可以只允许部分 App，发给其他 App 的按键会被静默丢弃。因此粘贴前按前台 App 判断（`CanPaste`），粘贴队列则要求允许所有 App（`HasAccessibility`），否则会占住 `⌘V` 却贴不出去。27.3 没有授权框，由欢迎引导说明添加步骤。
- 用户选「仅复制」后关闭设置项 `PasteDirectly`，之后不再询问。

### 5.4 粘贴队列（`domain.PasteQueue`）

- 队列只在内存里，关闭即清空。打开期间新复制的内容自动排到队尾，同一条可以排多次，用 `Key` 区分。
- 队列非空、面板隐藏且有粘贴权限时，应用把系统粘贴键（`⌘V` / `Ctrl+V`）注册成全局快捷键，按一次粘贴队首一条。任一条件不满足就立即注销，系统粘贴恢复原样。
- 注入粘贴键之前要先放开这个快捷键，否则按键会被自己截住。因此粘贴逐条排队执行，连按不会丢失或乱序。中途失败或失去权限时，没粘贴出去的条目回到队首。

### 5.5 图片文字识别（`app.ImageTextService`）

- 后台一次识别一张，先识别最近的图片。macOS 用 Vision，Windows 通过系统自带的 PowerShell 调用 `Windows.Media.Ocr`，全部在本机完成。
- 识别结果存入 `image_text`，并写进该条目在 `clip_items_fts` 的 `plain_text` 列，搜索不需要另走一条路径。
- 写入时核对 `content_hash`。识别期间图片被旋转或替换，旧结果就作废，新图重新识别。

### 5.6 锁定收藏夹

- 只有收藏夹带锁定标记，条目是否锁定由它所在的收藏夹推算。一个条目不会同时在锁定和未锁定的收藏夹里，需要两边都有时复制一份。
- 历史、搜索、粘贴队列和快捷指令默认都排除锁定条目，只有 `SearchFilters.Unlocked` 能放行。不认证也可以往锁定收藏夹里放内容，但看不到里面有什么，快捷指令也一样。认证成功后，全部锁定收藏夹一起解锁。
- 面板隐藏满 3 分钟后重新锁定。锁屏、休眠或按 `⇧⌘L` / `Ctrl+Shift+L` 时立即锁定。
- 锁定只在界面上隐藏内容，数据库不加密。

### 5.7 快捷指令动作（仅 macOS）

系统只从 Swift 编译产物的元数据里发现 App Intents，所以动作声明放在一个独立的 Swift 动态库里。Go 主程序用 `purego.Dlopen` 加载它并注册一个回调，两边用 JSON 一问一答，业务逻辑全部在 `app.ShortcutsService`。主程序仍是零 CGO，缺少这个库时只是没有快捷指令动作。

### 5.8 从外部来源导入（`app.ImportService`）

- 来源实现 `pkg/clipimport` 的接口，通过 `hamclip.Options.ImportSources` 传入。没有来源时，界面不显示导入。
- `Locate` 只能检查文件是否存在，不能读取。用户在系统面板中确认文件夹后才有读取权限。直发版记住确认过的默认文件夹（`import_allowed_dir`），之后直接读取；读不了或上次导入失败时重新打开面板。沙盒版退出后权限失效，每次都打开面板。没有确认过就不试读，因为 macOS 会为每次被拒的读取通知用户。
- 导入内容包装成一次剪贴板读取，走与采集相同的分类和隐私规则，因此两边都有的内容能识别为同一条。导入不访问网络。
- 相同内容按时间线合并：最近复制时间取较新的，首次复制时间取较早的。来自收藏夹的条目只补上归属，不进入历史。锁定收藏夹中的条目不参与合并。
- 每批最多 64 条或约 16 MB，一批一个事务。取消或失败时撤销整次导入；中途退出时由下次启动撤销。撤销没有成功时，下次扫描或启动会先重试，成功之前不会开始新的导入。为导入而改成永久的保留时长会一并恢复。
- 撤销会保留用户之后再次复制、改名、编辑、锁定或放进其他收藏夹的条目，也不会删除导入前就有的条目，除非用户已清空历史。只能撤销最近一次导入。
- 历史中有内容超出保留时长时，由用户选择跳过，或全部导入并把保留时长改为永久。
- 沙盒版没有导入文件的安全作用域书签，因此导入的文件条目能查看路径，但可能无法粘贴文件。

## 6. 面板实现、性能护栏与打包分发

### 6.1 底部非激活面板与顶边调高

- **窗口创建**：启动时预创建一次并保持隐藏，关闭请求通过 `panel.OnClose` 拦截转为 `panel.Hide()`，确保热呼出保持在 20 ms 级（Spike 实测 16.72 ms）：
  - `Panel: true`、`Hidden: true`、`Frameless: true`、`Transparent: true`、`Vibrancy: mygo.VibrancyGlass`、`CornerRadius: 16`。
  - 根据隐私设置调用 `panel.SetContentProtection(!settings.ShowDuringScreenSharing)`。
- **多屏底部定位**：每次呼出先取 `d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())`，将面板放在 `(d.WorkArea.X, d.WorkArea.Y + d.WorkArea.Height - savedHeight)`，宽度 `d.WorkArea.Width`，高度钳制在 `[260, int(float64(d.WorkArea.Height)*0.65)]`。
- **顶边拖拽调高**：面板顶部保留 6 pt 拖拽热区，拖动时调用 `panel.SetBounds` 固定底边、同步调整 `Y` 与 `Height`，松手后写入 `settings.json`。
- **焦点退出**：注册 `panel.OnBlur(panel.Hide)` 处理点击面板外关闭。

### 6.2 大数据量性能与内存护栏

- **分页窗口渲染**：UI 仅持有当前视图最多 200 张 `ClipCardSummary`（仅含 `preview_text`、元数据、主色和缩略图路径）；横向滚动接近右边界时按游标加载下一批；跳到最后一项时直接取末尾页。
- **位图与图标缓存**：使用有界 LRU 缓存（上限 40 MB）保存卡片缩略图 `*ui.Bitmap`，来源应用图标由 `mygo.Shell.FileIcon(appPath, 64)` 生成后落盘复用；主色提取在首次见到应用图标时缩小至 16×16 计算并存入 `source_apps.accent_hex`。
- **发布构建裁剪**：正式打包使用 `CGO_ENABLED=0 go build -tags mygo_noinspector -ldflags="-s -w"`，剥离调试检查器与符号表，保持低内存占用与小体积。

### 6.3 跨平台打包、签名与自动更新

遵循 [AGENTS.md](../AGENTS.md) 硬规则，所有签名证书与私钥不入库，macOS 共享凭据统一从 `~/workspace/home/secrets/apple/` 读取：

- **macOS**：`CGO_ENABLED=0` 分别编译 `arm64` 与 `amd64` 二进制并通过 `lipo` 合并为 Universal Binary，打包 `.app`（`LSUIElement: true`，Bundle ID `com.deepen.hamclip`），由 `scripts/build-shortcuts-macos.sh` 加入快捷指令动态库与元数据（需要完整 Xcode），使用 Developer ID Application 证书加 `--options runtime --timestamp` 签名，打包 DMG 后执行 `xcrun notarytool submit --wait` 公证并 `stapler staple`。
- **Windows**：`GOOS=windows GOARCH=amd64`（及 `arm64`）零 CGO 编译并打包安装程序，签名后发布。
- **自动更新**：官网与 GitHub Releases 直发版使用 MyGo 内置 `updater` Ed25519 签名更新机制。应用启动 15 秒后后台静默检查一次，此后每小时看一次，距上次成功检查满 12 小时（含睡眠时间）就再检查，失败则 1 小时后重试；发现新版本后在托盘菜单首位显示“有新版本 X…”并发送一次系统通知（每个版本仅提醒一次，点击打开设置并弹出更新内容，手动检查不发通知，网络或 404 失败静默处理且保留已发现的待安装更新）。安装前先弹窗显示更新内容，由用户确认；内容取自更新清单的 `notes`，用 `<!-- en -->`、`<!-- zh-Hans -->` 分语言，`<!-- end -->` 之后的不显示，只按纯文本渲染。安装时设置页显示下载进度；不限总时长，由 MyGo 更新器在连续 60 秒收不到数据时判定失败。正式签名构建默认嵌入 `https://github.com/DeepenLau/HamClip/releases/latest/download/update-darwin-{arch}.json` 与 `.../update-windows-{arch}.json`，未提供更新公钥时脚本直接报错（需显式传 `--disable-updates` / `-DisableUpdates` 才可关闭）；`--app-store` 构建永不嵌入更新源。
- **每次 GitHub Release 需上传的文件**：
  - macOS：`HamClip-<version>-darwin-universal.dmg`、`HamClip-<version>-darwin-universal.tar.gz`、`update-darwin-arm64.json`、`update-darwin-amd64.json`、`SHA256SUMS.txt`。
  - Windows：`HamClip-<version>-windows-amd64.tar.gz`、`HamClip-<version>-windows-arm64.tar.gz`、`update-windows-amd64.json`、`update-windows-arm64.json`、对应的 `.zip` 与安装包（`.exe` / `.msi`），以及校验文件。

### 6.4 Mac App Store 版

- 用编译标签 `appstore` 构建（`internal/ui/edition_appstore.go`）：不显示更新相关设置，也不申请单实例锁。沙盒里没有放锁文件的位置，改由 `Info.plist` 的 `LSMultipleInstancesProhibited` 禁止重复启动。
- 权限见 `packaging/macos/AppStore.entitlements`：沙盒、联网（链接标题与图片）、只读访问用户复制的文件及其书签、与官网版相同的应用组容器。
- `scripts/release-mac-app-store.sh` 生成签名后的 `.pkg`，加 `--upload` 才会上传。证书只导入临时钥匙串，脚本结束即删除。
- `scripts/spike-sandbox-macos.sh` 用另一个标识构建同一版本，供本机沙盒测试，不会碰到已安装版本的数据。

## 7. P0 分阶段可验证交付计划

每个里程碑以独立可运行的验证门禁收尾，前一个里程碑全绿再进入下一个。

| 里程碑 | 交付内容 | 验证门禁 |
|---|---|---|
| M0：工程脚手架 | `go.mod`（锁死 `mygo` 与 `modernc.org/sqlite`）、`mygo.json`、`cmd/hamclip` 菜单栏/托盘空壳与全局快捷键呼出隐藏 | `CGO_ENABLED=0 go test ./...` 绿；macOS 启动无 Dock 图标且仅驻留菜单栏；`GOOS=windows CGO_ENABLED=0 go build ./...` 交叉编译通过 |
| M1：存储与 FTS5 引擎 | `internal/domain` 核心类型、`internal/storage` WAL 读写池、迁移、`BlobStore`、CJK Bigram FTS5 与孤儿 GC | 单测覆盖去重、`in_history` 保留、`deleted_at` 撤销与 Blob 回收；`go test -bench` 验证 10,000 条中英文搜索 <= 100 ms |
| M2：采集与隐私服务 | `ClipboardService`、`domain.Classify`（含 File 优先于 Image）、双端隐私标记拦截、忽略应用、暂停采集、可离线关闭的 `LinkMetaFetcher`、`FrontmostApp` 适配 | 单测覆盖 6 类内容判定、自写防回环、机密标记短路、暂停不补录、离线模式 0 请求；实机验证外部 `ConcealedType` 不入库 |
| M3：底部面板与卡片流 | `HamClip` 底部非激活面板、多屏定位、顶边拖拽调高持久化、6 类卡片模板、来源应用主色提取、`SetContentProtection` 录屏隐藏、卡片 `ui.DragData` 拖出 | `plugins/automation` E2E 截图验收 + 真机复核中文 IME 候选窗、触控板双指横滚、不抢原应用焦点及录屏不可见 |
| M4：粘贴与键盘工作流 | `PanelReducer` 全量 P0 快捷键、`PasteService`（macOS `CGEvent` + `permissionflow` 降级，Windows `SendInput`）、纯文本切换、`Mod+1..9` Quick Paste、多选粘贴、`Mod+O`/`R`/`N`、`Delete`+`Mod+Z` | 纯 Go 单测覆盖全部 Reducer 转换；macOS 实机跑通 PRD 验收标准第 2、4、5、6、11 条 |
| M5：收藏夹、筛选与设置 | 收藏夹增删改拖排、拖拽卡片固定、多维筛选条、4 标签设置窗口、macOS 3 步 / Windows 2 步引导、中英文本地化 | 实机验证清空历史与超期清理后收藏夹完好；全部设置重启后持久化；中英文切换正常 |
| M6：双端验收与发布流水线 | 10k 条目呼出/搜索/内存基准脚本、离线网络审计、`scripts/release-macos.sh` 签名公证 DMG、`scripts/release-windows.ps1` 与自动更新清单 | 实测呼出 <= 150 ms、搜索 <= 100 ms、空闲内存 <= 150 MB；macOS DMG 通过 `spctl --assess` 与公证校验；Windows 安装包实测启动粘贴正常 |
