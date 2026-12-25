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
