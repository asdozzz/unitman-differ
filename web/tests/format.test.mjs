import test from 'node:test';
import assert from 'node:assert/strict';
import { formatBytes, changeBadge, changeLabel } from '../static/format.mjs';

test('formatBytes uses B, KB and MB', () => {
  assert.equal(formatBytes(0), '0 Б');
  assert.equal(formatBytes(512), '512 Б');
  assert.equal(formatBytes(1024), '1 КБ');
  assert.equal(formatBytes(1536), '1,5 КБ');
  assert.equal(formatBytes(1024 * 1024), '1 МБ');
  assert.equal(formatBytes(2 * 1024 * 1024), '2 МБ');
});

test('changeBadge maps statuses to letters', () => {
  assert.equal(changeBadge('added'), 'A');
  assert.equal(changeBadge('modified'), 'M');
  assert.equal(changeBadge('deleted'), 'D');
  assert.equal(changeBadge('untracked'), '?');
  assert.equal(changeBadge('conflict'), 'U');
});

test('changeLabel maps statuses to Russian labels', () => {
  assert.equal(changeLabel('added'), 'добавлен');
  assert.equal(changeLabel('modified'), 'изменён');
  assert.equal(changeLabel('deleted'), 'удалён');
  assert.equal(changeLabel('untracked'), 'новый');
  assert.equal(changeLabel('conflict'), 'конфликт');
});
