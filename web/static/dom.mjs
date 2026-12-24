const ICON_PATHS = {
  folder: 'M1.75 2.5h4.4l1.35 1.5h6.75c.41 0 .75.34.75.75v6.75c0 .41-.34.75-.75.75H1.75A.75.75 0 0 1 1 11.5V3.25c0-.41.34-.75.75-.75Z',
  file: 'M2.5 1.25h6.69l4.31 4.31v9.19H2.5V1.25Zm6 .9V5.9h3.75L8.5 2.15Z',
  chevronRight: 'M6.22 3.22 5.16 4.28 7.88 7l-2.72 2.72 1.06 1.06L10 7 6.22 3.22Z',
  chevronDown: 'M3.22 5.22 2.16 6.28 8 12.12l5.84-5.84-1.06-1.06L8 9.12 3.22 5.22Z',
  refresh: 'M8 1.5a6.5 6.5 0 1 0 6.44 7.38h-1.53A5 5 0 1 1 8 3v2.25L11.75 2 8 -2.25V1.5Z',
  search: 'M6.5 1.75a4.75 4.75 0 1 0 2.93 8.49l3.16 3.17 1.06-1.06-3.17-3.16A4.75 4.75 0 0 0 6.5 1.75Zm0 1.5a3.25 3.25 0 1 1 0 6.5 3.25 3.25 0 0 1 0-6.5Z',
  download: 'M7.25 1.5h1.5v6.19l2.22-2.22 1.06 1.06L8 11.56 3.97 6.53l1.06-1.06 2.22 2.22V1.5ZM2 12.25h12v1.5H2v-1.5Z',
  branch: 'M5 1.75a1.75 1.75 0 0 0-.75 3.33v5.84a1.75 1.75 0 1 0 1.5 0V8.5h1.5a2 2 0 0 0 2-2V5.42a1.75 1.75 0 1 0-1.5 0V6.5a.5.5 0 0 1-.5.5h-1.5V5.08A1.75 1.75 0 0 0 5 1.75Zm0 1.5a.25.25 0 1 1 0 .5.25.25 0 0 1 0-.5Zm3.5 0a.25.25 0 1 1 0 .5.25.25 0 0 1 0-.5ZM5 12.25a.25.25 0 1 1 0 .5.25.25 0 0 1 0-.5Z',
  empty: 'M3 2.5h10v11H3v-11Zm1.5 1.5v8h7V4h-7Z',
};

export function icon(name, extraClass = '') {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  svg.setAttribute('class', `icon ${extraClass}`.trim());
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  path.setAttribute('d', ICON_PATHS[name] || ICON_PATHS.empty);
  path.setAttribute('fill', 'currentColor');
  svg.appendChild(path);
  return svg;
}

function appendChildren(node, children) {
  for (const child of children) {
    if (child === undefined || child === null || child === false || child === true) continue;
    if (Array.isArray(child)) {
      appendChildren(node, child);
    } else if (child instanceof Node) {
      node.appendChild(child);
    } else {
      node.appendChild(document.createTextNode(String(child)));
    }
  }
}

export function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs || {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key === 'class') {
      node.className = value;
    } else if (key === 'text') {
      node.textContent = value;
    } else if (key === 'dataset' && typeof value === 'object') {
      Object.assign(node.dataset, value);
    } else if (key === 'style' && typeof value === 'object') {
      Object.assign(node.style, value);
    } else if (key.startsWith('on') && typeof value === 'function') {
      node.addEventListener(key.slice(2).toLowerCase(), value);
    } else if (value === true) {
      node.setAttribute(key, '');
    } else {
      node.setAttribute(key, String(value));
    }
  }
  appendChildren(node, children);
  return node;
}

export function clear(node) {
  while (node.firstChild) node.removeChild(node.firstChild);
}
