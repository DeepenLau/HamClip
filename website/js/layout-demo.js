// Interactive desktop stage for the #layout section: switches live between
// horizontal bottom dock and the three vertical styles (cards, split,
// accordion), plus caret vs mouse-pointer anchoring. Works with or without
// WebGL2.

import { LAYOUT_ANCHORS, LAYOUT_CLIPS, LAYOUT_MODES, UI_TEXT } from './content.js';

const ICON_HORIZ = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="1.8" y="4.2" width="5" height="7.6" rx="1.4"/><rect x="9.2" y="4.2" width="5" height="7.6" rx="1.4"/></svg>';
const ICON_VERT = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="2.2" width="11" height="4.6" rx="1.4"/><rect x="2.5" y="9.2" width="11" height="4.6" rx="1.4"/></svg>';
const POINTER_SVG = '<svg width="15" height="19" viewBox="0 0 14 18" fill="none" aria-hidden="true"><path d="M1 1.5L1 14.5L4.5 11.2L7.2 16.5L9.4 15.4L6.8 10.2L11.6 10.2L1 1.5Z" fill="#111827" stroke="#ffffff" stroke-width="1.4" stroke-linejoin="round"/></svg>';

function escapeHTML(str) {
  return str.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function renderVerticalBody(style, activeIdx) {
  const sel = LAYOUT_CLIPS[activeIdx] || LAYOUT_CLIPS[0];

  if (style === 'split') {
    const rows = LAYOUT_CLIPS.map((c, i) => `
      <button type="button" class="ld-srow${i === activeIdx ? ' is-sel' : ''}" data-ld-clip="${i}">
        <span class="ld-dot" style="--c:${c.color}"></span>
        <span class="ld-lbl">${escapeHTML(c.short)}</span>
        <span class="ld-slot">${c.slot}</span>
      </button>`).join('');
    let detail = `<div class="ld-prb${sel.kind === 'code' ? ' is-code' : ''}">${escapeHTML(sel.body).replace(/\n/g, '<br>')}</div>`;
    if (sel.kind === 'image') {
      detail = `<div class="ld-prb is-media"><img class="ld-img" src="${sel.img}" alt="${UI_TEXT.demoImgAlt}"></div>`;
    } else if (sel.kind === 'color') {
      detail = `<div class="ld-prb is-media"><div class="ld-swatch">${sel.body}</div></div>`;
    }
    return `
      <div class="ld-chrome">
        <span class="ld-search">${UI_TEXT.demoSearch}</span>
        <span class="ld-tabs"><b class="is-on">${UI_TEXT.demoTabHistory}</b><i>${UI_TEXT.demoTabSnippetsShort}</i><i>${UI_TEXT.demoTabColors}</i></span>
        <button type="button" class="ld-swap" data-ld-toggle="1" aria-label="${UI_TEXT.demoToHoriz}">${ICON_HORIZ}</button>
      </div>
      <div class="ld-split">
        <div class="ld-slist">${rows}</div>
        <div class="ld-preview">
          <div class="ld-prh"><span class="ld-dot" style="--c:${sel.color}"></span><b>${sel.app}</b><span>${sel.ago}</span></div>
          ${detail}
          <div class="ld-prf"><span>${sel.meta}</span><span class="ld-paste">${UI_TEXT.demoPaste}</span></div>
        </div>
      </div>`;
  }

  if (style === 'accordion') {
    const items = LAYOUT_CLIPS.map((c, i) => {
      if (i === activeIdx) {
        let mid = `<div class="ld-ab">${escapeHTML(c.short)}</div>`;
        if (c.kind === 'image') mid = `<div class="ld-ab is-media"><img class="ld-img" src="${c.img}" alt="${UI_TEXT.demoImgAlt}"></div>`;
        else if (c.kind === 'color') mid = `<div class="ld-ab is-media"><div class="ld-swatch">${c.body}</div></div>`;
        else if (c.kind === 'code') mid = `<div class="ld-ab is-code">${escapeHTML(c.short)}</div>`;
        return `
          <div class="ld-aexp">
            <div class="ld-prh"><span class="ld-dot" style="--c:${c.color}"></span><b>${c.app}</b><span>${c.ago}</span></div>
            ${mid}
            <div class="ld-prf"><span>${c.meta}</span><span class="ld-paste">${UI_TEXT.demoPaste}</span></div>
          </div>`;
      }
      return `
        <button type="button" class="ld-aslim" data-ld-clip="${i}">
          <span class="ld-dot" style="--c:${c.color}"></span>
          <span class="ld-lbl">${escapeHTML(c.short)}</span>
          <span class="ld-slot">${c.slot}</span>
        </button>`;
    }).join('');
    return `
      <div class="ld-chrome">
        <span class="ld-search">${UI_TEXT.demoSearch}</span>
        <button type="button" class="ld-swap" data-ld-toggle="1" aria-label="${UI_TEXT.demoToHoriz}">${ICON_HORIZ}</button>
      </div>
      <div class="ld-tabs"><b class="is-on">${UI_TEXT.demoTabHistory}</b><i>${UI_TEXT.demoTabSnippets}</i><i>${UI_TEXT.demoTabColors}</i></div>
      <div class="ld-alist">${items}</div>`;
  }

  const cards = LAYOUT_CLIPS.map((c, i) => {
    let body = `<div class="ld-ctxt${c.kind === 'code' ? ' is-code' : ''}">${escapeHTML(c.short)}</div>`;
    if (c.kind === 'image') body = `<div class="ld-cmix"><img class="ld-thumb" src="${c.img}" alt="${UI_TEXT.demoImgAlt}"><span class="ld-ctxt">${c.meta}</span></div>`;
    else if (c.kind === 'color') body = `<div class="ld-cmix"><span class="ld-chip"></span><span class="ld-ctxt is-bold">${c.body}</span></div>`;
    return `
      <button type="button" class="ld-vcard${i === activeIdx ? ' is-sel' : ''}" data-ld-clip="${i}">
        <div class="ld-vh"><span class="ld-dot" style="--c:${c.color}"></span><b>${c.app}</b><span>${c.slot}</span></div>
        ${body}
      </button>`;
  }).join('');
  return `
    <div class="ld-chrome">
      <span class="ld-search">${UI_TEXT.demoSearch}</span>
      <button type="button" class="ld-swap" data-ld-toggle="1" aria-label="${UI_TEXT.demoToHoriz}">${ICON_HORIZ}</button>
    </div>
    <div class="ld-tabs"><b class="is-on">${UI_TEXT.demoTabHistory}</b><i>${UI_TEXT.demoTabSnippets}</i><i>${UI_TEXT.demoTabCmds}</i></div>
    <div class="ld-vlist">${cards}</div>`;
}

function renderHorizontalDock() {
  const [c0, c1, c2] = LAYOUT_CLIPS;
  return `
    <div class="ld-hdock">
      <div class="ld-chrome">
        <span class="ld-search ld-search-sm">${UI_TEXT.demoSearch}</span>
        <span class="ld-tabs"><b class="is-on">${UI_TEXT.demoTabHistoryFull}</b><i>${UI_TEXT.demoTabSnippets}</i><i>${UI_TEXT.demoTabColors}</i></span>
        <button type="button" class="ld-swap ld-swap-end" data-ld-toggle="1" aria-label="${UI_TEXT.demoToVert}">${ICON_VERT}</button>
      </div>
      <div class="ld-hcards">
        <div class="ld-hcard">
          <div class="ld-vh"><span class="ld-dot" style="--c:${c0.color}"></span><b>${c0.app}</b><span>${c0.slot}</span></div>
          <div class="ld-htxt">${escapeHTML(c0.short)}</div>
        </div>
        <div class="ld-hcard">
          <div class="ld-vh"><span class="ld-dot" style="--c:${c1.color}"></span><b>${c1.app}</b><span>${c1.slot}</span></div>
          <img class="ld-img" src="${c1.img}" alt="${UI_TEXT.demoImgAlt}">
        </div>
        <div class="ld-hcard">
          <div class="ld-vh"><span class="ld-dot" style="--c:${c2.color}"></span><b>${c2.app}</b><span>${c2.slot}</span></div>
          <div class="ld-swatch">${c2.body}</div>
        </div>
      </div>
    </div>`;
}

export function initLayoutDemo(onChange) {
  const modesEl = document.getElementById('layoutModes');
  const anchorsEl = document.getElementById('layoutAnchors');
  const copyEl = document.getElementById('layoutCopy');
  const stageEl = document.getElementById('layoutStage');
  if (!modesEl || !anchorsEl || !stageEl) return { mode: () => 'split' };

  let mode = 'split';
  let lastVertical = 'split';
  let anchor = 'caret';
  let clipIndex = 0;

  modesEl.innerHTML = LAYOUT_MODES.map(
    m => `<button class="k" type="button" data-mode="${m.id}" aria-pressed="${m.id === mode}">${m.label}</button>`,
  ).join('');
  anchorsEl.innerHTML = LAYOUT_ANCHORS.map(
    a => `<button class="k k-sm" type="button" data-anchor="${a.id}" aria-pressed="${a.id === anchor}">${a.label}</button>`,
  ).join('');

  stageEl.innerHTML = `
    <div class="ld-menubar"><span>${UI_TEXT.demoTime}</span></div>
    <div class="ld-doc">
      <div class="ld-doctitle">${UI_TEXT.demoDocTitle}</div>
      <div class="ld-docline">${UI_TEXT.demoDocLead}<span class="ld-hi">${UI_TEXT.demoDocHi}</span><br>${UI_TEXT.demoDocTail}<span class="ld-caret"></span></div>
    </div>
    <div class="ld-pointer">${POINTER_SVG}<span class="ld-ptag">${UI_TEXT.demoPointer}</span></div>
    <div class="ld-mount"></div>`;

  const mountEl = stageEl.querySelector('.ld-mount');
  const modeButtons = [...modesEl.querySelectorAll('.k')];
  const anchorButtons = [...anchorsEl.querySelectorAll('.k')];

  function render() {
    const isHoriz = mode === 'horizontal';
    const spec = LAYOUT_MODES.find(m => m.id === mode) || LAYOUT_MODES[0];
    if (copyEl) copyEl.textContent = spec.copy;

    modeButtons.forEach(b => b.setAttribute('aria-pressed', String(b.dataset.mode === mode)));
    anchorButtons.forEach(b => {
      b.setAttribute('aria-pressed', String(b.dataset.anchor === anchor));
      b.disabled = isHoriz;
    });
    anchorsEl.classList.toggle('is-dim', isHoriz);

    stageEl.dataset.mode = mode;
    stageEl.dataset.anchor = isHoriz ? 'caret' : anchor;

    if (isHoriz) {
      mountEl.innerHTML = renderHorizontalDock();
    } else {
      mountEl.innerHTML = `<div class="ld-vshell is-${mode}">${renderVerticalBody(mode, clipIndex)}</div>`;
    }
    onChange?.(mode);
  }

  modesEl.addEventListener('click', e => {
    const btn = e.target.closest('[data-mode]');
    if (!btn) return;
    mode = btn.dataset.mode;
    if (mode !== 'horizontal') lastVertical = mode;
    render();
  });

  anchorsEl.addEventListener('click', e => {
    const btn = e.target.closest('[data-anchor]');
    if (!btn || btn.disabled) return;
    anchor = btn.dataset.anchor;
    render();
  });

  stageEl.addEventListener('click', e => {
    const pick = e.target.closest('[data-ld-clip]');
    if (pick) {
      clipIndex = Number(pick.dataset.ldClip);
      render();
      return;
    }
    if (e.target.closest('[data-ld-toggle]')) {
      mode = mode === 'horizontal' ? lastVertical : 'horizontal';
      render();
    }
  });

  render();
  return { mode: () => mode };
}
