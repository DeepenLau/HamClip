// Dark / light switch. The head of each page already picked the starting theme
// from localStorage so the page never flashes; this keeps it in step afterwards.

const STORAGE_KEY = 'hamclip-theme';
const root = document.documentElement;
const isEn = root.lang.toLowerCase().startsWith('en');
const button = document.getElementById('themeBtn');
const label = document.getElementById('themeLbl');

let dark = root.dataset.theme === 'dark';

export const isDark = () => dark;

function syncButton() {
  if (!button) return;
  button.setAttribute('aria-pressed', String(dark));
  if (label) {
    label.textContent = dark ? (isEn ? 'Light' : '浅色') : (isEn ? 'Dark' : '深色');
  }
}

function setTheme(next, remember) {
  dark = !!next;
  if (dark) root.dataset.theme = 'dark';
  else delete root.dataset.theme;
  if (remember) {
    try {
      localStorage.setItem(STORAGE_KEY, dark ? 'dark' : 'light');
    } catch {}
  }
  syncButton();
}

export function initTheme() {
  syncButton();
  if (button) button.onclick = () => setTheme(!dark, true);
  // Follow the system only while the visitor has not chosen for themselves.
  matchMedia('(prefers-color-scheme:dark)').addEventListener('change', e => {
    try {
      if (!localStorage.getItem(STORAGE_KEY)) setTheme(e.matches, false);
    } catch {}
  });
}
