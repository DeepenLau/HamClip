# HamClip

跨平台桌面剪贴板管理器（macOS 14+ 与 Windows 10/11），纯 Go 零 CGO 实现（`github.com/egoist/mygo` 非激活面板 + `package ui` GPU 原生渲染 + `modernc.org/sqlite` FTS5），官网与 GitHub Releases 直接分发，数据默认只存本机。

## 硬规则

- **禁止提交凭据**：Apple 签名证书、`.p8` 私钥、Windows 代码签名证书、`.env`、自动更新私钥均不得进入仓库；本机共享 Apple 凭据统一从 `~/workspace/home/secrets/apple/` 读取。
- **不引入专有素材**：代码、图标、文案、音效和视觉资源全部原创。
- **本地优先、零 CGO 与框架隔离边界**：数据默认只存本机。规划中的同步只走用户自己的 iCloud（CloudKit 私有数据库），仅限 macOS，默认关闭，由用户主动开启；Windows 保持单机，不做同步；不自建服务器，不引入第三方云。iOS 版后续再开发，当前不为其增加抽象。数据层直接围绕纯 Go SQLite（`modernc.org/sqlite` + FTS5）与本机缓存设计；直接粘贴通过各平台薄适配层实现（macOS `CGEvent` + 辅助功能权限，Windows `SendInput`）；`internal/domain` 与 `internal/storage` 严禁依赖 `mygo/ui`。
- **旧名标识不改**：应用原名 OpenPaste。Bundle ID 与应用组（`com.deepen.openpaste`）、数据目录名 `OpenPaste`、数据库 `openpaste.sqlite`、剪贴板标记 `org.openpaste.internal` 关系到已安装用户的历史与授权，保持原样。

## 按需文档

- P0 架构、SQLite Schema、状态机与交付计划：`docs/tech-design-p0.md`
