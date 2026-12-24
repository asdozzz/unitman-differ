import { getLang, t } from './i18n.mjs';

function oneDecimal(value) {
  const text = value.toFixed(1).replace(/\.0$/, '');
  return getLang() === 'ru' ? text.replace('.', ',') : text;
}

export function formatBytes(bytes) {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return `${Math.round(bytes)} ${t('units.bytes')}`;
  if (bytes < 1024 * 1024) return `${oneDecimal(bytes / 1024)} ${t('units.kb')}`;
  return `${oneDecimal(bytes / (1024 * 1024))} ${t('units.mb')}`;
}

const BADGES = {
  added: 'A',
  modified: 'M',
  deleted: 'D',
  untracked: '?',
  conflict: 'U',
};

export function changeBadge(status) {
  return BADGES[status] || '';
}

export function changeLabel(status) {
  const key = `changes.status.${status}`;
  const label = t(key);
  return label === key ? status : label;
}
