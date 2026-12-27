// Copy that the page builds at runtime. Everything else lives in index.html.

// [label, macOS keys, Windows keys]. The key symbols deliberately fall back to
// the system font, so scripts/subset-font.py leaves them out of the subset.
export const SHORTCUTS = [
  ['呼出或收起面板', '⇧ ⌘ V', 'Ctrl Shift V'],
  ['粘贴选中的卡片', '↩', 'Enter'],
  ['只粘文字', '⇧ ↩', 'Shift Enter'],
  ['粘贴前九张之一', '⌘ 1–9', 'Ctrl 1–9'],
  ['打开粘贴队列', '⇧ ⌘ C', 'Ctrl Shift C'],
  ['粘贴整个队列', '⌃ ⌥ ⌘ V', 'Ctrl Alt Shift V'],
  ['搜索', '⌘ F', 'Ctrl F'],
  ['预览', '空格', '空格'],
  ['编辑', '⌘ E', 'Ctrl E'],
  ['切换收藏夹', '⌘ ←→', 'Ctrl ←→'],
  ['立即锁定收藏夹', '⇧ ⌘ L', 'Ctrl Shift L'],
  ['撤销删除', '⌘ Z', 'Ctrl Z'],
];

// [card kind, label]. The kind matches Cards.LIST[].k, so the wall can light up
// the matching cards. The first one starts selected.
export const FILTERS = [
  ['image', '图片'],
  ['text', '文本'],
  ['code', '代码'],
  ['color', '颜色'],
  ['link', '链接和文件'],
];

// Panel display modes shown in the #layout interactive preview.
export const LAYOUT_MODES = [
  { id: 'horizontal', label: '横屏', copy: '默认底部横排，沿屏幕底边展开大卡片，不遮上方正在看的内容，按 ⌘1–9 直接粘贴。' },
  { id: 'cards', label: '卡片流', copy: '竖屏卡片流贴在输入光标旁，保留来源色条与图片缩略图；没有文本光标时跟随鼠标。' },
  { id: 'split', label: '分栏预览', copy: '左侧紧凑列表速览多条，右侧实时展示当前条目的完整内容与粘贴按钮，对比长文顺手。' },
  { id: 'accordion', label: '焦点展开', copy: '窄窗贴靠光标几乎不遮正文，仅展开当前焦点条目，其余缩成单行，上下键飞快翻找。' },
];

export const LAYOUT_ANCHORS = [
  { id: 'caret', label: '输入光标旁' },
  { id: 'mouse', label: '无光标 · 跟鼠标' },
];

export const LAYOUT_CLIPS = [
  { app: '聊天', color: '#C2185B', ago: '刚刚', slot: '⌘1', short: '周五 18:00 前确认方案', body: '周五 18:00 前确认方案，下周一发新版。', meta: '20 个字符', kind: 'text' },
  { app: '照片', color: '#2E9E63', ago: '4 分钟前', slot: '⌘2', short: '1440 × 900 海岸风景', body: '1440 × 900', meta: '1440 × 900', kind: 'image', img: './img/noon.jpg' },
  { app: '取色器', color: '#7A4FD0', ago: '9 分钟前', slot: '⌘3', short: '#12B981', body: '#12B981', meta: '18, 185, 129', kind: 'color' },
  { app: '编辑器', color: '#6B4FD8', ago: '12 分钟前', slot: '⌘4', short: 'func Select(i int)', body: 'func Select(i int) {\n  if i < 0 { return }\n  r.selected = i\n}', meta: '56 个字符', kind: 'code' },
];
