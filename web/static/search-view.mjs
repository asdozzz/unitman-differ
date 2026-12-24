import { el, icon } from './dom.mjs';
import { buildQuery } from './state.mjs';

function isPlainLeftClick(event) {
  return !event.defaultPrevented
    && event.button === 0
    && !event.metaKey
    && !event.ctrlKey
    && !event.shiftKey
    && !event.altKey;
}

export function renderSearchView({ query, results = [], truncated = false, onOpenResult }) {
  const root = el('section', { class: 'search-view' });
  root.append(el(
    'div',
    { class: 'page-head' },
    el('h1', {}, 'Результаты поиска'),
    el('p', { class: 'muted' }, `Запрос: «${query}»`),
  ));

  if (!results.length) {
    root.append(el(
      'div',
      { class: 'empty-state' },
      icon('search', 'empty-icon'),
      el('h2', {}, 'Ничего не найдено'),
      el('p', {}, 'Попробуйте изменить запрос или нажмите «Обновить».'),
    ));
    return root;
  }

  if (truncated) {
    root.append(el(
      'div',
      { class: 'notice-box' },
      'Показаны первые 200 результатов. Уточните запрос, чтобы увидеть больше.',
    ));
  }

  const list = el('div', { class: 'search-results' });
  for (const result of results) {
    const href = `/${buildQuery({
      project: result.project,
      path: result.path,
      view: 'files',
      q: '',
    })}`;
    const content = [
      el(
        'div',
        { class: 'search-result-head' },
        el('span', { class: 'search-result-path' }, result.path),
        el(
          'span',
          { class: 'search-meta' },
          el('span', { class: 'badge' }, result.project_name || result.project),
          el('span', { class: 'search-kind' }, result.kind === 'name' ? 'имя файла' : 'содержимое'),
        ),
      ),
    ];
    if (result.kind === 'content') {
      content.push(el(
        'div',
        { class: 'search-context' },
        el('span', { class: 'search-line' }, result.line ? String(result.line) : ''),
        el('code', { class: 'search-snippet' }, result.text || ''),
      ));
    }
    list.append(el(
      'a',
      {
        class: 'search-result',
        href,
        onClick: (event) => {
          if (!isPlainLeftClick(event)) return;
          event.preventDefault();
          onOpenResult(result);
        },
      },
      ...content,
    ));
  }
  root.append(list);
  return root;
}
