import { getLang, t } from './i18n.mjs';

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export function apiUrl(path, params = {}) {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== '') {
      query.set(key, String(value));
    }
  }
  const suffix = query.toString();
  return suffix ? `${path}?${suffix}` : path;
}

async function request(path, params = {}, signal) {
  const response = await fetch(apiUrl(path, params), {
    cache: 'no-store',
    signal,
    headers: {
      Accept: 'application/json',
      'Accept-Language': getLang(),
    },
  });
  const text = await response.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }
  if (!response.ok) {
    const message = data && typeof data.error === 'string'
      ? data.error
      : t('errors.requestFailed', { status: response.status });
    throw new ApiError(message, response.status);
  }
  return data;
}

export function getProjects(signal) {
  return request('/api/projects', {}, signal);
}

export function getFiles(project, path, signal) {
  return request('/api/files', { project, path }, signal);
}

export function getFile(project, path, signal) {
  return request('/api/file', { project, path }, signal);
}

export function getChanges(project, signal) {
  return request('/api/changes', { project }, signal);
}

export function getDiff(project, path, signal) {
  return request('/api/diff', { project, path }, signal);
}

export function searchFiles(q, signal) {
  return request('/api/search', { q }, signal);
}

export function rawUrl(project, path) {
  return apiUrl('/api/raw', { project, path });
}

export function downloadUrl(project, path) {
  return apiUrl('/api/download', { project, path });
}

export function zipUrl(project, path = '') {
  return apiUrl('/api/zip', { project, path });
}
