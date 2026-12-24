function oneDecimal(value) {
  return value.toFixed(1).replace(/\.0$/, '').replace('.', ',');
}

export function formatBytes(bytes) {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return `${Math.round(bytes)} Б`;
  if (bytes < 1024 * 1024) return `${oneDecimal(bytes / 1024)} КБ`;
  return `${oneDecimal(bytes / (1024 * 1024))} МБ`;
}

const BADGES = {
  added: 'A',
  modified: 'M',
  deleted: 'D',
  untracked: '?',
  conflict: 'U',
};

const LABELS = {
  added: 'добавлен',
  modified: 'изменён',
  deleted: 'удалён',
  untracked: 'новый',
  conflict: 'конфликт',
};

export function changeBadge(status) {
  return BADGES[status] || '';
}

export function changeLabel(status) {
  return LABELS[status] || status;
}
