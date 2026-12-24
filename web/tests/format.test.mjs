import test from 'node:test';
import assert from 'node:assert/strict';
import { formatBytes, changeBadge, changeLabel } from '../static/format.mjs';
import { setLang } from '../static/i18n.mjs';

test('formatBytes uses B, KB and MB in English by default', () => {
  setLang('en');
  assert.equal(formatBytes(0), '0 B');
  assert.equal(formatBytes(512), '512 B');
  assert.equal(formatBytes(1024), '1 KB');
  assert.equal(formatBytes(1536), '1.5 KB');
  assert.equal(formatBytes(1024 * 1024), '1 MB');
  assert.equal(formatBytes(2 * 1024 * 1024), '2 MB');
});

test('formatBytes uses Russian units and decimal comma', () => {
  setLang('ru');
  assert.equal(formatBytes(0), '0 Б');
  assert.equal(formatBytes(512), '512 Б');
  assert.equal(formatBytes(1024), '1 КБ');
  assert.equal(formatBytes(1536), '1,5 КБ');
  assert.equal(formatBytes(1024 * 1024), '1 МБ');
  assert.equal(formatBytes(2 * 1024 * 1024), '2 МБ');
  setLang('en');
});

test('changeBadge maps statuses to letters', () => {
  assert.equal(changeBadge('added'), 'A');
  assert.equal(changeBadge('modified'), 'M');
  assert.equal(changeBadge('deleted'), 'D');
  assert.equal(changeBadge('untracked'), '?');
  assert.equal(changeBadge('conflict'), 'U');
});

test('changeLabel returns English labels by default', () => {
  setLang('en');
  assert.equal(changeLabel('added'), 'added');
  assert.equal(changeLabel('modified'), 'modified');
  assert.equal(changeLabel('deleted'), 'deleted');
  assert.equal(changeLabel('untracked'), 'new');
  assert.equal(changeLabel('conflict'), 'conflict');
});

test('changeLabel returns Russian labels', () => {
  setLang('ru');
  assert.equal(changeLabel('added'), 'добавлен');
  assert.equal(changeLabel('modified'), 'изменён');
  assert.equal(changeLabel('deleted'), 'удалён');
  assert.equal(changeLabel('untracked'), 'новый');
  assert.equal(changeLabel('conflict'), 'конфликт');
  setLang('en');
});
