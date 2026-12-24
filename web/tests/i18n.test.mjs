import test from 'node:test';
import assert from 'node:assert/strict';
import { getLang, setLang, t } from '../static/i18n.mjs';

test('English is the default language', () => {
  setLang('en');
  assert.equal(getLang(), 'en');
  assert.equal(t('projects.title'), 'Projects');
  assert.equal(t('header.refresh'), 'Refresh');
});

test('Russian translations and interpolation', () => {
  setLang('ru');
  assert.equal(getLang(), 'ru');
  assert.equal(t('projects.title'), 'Проекты');
  assert.equal(t('header.refresh'), 'Обновить');
  assert.equal(t('changes.staged'), 'в индексе');
  assert.equal(t('changes.unstaged'), 'в рабочей копии');
  assert.equal(t('search.query', { query: 'needle' }), 'Запрос: «needle»');
  assert.equal(t('sidebar.downloadFileTitle', { name: 'main.go' }), 'Скачать «main.go»');
});

test('unknown language falls back to English', () => {
  setLang('de');
  assert.equal(getLang(), 'en');
  assert.equal(t('projects.title'), 'Projects');
});

test('unknown key returns the key itself', () => {
  setLang('en');
  assert.equal(t('missing.key'), 'missing.key');
});
