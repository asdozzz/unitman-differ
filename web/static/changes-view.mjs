import { el, icon } from './dom.mjs';
import { buildQuery } from './state.mjs';
import { downloadUrl } from './api.mjs';
import { changeBadge, changeLabel } from './format.mjs';
import { t } from './i18n.mjs';

function isPlainLeftClick(event) {
  return !event.defaultPrevented
    && event.button === 0
    && !event.metaKey
    && !event.ctrlKey
    && !event.shiftKey
    && !event.altKey;
}

function statusClass(status) {
  return ['added', 'modified', 'deleted', 'untracked', 'conflict'].includes(status)
    ? status
    : 'modified';
}

function renderDiffHunks(hunks) {
  const table = el('div', { class: 'diff-table' });
  for (const hunk of hunks) {
    const block = el('div', { class: 'diff-hunk' });
    block.append(el('div', { class: 'diff-hunk-header' }, hunk.header || ''));
    for (const line of hunk.lines || []) {
      const kind = ['add', 'del', 'context', 'meta'].includes(line.kind) ? line.kind : 'meta';
      const sign = kind === 'add' ? '+' : kind === 'del' ? '-' : kind === 'context' ? ' ' : '';
      block.append(el(
        'div',
        { class: `diff-line diff-${kind}` },
        el('span', { class: 'diff-lineno' }, line.old_line !== undefined && line.old_line !== null ? String(line.old_line) : ''),
        el('span', { class: 'diff-lineno' }, line.new_line !== undefined && line.new_line !== null ? String(line.new_line) : ''),
        el('span', { class: 'diff-sign' }, sign),
        el('span', { class: 'diff-code' }, line.text === '' ? ' ' : line.text),
      ));
    }
    table.append(block);
  }
  return el('div', { class: 'diff-scroll' }, table);
}

function renderDiffPanel({ project, selectedPath, changes, diff, diffError }) {
  const panel = el('div', { class: 'diff-panel' });
  if (!selectedPath) {
    panel.append(el(
      'div',
      { class: 'empty-state compact' },
      icon('file', 'empty-icon'),
      el('h2', {}, t('changes.chooseTitle')),
      el('p', {}, t('changes.chooseText')),
    ));
    return panel;
  }

  const files = (changes && changes.files) || [];
  const change = files.find((item) => item.path === selectedPath) || null;
  const header = el(
    'div',
    { class: 'diff-header' },
    el('div', { class: 'diff-title' }, icon('file'), el('span', { class: 'diff-path-text' }, selectedPath)),
    el(
      'div',
      { class: 'diff-actions' },
      change
        ? el('span', {
          class: `change-badge change-${statusClass(change.status)}`,
          title: changeLabel(change.status),
        }, changeBadge(change.status))
        : null,
      change ? el('span', { class: 'diff-status-label' }, changeLabel(change.status)) : null,
      change && change.status !== 'deleted'
        ? el(
          'a',
          { class: 'btn btn-sm', href: downloadUrl(project.id, selectedPath) },
          icon('download'),
          t('common.download'),
        )
        : null,
    ),
  );
  panel.append(header);

  if (diffError) {
    panel.append(el('div', { class: 'diff-message error-message' }, diffError));
    return panel;
  }
  if (!diff) {
    panel.append(el('div', { class: 'diff-message' }, t('common.loading')));
    return panel;
  }
  if (diff.binary) {
    panel.append(el('div', { class: 'diff-message' }, t('changes.binary')));
    return panel;
  }
  if (diff.too_large) {
    panel.append(el('div', { class: 'diff-message' }, t('changes.tooLarge')));
    return panel;
  }
  if (!diff.hunks || !diff.hunks.length) {
    panel.append(el('div', { class: 'diff-message' }, t('changes.noTextChanges')));
    return panel;
  }
  panel.append(renderDiffHunks(diff.hunks));
  return panel;
}

export function renderChangesView({
  project,
  changes,
  selectedPath,
  diff,
  diffError,
  onSelectFile,
}) {
  if (!changes || !changes.supported) {
    return el(
      'div',
      { class: 'empty-state' },
      icon('empty', 'empty-icon'),
      el('h2', {}, t('changes.notGitTitle')),
      el('p', {}, t('changes.notGitText')),
    );
  }

  const files = changes.files || [];
  if (!files.length) {
    return el(
      'div',
      { class: 'empty-state' },
      icon('empty', 'empty-icon'),
      el('h2', {}, t('changes.emptyTitle')),
      el('p', {}, t('changes.emptyText')),
    );
  }

  const list = el('div', { class: 'change-list-panel' });
  list.append(el(
    'div',
    { class: 'change-list-head' },
    el('span', { class: 'change-list-title' }, t('changes.listTitle')),
    el('span', { class: 'change-count' }, String(files.length)),
  ));
  const items = el('div', { class: 'change-list' });
  for (const change of files) {
    const selected = change.path === selectedPath;
    const href = `/${buildQuery({
      project: project.id,
      path: change.path,
      view: 'changes',
      q: '',
    })}`;
    const flags = el('span', { class: 'change-flags' });
    if (change.staged) flags.append(el('span', { class: 'change-flag' }, t('changes.staged')));
    if (change.unstaged) flags.append(el('span', { class: 'change-flag' }, t('changes.unstaged')));
    const item = el(
      'a',
      {
        class: `change-item${selected ? ' is-selected' : ''}`,
        href,
        'aria-current': selected ? 'true' : null,
        onClick: (event) => {
          if (!isPlainLeftClick(event)) return;
          event.preventDefault();
          onSelectFile(change.path);
        },
      },
      el('span', {
        class: `change-badge change-${statusClass(change.status)}`,
        title: changeLabel(change.status),
      }, changeBadge(change.status)),
      el(
        'span',
        { class: 'change-info' },
        el('span', { class: 'change-path' }, change.path),
        flags,
      ),
    );
    items.append(item);
  }
  list.append(items);

  const diffPanel = renderDiffPanel({ project, selectedPath, changes, diff, diffError });
  return el('div', { class: 'changes-layout' }, list, diffPanel);
}
