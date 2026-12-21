# OpenPaste

macOS 原生剪贴板管理器（Swift：AppKit 非激活面板 + SwiftUI），面向 macOS 14+，非沙盒直接分发，纯本地存储（SQLite + FTS5）。

## 硬规则

- **禁止提交凭据**：Apple 签名证书、`.p8` 私钥、`.env`、Sparkle 私钥均不得进入仓库；本机共享 Apple 凭据统一从 `~/workspace/home/secrets/apple/` 读取。
- **不引入专有素材**：代码、图标、文案和视觉资源全部原创。
- **保持纯本地与非沙盒边界**：当前不做 iOS 端与 CloudKit 同步，数据层直接围绕 SQLite + FTS5 与本机缓存设计；直接粘贴走 `CGEvent` + 辅助功能权限。

## 按需文档

