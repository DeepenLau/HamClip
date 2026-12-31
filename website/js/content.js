// Copy that the page builds at runtime. Everything else lives in the HTML files.

export const IS_EN = document.documentElement.lang.toLowerCase().startsWith('en');

const NOON_IMG = new URL('../img/noon.jpg', import.meta.url).href;

// [label, macOS keys, Windows keys]. The key symbols deliberately fall back to
// the system font, so scripts/subset-font.py leaves them out of the subset.
const SHORTCUTS_ZH = [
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

const SHORTCUTS_EN = [
  ['Show or hide panel', '⇧ ⌘ V', 'Ctrl Shift V'],
  ['Paste selected card', '↩', 'Enter'],
  ['Paste as plain text', '⇧ ↩', 'Shift Enter'],
  ['Paste first nine cards', '⌘ 1–9', 'Ctrl 1–9'],
  ['Toggle paste queue', '⇧ ⌘ C', 'Ctrl Shift C'],
  ['Paste whole queue', '⌃ ⌥ ⌘ V', 'Ctrl Alt Shift V'],
  ['Search history', '⌘ F', 'Ctrl F'],
  ['Quick preview', 'Space', 'Space'],
  ['Edit clip', '⌘ E', 'Ctrl E'],
  ['Switch collections', '⌘ ←→', 'Ctrl ←→'],
  ['Lock collections now', '⇧ ⌘ L', 'Ctrl Shift L'],
  ['Undo delete', '⌘ Z', 'Ctrl Z'],
];

export const SHORTCUTS = IS_EN ? SHORTCUTS_EN : SHORTCUTS_ZH;

// [card kind, label]. The kind matches Cards.LIST[].k, so the wall can light up
// the matching cards. The first one starts selected.
export const FILTERS = IS_EN
  ? [
      ['image', 'Images'],
      ['text', 'Text'],
      ['code', 'Code'],
      ['color', 'Colors'],
      ['link', 'Links & Files'],
    ]
  : [
      ['image', '图片'],
      ['text', '文本'],
      ['code', '代码'],
      ['color', '颜色'],
      ['link', '链接和文件'],
    ];

// Panel display modes shown in the #layout interactive preview.
export const LAYOUT_MODES = IS_EN
  ? [
      { id: 'horizontal', label: 'Horizontal', copy: 'Docks along the bottom edge with wide cards, keeping your active window clear. Press ⌘1–9 to paste.' },
      { id: 'cards', label: 'Card Stack', copy: 'Opens a vertical card stream right beside your text caret, with app color accents and image thumbnails.' },
      { id: 'split', label: 'Split Preview', copy: 'A compact list on the left and full preview on the right, handy for comparing long notes or code.' },
      { id: 'accordion', label: 'Focus Expand', copy: 'A slim window beside your cursor that expands only the selected item and collapses the rest to one line.' },
    ]
  : [
      { id: 'horizontal', label: '横屏', copy: '默认底部横排，沿屏幕底边展开大卡片，不遮上方正在看的内容，按 ⌘1–9 直接粘贴。' },
      { id: 'cards', label: '卡片流', copy: '竖屏卡片流贴在输入光标旁，保留来源色条与图片缩略图；没有文本光标时跟随鼠标。' },
      { id: 'split', label: '分栏预览', copy: '左侧紧凑列表速览多条，右侧实时展示当前条目的完整内容与粘贴按钮，对比长文顺手。' },
      { id: 'accordion', label: '焦点展开', copy: '窄窗贴靠光标几乎不遮正文，仅展开当前焦点条目，其余缩成单行，上下键飞快翻找。' },
    ];

export const LAYOUT_ANCHORS = IS_EN
  ? [
      { id: 'caret', label: 'Near Text Caret' },
      { id: 'mouse', label: 'No Caret · Follow Mouse' },
    ]
  : [
      { id: 'caret', label: '输入光标旁' },
      { id: 'mouse', label: '无光标 · 跟鼠标' },
    ];

export const LAYOUT_CLIPS = IS_EN
  ? [
      { app: 'Chat', color: '#C2185B', ago: 'Just now', slot: '⌘1', short: 'Confirm plan by Fri 18:00', body: 'Confirm plan by Fri 18:00 so we ship on Monday.', meta: '47 chars', kind: 'text' },
      { app: 'Photos', color: '#2E9E63', ago: '4m ago', slot: '⌘2', short: '1440 × 900 Coast Photo', body: '1440 × 900', meta: '1440 × 900', kind: 'image', img: NOON_IMG },
      { app: 'Color', color: '#7A4FD0', ago: '9m ago', slot: '⌘3', short: '#12B981', body: '#12B981', meta: '18, 185, 129', kind: 'color' },
      { app: 'Editor', color: '#6B4FD8', ago: '12m ago', slot: '⌘4', short: 'func Select(i int)', body: 'func Select(i int) {\n  if i < 0 { return }\n  r.selected = i\n}', meta: '56 chars', kind: 'code' },
    ]
  : [
      { app: '聊天', color: '#C2185B', ago: '刚刚', slot: '⌘1', short: '周五 18:00 前确认方案', body: '周五 18:00 前确认方案，下周一发新版。', meta: '20 个字符', kind: 'text' },
      { app: '照片', color: '#2E9E63', ago: '4 分钟前', slot: '⌘2', short: '1440 × 900 海岸风景', body: '1440 × 900', meta: '1440 × 900', kind: 'image', img: NOON_IMG },
      { app: '取色器', color: '#7A4FD0', ago: '9 分钟前', slot: '⌘3', short: '#12B981', body: '#12B981', meta: '18, 185, 129', kind: 'color' },
      { app: '编辑器', color: '#6B4FD8', ago: '12 分钟前', slot: '⌘4', short: 'func Select(i int)', body: 'func Select(i int) {\n  if i < 0 { return }\n  r.selected = i\n}', meta: '56 个字符', kind: 'code' },
    ];

export const UI_TEXT = IS_EN
  ? {
      queueNext: 'Paste next',
      queueReset: 'All pasted, run again',
      lock: 'Lock',
      unlock: 'Unlock',
      buyNow: 'Buy HamClip Plus · $9.9',
      buyNowSale: 'Buy HamClip Plus · $4.95',
      demoTime: 'Wed 14:50',
      demoDocTitle: 'Reply to the team',
      demoDocLead: 'Please confirm by ',
      demoDocHi: 'Fri 18:00',
      demoDocTail: 'before Monday launch',
      demoPointer: 'No caret · follows cursor',
      demoSearch: 'Search…',
      demoTabHistory: 'History',
      demoTabHistoryFull: 'Clipboard History',
      demoTabSnippetsShort: 'Snippets',
      demoTabSnippets: 'Snippets',
      demoTabColors: 'Colors',
      demoTabCmds: 'Commands',
      demoPaste: 'Paste ↩',
      demoToHoriz: 'Switch to horizontal',
      demoToVert: 'Switch to vertical',
      demoImgAlt: 'Coast photo thumbnail',
    }
  : {
      queueNext: '贴出下一张',
      queueReset: '贴完了，再来一遍',
      lock: '锁上',
      unlock: '打开',
      buyNow: '购买 HamClip Plus · $9.9',
      buyNowSale: '购买 HamClip Plus · $4.95',
      demoTime: '周三 14:50',
      demoDocTitle: '写给团队的回复',
      demoDocLead: '请在',
      demoDocHi: '周五 18:00',
      demoDocTail: '前确认排期',
      demoPointer: '无光标 · 跟随鼠标',
      demoSearch: '搜索…',
      demoTabHistory: '历史',
      demoTabHistoryFull: '剪贴板历史',
      demoTabSnippetsShort: '常用',
      demoTabSnippets: '常用回复',
      demoTabColors: '配色',
      demoTabCmds: '命令',
      demoPaste: '粘贴 ↩',
      demoToHoriz: '切换到横屏',
      demoToVert: '切换到竖屏',
      demoImgAlt: '海岸风景缩略图',
    };
