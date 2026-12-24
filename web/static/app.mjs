import {
  ApiError,
  getProjects,
  getFiles,
  getFile,
  getChanges,
  getDiff,
  searchFiles,
  zipUrl,
} from './api.mjs';
import { parseState, buildQuery } from './state.mjs';
import { el, clear, icon } from './dom.mjs';
import { renderProjectList, renderSidebar, renderFilePreview } from './files-view.mjs';
import { renderChangesView } from './changes-view.mjs';
import { renderSearchView } from './search-view.mjs';
import { getLang, setLang, t } from './i18n.mjs';

const dom = {
  brandLink: document.getElementById('brand-link'),
  projectLabel: document.getElementById('project-label'),
  languageLabel: document.getElementById('language-label'),
  languageSelect: document.getElementById('language-select'),
  projectPickerWrap: document.getElementById('project-picker-wrap'),
  projectSelect: document.getElementById('project-select'),
  searchForm: document.getElementById('search-form'),
  searchInput: document.getElementById('search-input'),
  searchButton: document.querySelector('.search-submit'),
  searchIcon: document.querySelector('.search-submit-icon'),
  refreshButton: document.getElementById('refresh-button'),
  refreshIcon: document.querySelector('.refresh-icon'),
  refreshLabel: document.querySelector('.refresh-label'),
  status: document.getElementById('status'),
  banner: document.getElementById('banner'),
  sidebar: document.getElementById('sidebar'),
  content: document.getElementById('content'),
};

const app = {
  projects: [],
  state: parseState(window.location.search),
  expandedDirs: new Set(),
  treeCache: new Map(),
  preview: null,
  fileError: '',
  changes: null,
  diff: null,
  diffError: '',
  search: null,
  loadedProjectId: '',
};

let generation = 0;
let controller = null;
let busy = false;
let renderedOnce = false;

function isAbortError(err) {
  return Boolean(err) && (err.name === 'AbortError' || err.code === 20);
}

function isPlainLeftClick(event) {
  return !event.defaultPrevented
    && event.button === 0
    && !event.metaKey
    && !event.ctrlKey
    && !event.shiftKey
    && !event.altKey;
}

function setBusy(value) {
  busy = value;
  dom.refreshButton.disabled = value;
  dom.refreshButton.classList.toggle('is-loading', value);
  if (value) {
    dom.refreshButton.setAttribute('aria-busy', 'true');
  } else {
    dom.refreshButton.removeAttribute('aria-busy');
  }
}

function setStatus(text, isError = false) {
  dom.status.textContent = text;
  dom.status.classList.toggle('is-error', isError);
}

function showBanner(text) {
  dom.banner.textContent = text;
  dom.banner.hidden = false;
}

function hideBanner() {
  dom.banner.textContent = '';
  dom.banner.hidden = true;
}

function applyStaticTranslations() {
  document.documentElement.lang = getLang();
  dom.brandLink.setAttribute('aria-label', t('header.homeAria'));
  dom.projectLabel.textContent = t('header.projectLabel');
  dom.languageLabel.textContent = t('header.language');
  dom.languageSelect.setAttribute('aria-label', t('header.language'));
  dom.searchInput.placeholder = t('search.placeholder');
  dom.searchInput.setAttribute('aria-label', t('search.inputAria'));
  dom.searchButton.setAttribute('aria-label', t('search.submit'));
  dom.searchButton.title = t('search.submit');
  dom.refreshLabel.textContent = t('header.refresh');
}

function syncURL(replace = false) {
  const query = buildQuery(app.state);
  const url = `${window.location.pathname}${query}`;
  if (replace) {
    window.history.replaceState(null, '', url);
  } else {
    window.history.pushState(null, '', url);
  }
}

function projectHref(project, state = app.state) {
  return `/${buildQuery({ ...state, project: project.id })}`;
}

function openProject(projectId) {
  navigate({ project: projectId, path: '', view: 'files', q: '' });
}

function openChanges(projectId) {
  navigate({ project: projectId, path: '', view: 'changes', q: '' });
}

function openFile(filePath) {
  navigate({ ...app.state, path: filePath, view: 'files', q: '' });
}

function selectChangeFile(filePath) {
  navigate({ ...app.state, view: 'changes', path: filePath, q: '' });
}

function openSearchResult(result) {
  navigate({ project: result.project, path: result.path, view: 'files', q: '' });
}

function navigate(nextState) {
  app.state = {
    project: nextState.project || '',
    path: nextState.path || '',
    view: nextState.view === 'changes' ? 'changes' : 'files',
    q: nextState.q || '',
  };
  syncURL(false);
  loadView({ refresh: false });
}

function expandAncestors(filePath, expanded) {
  let index = filePath.lastIndexOf('/');
  while (index > 0) {
    const dir = filePath.slice(0, index);
    expanded.add(dir);
    index = dir.lastIndexOf('/');
  }
}

async function loadView({ refresh = false } = {}) {
  const myGen = ++generation;
  if (controller) controller.abort();
  controller = new AbortController();
  const signal = controller.signal;

  setBusy(true);
  if (refresh) {
    setStatus(t('common.refreshing'));
  } else {
    setStatus(t('common.loading'));
    if (!renderedOnce) {
      clear(dom.content);
      dom.content.append(el('div', { class: 'empty-state' }, el('p', {}, t('common.loading'))));
    }
  }

  try {
    const projectsResp = await getProjects(signal);
    if (myGen !== generation) return;
    const projects = projectsResp.projects || [];
    let state = app.state;
    let notice = '';

    if (!state.project && !state.q && projects.length === 1) {
      state = { ...state, project: projects[0].id };
      app.state = state;
      syncURL(true);
    }

    let project = state.project ? projects.find((p) => p.id === state.project) || null : null;
    if (state.project && !project) {
      state = { ...state, project: '', path: '', view: 'files' };
      app.state = state;
      syncURL(true);
      notice = t('notices.projectGone');
      project = null;
    }

    if (project && app.loadedProjectId !== project.id) {
      app.expandedDirs = new Set();
      app.treeCache = new Map();
    }

    let treeCache = app.treeCache;
    let expandedDirs = new Set(app.expandedDirs);
    let preview = null;
    let fileError = '';
    let changes = null;
    let diff = null;
    let diffError = '';
    let search = null;

    if (state.q) {
      search = await searchFiles(state.q, signal);
      if (myGen !== generation) return;
    } else if (project) {
      if (state.view === 'changes') {
        if (project.git) {
          changes = await getChanges(project.id, signal);
          if (myGen !== generation) return;
          if (state.path) {
            const selected = (changes.files || []).find((change) => change.path === state.path);
            if (!selected) {
              diffError = t('changes.missingInList');
            } else {
              try {
                diff = await getDiff(project.id, state.path, signal);
                if (myGen !== generation) return;
              } catch (err) {
                if (isAbortError(err)) return;
                if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
                  diffError = t('changes.diffFetchFailed', { message: err.message });
                } else {
                  throw err;
                }
              }
            }
          }
        } else {
          changes = { supported: false, files: [] };
        }
      } else {
        expandedDirs = new Set(app.expandedDirs);
        if (state.path) expandAncestors(state.path, expandedDirs);
        const newTree = new Map();

        const rootResp = await getFiles(project.id, '', signal);
        if (myGen !== generation) return;
        newTree.set('', rootResp.entries || []);

        for (const dir of [...expandedDirs]) {
          try {
            const resp = await getFiles(project.id, dir, signal);
            if (myGen !== generation) return;
            newTree.set(dir, resp.entries || []);
          } catch (err) {
            if (isAbortError(err)) return;
            if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
              expandedDirs.delete(dir);
              continue;
            }
            throw err;
          }
        }

        if (state.path) {
          try {
            preview = await getFile(project.id, state.path, signal);
            if (myGen !== generation) return;
          } catch (err) {
            if (isAbortError(err)) return;
            if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
              fileError = err.status === 404
                ? t('file.notFound')
                : t('file.wrongType');
            } else {
              throw err;
            }
          }
        }
        treeCache = newTree;
      }
    } else {
      treeCache = new Map();
      expandedDirs = new Set();
    }

    app.projects = projects;
    app.state = state;
    app.treeCache = treeCache;
    app.expandedDirs = expandedDirs;
    app.preview = preview;
    app.fileError = fileError;
    app.changes = changes;
    app.diff = diff;
    app.diffError = diffError;
    app.search = search;
    app.loadedProjectId = project ? project.id : '';
    renderedOnce = true;

    render();
    if (notice) {
      showBanner(notice);
    } else {
      hideBanner();
    }
    const time = new Date().toLocaleTimeString(getLang() === 'ru' ? 'ru-RU' : 'en-GB', { hour12: false });
    setStatus(t('common.updatedAt', { time }));
  } catch (err) {
    if (isAbortError(err) || myGen !== generation) return;
    if (refresh && renderedOnce) {
      showBanner(t('errors.refreshFailed', { message: err.message }));
      setStatus(t('errors.refreshStatus'), true);
    } else {
      renderedOnce = true;
      dom.sidebar.hidden = true;
      clear(dom.sidebar);
      clear(dom.content);
      dom.content.append(el(
        'div',
        { class: 'empty-state error-state' },
        icon('empty', 'empty-icon'),
        el('h2', {}, t('errors.loadTitle')),
        el('p', {}, err.message),
      ));
      showBanner(t('errors.loadFailed', { message: err.message }));
      setStatus(t('errors.loadStatus'), true);
    }
  } finally {
    if (myGen === generation) setBusy(false);
  }
}

function renderHeaderControls() {
  clear(dom.projectSelect);
  if (!app.projects.length) {
    dom.projectPickerWrap.hidden = true;
  } else {
    dom.projectPickerWrap.hidden = false;
    dom.projectSelect.append(el('option', { value: '' }, t('common.allProjects')));
    for (const project of app.projects) {
      const suffix = project.git && project.branch ? ` · ${project.branch}` : '';
      dom.projectSelect.append(el('option', { value: project.id }, `${project.name}${suffix}`));
    }
    dom.projectSelect.value = app.state.project || '';
  }
  dom.searchInput.value = app.state.q || '';
}

function renderProjectHeader(project) {
  const titleRow = el(
    'div',
    { class: 'project-title-row' },
    el('div', { class: 'project-title' }, icon('folder'), el('h1', {}, project.name)),
    el(
      'div',
      { class: 'project-actions' },
      project.git
        ? el('span', { class: 'badge badge-git' }, icon('branch'), project.branch || 'git')
        : el('span', { class: 'badge' }, t('common.noGit')),
      el(
        'a',
        { class: 'btn btn-sm', href: zipUrl(project.id), title: t('common.downloadProjectZip') },
        icon('download'),
        t('common.downloadZip'),
      ),
    ),
  );

  const filesActive = app.state.view === 'files';
  const changesActive = app.state.view === 'changes';
  const tabs = el(
    'nav',
    { class: 'tabs', 'aria-label': t('project.tabsAria') },
    el(
      'a',
      {
        class: `tab tab-files${filesActive ? ' is-active' : ''}`,
        href: projectHref(project, { ...app.state, project: project.id, path: '', view: 'files', q: '' }),
        'aria-current': filesActive ? 'page' : null,
        onClick: (event) => {
          if (!isPlainLeftClick(event)) return;
          event.preventDefault();
          openProject(project.id);
        },
      },
      t('project.tabFiles'),
    ),
    project.git
      ? el(
        'a',
        {
          class: `tab tab-changes${changesActive ? ' is-active' : ''}`,
          href: projectHref(project, { ...app.state, project: project.id, path: '', view: 'changes', q: '' }),
          'aria-current': changesActive ? 'page' : null,
          onClick: (event) => {
            if (!isPlainLeftClick(event)) return;
            event.preventDefault();
            openChanges(project.id);
          },
        },
        t('project.tabChanges'),
        app.changes && app.changes.supported && app.changes.files && app.changes.files.length
          ? el('span', { class: 'tab-count' }, String(app.changes.files.length))
          : null,
      )
      : null,
  );
  return el('div', { class: 'project-header' }, titleRow, tabs);
}

function renderSidebarOnly() {
  const project = app.projects.find((p) => p.id === app.state.project);
  if (!project) return;
  renderSidebar(dom.sidebar, {
    project,
    treeCache: app.treeCache,
    expandedDirs: app.expandedDirs,
    selectedPath: app.state.view === 'files' ? app.state.path : '',
    onToggleDir: toggleDir,
    onOpenFile: openFile,
  });
}

function render() {
  renderHeaderControls();

  if (app.state.q) {
    dom.sidebar.hidden = true;
    clear(dom.sidebar);
    clear(dom.content);
    const search = app.search || { results: [], truncated: false };
    dom.content.append(renderSearchView({
      query: app.state.q,
      results: search.results || [],
      truncated: Boolean(search.truncated),
      onOpenResult: openSearchResult,
    }));
    return;
  }

  const project = app.projects.find((p) => p.id === app.state.project) || null;
  if (!project) {
    dom.sidebar.hidden = true;
    clear(dom.sidebar);
    clear(dom.content);
    dom.content.append(renderProjectList(app.projects, openProject));
    return;
  }

  clear(dom.content);
  if (app.state.view === 'changes') {
    dom.sidebar.hidden = true;
    clear(dom.sidebar);
    dom.content.append(renderProjectHeader(project));
    dom.content.append(renderChangesView({
      project,
      changes: app.changes,
      selectedPath: app.state.path,
      diff: app.diff,
      diffError: app.diffError,
      onSelectFile: selectChangeFile,
    }));
    return;
  }

  dom.sidebar.hidden = false;
  renderSidebarOnly();
  dom.content.append(renderProjectHeader(project));
  dom.content.append(renderFilePreview({
    project,
    path: app.state.path,
    preview: app.preview,
    fileError: app.fileError,
  }));
}

async function toggleDir(dirPath) {
  if (!app.state.project) return;
  if (app.expandedDirs.has(dirPath)) {
    app.expandedDirs.delete(dirPath);
    for (const path of [...app.expandedDirs]) {
      if (path.startsWith(`${dirPath}/`)) app.expandedDirs.delete(path);
    }
    renderSidebarOnly();
    return;
  }

  app.expandedDirs.add(dirPath);
  if (app.treeCache.has(dirPath)) {
    renderSidebarOnly();
    return;
  }
  renderSidebarOnly();

  const projectId = app.state.project;
  const myGen = generation;
  try {
    const resp = await getFiles(projectId, dirPath, controller ? controller.signal : undefined);
    if (myGen !== generation || app.state.project !== projectId) return;
    app.treeCache.set(dirPath, resp.entries || []);
    renderSidebarOnly();
  } catch (err) {
    if (isAbortError(err) || myGen !== generation || app.state.project !== projectId) return;
    app.expandedDirs.delete(dirPath);
    showBanner(t('errors.openFolderFailed', { message: err.message }));
    renderSidebarOnly();
  }
}

function init() {
  dom.refreshIcon.append(icon('refresh'));
  dom.searchIcon.append(icon('search'));
  dom.languageSelect.value = getLang();
  applyStaticTranslations();

  dom.languageSelect.addEventListener('change', () => {
    setLang(dom.languageSelect.value);
    applyStaticTranslations();
    loadView({ refresh: false });
  });

  dom.refreshButton.addEventListener('click', () => {
    if (!busy) loadView({ refresh: true });
  });

  dom.projectSelect.addEventListener('change', () => {
    const id = dom.projectSelect.value;
    if (id === (app.state.project || '')) return;
    navigate({ project: id, path: '', view: 'files', q: '' });
  });

  dom.searchForm.addEventListener('submit', (event) => {
    event.preventDefault();
    const query = dom.searchInput.value.trim();
    if (!query) {
      if (app.state.q) {
        navigate({ ...app.state, q: '' });
      }
      return;
    }
    navigate({ ...app.state, q: query });
  });

  dom.brandLink.addEventListener('click', (event) => {
    if (!isPlainLeftClick(event)) return;
    event.preventDefault();
    navigate({ project: '', path: '', view: 'files', q: '' });
  });

  window.addEventListener('popstate', () => {
    app.state = parseState(window.location.search);
    loadView({ refresh: false });
  });

  loadView({ refresh: false });
}

init();
