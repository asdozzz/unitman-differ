const VALID_VIEWS = new Set(['files', 'changes']);

export function parseState(search = '') {
  const params = new URLSearchParams(search);
  const view = params.get('view');
  return {
    project: params.get('project') || '',
    path: params.get('path') || '',
    view: VALID_VIEWS.has(view) ? view : 'files',
    q: params.get('q') || '',
  };
}

export function buildQuery(state) {
  const params = new URLSearchParams();
  if (state.project) params.set('project', state.project);
  if (state.path) params.set('path', state.path);
  if (state.view && state.view !== 'files') params.set('view', state.view);
  if (state.q) params.set('q', state.q);
  const query = params.toString();
  return query ? `?${query}` : '';
}
