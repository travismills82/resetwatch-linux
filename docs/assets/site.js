'use strict';

const theme = document.querySelector('#theme');
const root = document.documentElement;
const systemTheme = matchMedia('(prefers-color-scheme: dark)');
function updateThemeLabel() {
  const dark = root.dataset.theme === 'dark';
  theme.setAttribute('aria-label', dark ? 'Use light theme' : 'Use dark theme');
}
theme.hidden = false;
theme.addEventListener('click', () => {
  const isDark = root.dataset.theme === 'dark';
  root.dataset.manual = 'true';
  root.dataset.theme = isDark ? 'light' : 'dark';
  try { localStorage.setItem('resetwatch-theme', root.dataset.theme); } catch {}
  updateThemeLabel();
});
systemTheme.addEventListener('change', event => {
  if (!root.dataset.manual) {
    root.dataset.theme = event.matches ? 'dark' : 'light';
    updateThemeLabel();
  }
});
updateThemeLabel();

const toggle = document.querySelector('#menu-toggle');
const bar = toggle.closest('.bar');
toggle.hidden = false;
function menu(open) {
  toggle.setAttribute('aria-expanded', String(open));
  bar.classList.toggle('expanded', open);
}
toggle.addEventListener('click', event => {
  const opening = !bar.classList.contains('expanded');
  menu(opening);
  if (opening && event.detail === 0) bar.querySelector('nav a').focus();
});
document.addEventListener('click', event => {
  if (!toggle.contains(event.target)) menu(false);
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && bar.classList.contains('expanded')) {
    menu(false);
    toggle.focus();
  }
});
bar.addEventListener('focusout', event => {
  if (!bar.contains(event.relatedTarget)) menu(false);
});

const viewer = document.querySelector('#viewer');
if (viewer && typeof viewer.showModal === 'function') {
  const slides = [...document.querySelectorAll('.shots [data-shot]')];
  const image = viewer.querySelector('img');
  const title = viewer.querySelector('#viewer-title');
  const original = viewer.querySelector('#original');
  const [closeButton, previous, next] = viewer.querySelectorAll('button');
  let current = 0;
  function show(index) {
    current = (index + slides.length) % slides.length;
    const link = slides[current];
    const thumbnail = link.querySelector('img');
    image.alt = thumbnail.alt;
    image.src = thumbnail.src;
    original.href = link.href;
    title.textContent = link.dataset.title;
  }
  for (const link of document.querySelectorAll('[data-shot]')) {
    link.addEventListener('click', event => {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button !== 0) return;
      event.preventDefault();
      show(slides.findIndex(slide => slide.dataset.shot === link.dataset.shot));
      viewer.showModal();
    });
  }
  previous.addEventListener('click', () => show(current - 1));
  next.addEventListener('click', () => show(current + 1));
  closeButton.addEventListener('click', () => viewer.close());
  viewer.addEventListener('click', event => {
    if (event.target === viewer) viewer.close();
  });
  viewer.addEventListener('keydown', event => {
    if (event.key === 'ArrowRight') show(current + 1);
    if (event.key === 'ArrowLeft') show(current - 1);
  });
}

// Jekyll renders Markdown task lists as disabled inputs followed by unwrapped text.
for (const box of document.querySelectorAll('.task-list-item-checkbox')) {
  const item = box.closest('li');
  if (item && !box.labels.length) {
    const label = document.createElement('label');
    label.append(...item.childNodes);
    item.append(label);
  }
}

// Allow keyboard scrolling without adding tab stops to blocks that already fit.
if ('ResizeObserver' in window) {
  const observer = new ResizeObserver(entries => {
    for (const { target } of entries) {
      if (target.scrollWidth > target.clientWidth) target.tabIndex = 0;
      else target.removeAttribute('tabindex');
    }
  });
  document.querySelectorAll('.reader pre, .reader table').forEach(block => observer.observe(block));
}
