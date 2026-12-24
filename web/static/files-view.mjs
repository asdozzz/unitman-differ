import { el, clear, icon } from './dom.mjs';
import { buildQuery } from './state.mjs';
import { rawUrl, downloadUrl, zipUrl } from './api.mjs';
import { formatBytes } from './format.mjs';

function hrefFor(state) {
  return `/${buildQuery(state)}`;
}

function projectHref(projectId) {
  return hrefFor({ project: projectId, path: '', view: 'files', q: '' });
}

function fileHref(projectId, path) {
  return hrefFor({ project: projectId, path, view: 'files', q: '' });
}

function isPlainLeftClick(event) {
  return !event.defaultPrevented
    && event.button === 0
    && !event.metaKey
    && !event.ctrlKey
    && !event.shiftKey
    && !event.altKey;
}

export function renderProjectList(projects, onOpenProject) {
  const view = el('section', { class: 'projects-view' });
  view.append(el(
    'div',
    { class: 'page-head' },
    el('h1', {}, 'Проекты'),
    el(
      'p',
      { class: 'muted' },
      projects.length
        ? 'Выберите проект, чтобы посмотреть файлы и изменения.'
        : 'В смонтированной директории пока нет проектов.',
    ),
  ));

  if (!projects.length) {
    view.append(el(
      'div',
      { class: 'empty-state' },
      icon('empty', 'empty-icon'),
      el('h2', {}, 'Пусто'),
      el('p', {}, 'Добавьте папки с проектами в директорию и нажмите «Обновить».'),
    ));
    return view;
  }

  const list = el('div', { class: 'project-list' });
  for (const project of projects) {
    const link = el(
      'a',
      {
        class: 'project-row',
        href: projectHref(project.id),
        onClick: (event) => {
          if (!isPlainLeftClick(event)) return;
          event.preventDefault();
          onOpenProject(project.id);
        },
      },
      el('span', { class: 'project-icon' }, icon('folder')),
      el('span', { class: 'project-name' }, project.name),
      project.git
        ? el('span', { class: 'badge badge-git' }, icon('branch'), project.branch || 'git')
        : el('span', { class: 'badge' }, 'без git'),
    );
    list.append(link);
  }
  view.append(list);
  return view;
}

function treePadding(depth) {
  return { paddingLeft: `${8 + depth * 14}px` };
}

function renderEntries(parent, dir, depth, opts) {
  const entries = opts.treeCache.get(dir);
  if (!entries) return;

  for (const entry of entries) {
    if (entry.type === 'dir') {
      const expanded = opts.expandedDirs.has(entry.path);
      const toggle = el(
        'button',
        {
          type: 'button',
          class: 'tree-toggle',
          'aria-expanded': expanded ? 'true' : 'false',
          title: expanded ? 'Свернуть' : 'Развернуть',
          onClick: () => opts.onToggleDir(entry.path),
        },
        icon(expanded ? 'chevronDown' : 'chevronRight', 'chevron'),
        icon('folder', 'folder-icon'),
        el('span', { class: 'tree-name' }, entry.name),
      );
      const zip = el(
        'a',
        {
          class: 'tree-action icon-btn',
          href: zipUrl(opts.project.id, entry.path),
          title: `Скачать «${entry.name}» в zip`,
          'aria-label': `Скачать «${entry.name}» в zip`,
        },
        icon('download'),
      );
      parent.append(el('div', { class: 'tree-row', style: treePadding(depth) }, toggle, zip));
      if (expanded) {
        if (opts.treeCache.has(entry.path)) {
          renderEntries(parent, entry.path, depth + 1, opts);
        } else {
          parent.append(el('div', { class: 'tree-loading', style: treePadding(depth + 1) }, 'Загрузка…'));
        }
      }
    } else {
      const selected = opts.selectedPath === entry.path;
      const link = el(
        'a',
        {
          class: `tree-link${selected ? ' is-selected' : ''}`,
          href: fileHref(opts.project.id, entry.path),
          'aria-current': selected ? 'page' : null,
          onClick: (event) => {
            if (!isPlainLeftClick(event)) return;
            event.preventDefault();
            opts.onOpenFile(entry.path);
          },
        },
        icon('file'),
        el('span', { class: 'tree-name' }, entry.name),
      );
      const download = el(
        'a',
        {
          class: 'tree-action icon-btn',
          href: downloadUrl(opts.project.id, entry.path),
          title: `Скачать «${entry.name}»`,
          'aria-label': `Скачать «${entry.name}»`,
        },
        icon('download'),
      );
      parent.append(el('div', { class: `tree-row${selected ? ' is-selected' : ''}`, style: treePadding(depth) }, link, download));
    }
  }
}

export function renderSidebar(container, opts) {
  clear(container);
  container.append(el(
    'div',
    { class: 'sidebar-head' },
    el('span', { class: 'sidebar-title' }, 'Файлы проекта'),
    el(
      'a',
      {
        class: 'icon-btn',
        href: zipUrl(opts.project.id),
        title: 'Скачать проект в zip',
        'aria-label': 'Скачать проект в zip',
      },
      icon('download'),
    ),
  ));
  container.append(el(
    'div',
    { class: 'tree-root-row' },
    icon('folder', 'folder-icon'),
    el('span', { class: 'tree-name' }, opts.project.name),
  ));
  const tree = el('div', { class: 'tree', role: 'tree' });
  renderEntries(tree, '', 0, opts);
  container.append(tree);
}

function renderTextPreview(content) {
  if (!content) {
    return el('div', { class: 'file-panel' }, el('div', { class: 'empty-file' }, 'Пустой файл'));
  }
  const lines = content.split('\n');
  if (lines.length && lines[lines.length - 1] === '') lines.pop();
  const rows = el('div', { class: 'code-rows' });
  lines.forEach((line, index) => {
    rows.append(el(
      'div',
      { class: 'code-row' },
      el('span', { class: 'line-no' }, String(index + 1)),
      el('span', { class: 'line-code' }, line === '' ? ' ' : line),
    ));
  });
  return el('div', { class: 'file-panel' }, el('div', { class: 'code-scroll' }, rows));
}

function renderEmptyState(iconName, title, text) {
  return el(
    'div',
    { class: 'empty-state' },
    icon(iconName, 'empty-icon'),
    el('h2', {}, title),
    text ? el('p', {}, text) : null,
  );
}

export function renderFilePreview({ project, path, preview, fileError }) {
  if (fileError) {
    return el('section', { class: 'file-section' }, renderEmptyState('file', 'Файл недоступен', fileError));
  }
  if (!path) {
    return el(
      'section',
      { class: 'file-section' },
      renderEmptyState(
        'file',
        'Выберите файл',
        'Файлы проекта находятся в дереве слева. Кнопка «Обновить» подтянет новые файлы и изменения.',
      ),
    );
  }
  if (!preview) {
    return el('section', { class: 'file-section' }, renderEmptyState('file', 'Загрузка файла…', ''));
  }

  const segments = path.split('/');
  const basename = segments[segments.length - 1];
  const crumbs = el('nav', { class: 'breadcrumbs', 'aria-label': 'Путь к файлу' });
  segments.forEach((segment, index) => {
    if (index > 0) crumbs.append(el('span', { class: 'crumb-sep' }, '/'));
    crumbs.append(el('span', { class: index === segments.length - 1 ? 'crumb-current' : 'crumb' }, segment));
  });
  const header = el(
    'div',
    { class: 'file-header' },
    crumbs,
    el(
      'div',
      { class: 'file-actions' },
      el('span', { class: 'file-size' }, formatBytes(preview.size)),
      el(
        'a',
        { class: 'btn btn-sm', href: downloadUrl(project.id, path) },
        icon('download'),
        'Скачать',
      ),
    ),
  );

  let body;
  switch (preview.kind) {
    case 'text':
      body = renderTextPreview(preview.content || '');
      break;
    case 'image':
      body = el(
        'div',
        { class: 'image-panel' },
        el('img', {
          class: 'image-preview',
          src: rawUrl(project.id, path),
          alt: basename,
          loading: 'lazy',
        }),
      );
      break;
    case 'binary':
      body = el(
        'div',
        { class: 'file-panel' },
        el('div', { class: 'notice' }, 'Бинарный файл — предпросмотр недоступен. Скачайте файл, чтобы открыть его.'),
      );
      break;
    case 'too_large':
      body = el(
        'div',
        { class: 'file-panel' },
        el('div', { class: 'notice' }, 'Файл больше 2 МиБ — предпросмотр недоступен. Скачайте файл, чтобы открыть его.'),
      );
      break;
    default:
      body = el('div', { class: 'file-panel' }, el('div', { class: 'notice' }, 'Предпросмотр недоступен.'));
  }

  return el('section', { class: 'file-section' }, header, body);
}
