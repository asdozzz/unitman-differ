const STORAGE_KEY = 'unitman-differ.lang';
const SUPPORTED = ['en', 'ru'];

const MESSAGES = {
  en: {
    'header.homeAria': 'Unitman Differ — home',
    'header.projectLabel': 'Project',
    'header.language': 'Language',
    'header.refresh': 'Refresh',
    'search.placeholder': 'Search files…',
    'search.inputAria': 'Search files',
    'search.submit': 'Search',
    'common.loading': 'Loading…',
    'common.refreshing': 'Refreshing…',
    'common.updatedAt': 'Updated at {time}',
    'common.download': 'Download',
    'common.downloadZip': 'Download .zip',
    'common.allProjects': 'All projects',
    'common.noGit': 'no git',
    'common.downloadProjectZip': 'Download project as zip',
    'projects.title': 'Projects',
    'projects.hint': 'Choose a project to browse its files and changes.',
    'projects.emptyHint': 'There are no projects in the mounted directory yet.',
    'projects.emptyTitle': 'Nothing here yet',
    'projects.emptyText': 'Add project folders to the directory and click “Refresh”.',
    'sidebar.filesTitle': 'Project files',
    'sidebar.expand': 'Expand',
    'sidebar.collapse': 'Collapse',
    'sidebar.downloadFolderTitle': 'Download “{name}” as zip',
    'sidebar.downloadFolderAria': 'Download “{name}” as zip',
    'sidebar.downloadFileTitle': 'Download “{name}”',
    'sidebar.downloadFileAria': 'Download “{name}”',
    'file.breadcrumbAria': 'File path',
    'file.empty': 'Empty file',
    'file.unavailableTitle': 'File unavailable',
    'file.chooseTitle': 'Choose a file',
    'file.chooseText': 'Project files are in the tree on the left. The “Refresh” button loads new files and changes.',
    'file.loadingTitle': 'Loading file…',
    'file.binary': 'Binary file — preview is not available. Download the file to open it.',
    'file.tooLarge': 'File is larger than 2 MiB — preview is not available. Download the file to open it.',
    'file.noPreview': 'Preview is not available.',
    'file.notFound': 'File not found — it may have been deleted or renamed.',
    'file.wrongType': 'Could not open the file: it is not a regular file.',
    'project.tabsAria': 'Project sections',
    'project.tabFiles': 'Files',
    'project.tabChanges': 'Changes',
    'changes.notGitTitle': 'Not a git repository',
    'changes.notGitText': 'This project has no git repository, so there are no changes.',
    'changes.emptyTitle': 'No changes',
    'changes.emptyText': 'The working tree matches the latest commit. New files will appear after you click “Refresh”.',
    'changes.listTitle': 'Changes',
    'changes.chooseTitle': 'Choose a file',
    'changes.chooseText': 'Click a file in the changes list on the left to view its diff.',
    'changes.binary': 'Binary file — text diff is not available.',
    'changes.tooLarge': 'File is too large for diff.',
    'changes.noTextChanges': 'No text changes.',
    'changes.staged': 'staged',
    'changes.unstaged': 'unstaged',
    'changes.missingInList': 'The file is no longer in the changes list — it may have been modified, deleted, or renamed.',
    'changes.diffFetchFailed': 'Could not load diff: {message}',
    'changes.status.added': 'added',
    'changes.status.modified': 'modified',
    'changes.status.deleted': 'deleted',
    'changes.status.untracked': 'new',
    'changes.status.conflict': 'conflict',
    'search.title': 'Search results',
    'search.query': 'Query: “{query}”',
    'search.emptyTitle': 'Nothing found',
    'search.emptyText': 'Try a different query or click “Refresh”.',
    'search.truncated': 'Showing the first 200 results. Refine your query to see more.',
    'search.kindName': 'file name',
    'search.kindContent': 'content',
    'notices.projectGone': 'The project no longer exists — showing the project list.',
    'errors.refreshFailed': 'Could not refresh data: {message}',
    'errors.refreshStatus': 'Refresh failed',
    'errors.loadTitle': 'Could not load data',
    'errors.loadFailed': 'Could not load data: {message}',
    'errors.loadStatus': 'Load failed',
    'errors.openFolderFailed': 'Could not open folder: {message}',
    'errors.requestFailed': 'Request failed ({status})',
    'units.bytes': 'B',
    'units.kb': 'KB',
    'units.mb': 'MB',
  },
  ru: {
    'header.homeAria': 'Unitman Differ — на главную',
    'header.projectLabel': 'Проект',
    'header.language': 'Язык',
    'header.refresh': 'Обновить',
    'search.placeholder': 'Поиск по файлам…',
    'search.inputAria': 'Поиск по файлам',
    'search.submit': 'Найти',
    'common.loading': 'Загрузка…',
    'common.refreshing': 'Обновление…',
    'common.updatedAt': 'Обновлено в {time}',
    'common.download': 'Скачать',
    'common.downloadZip': 'Скачать .zip',
    'common.allProjects': 'Все проекты',
    'common.noGit': 'без git',
    'common.downloadProjectZip': 'Скачать проект в zip',
    'projects.title': 'Проекты',
    'projects.hint': 'Выберите проект, чтобы посмотреть файлы и изменения.',
    'projects.emptyHint': 'В смонтированной директории пока нет проектов.',
    'projects.emptyTitle': 'Пусто',
    'projects.emptyText': 'Добавьте папки с проектами в директорию и нажмите «Обновить».',
    'sidebar.filesTitle': 'Файлы проекта',
    'sidebar.expand': 'Развернуть',
    'sidebar.collapse': 'Свернуть',
    'sidebar.downloadFolderTitle': 'Скачать «{name}» в zip',
    'sidebar.downloadFolderAria': 'Скачать «{name}» в zip',
    'sidebar.downloadFileTitle': 'Скачать «{name}»',
    'sidebar.downloadFileAria': 'Скачать «{name}»',
    'file.breadcrumbAria': 'Путь к файлу',
    'file.empty': 'Пустой файл',
    'file.unavailableTitle': 'Файл недоступен',
    'file.chooseTitle': 'Выберите файл',
    'file.chooseText': 'Файлы проекта находятся в дереве слева. Кнопка «Обновить» подтянет новые файлы и изменения.',
    'file.loadingTitle': 'Загрузка файла…',
    'file.binary': 'Бинарный файл — предпросмотр недоступен. Скачайте файл, чтобы открыть его.',
    'file.tooLarge': 'Файл больше 2 МиБ — предпросмотр недоступен. Скачайте файл, чтобы открыть его.',
    'file.noPreview': 'Предпросмотр недоступен.',
    'file.notFound': 'Файл не найден — возможно, его удалили или переименовали.',
    'file.wrongType': 'Не удалось открыть файл: это не обычный файл.',
    'project.tabsAria': 'Разделы проекта',
    'project.tabFiles': 'Файлы',
    'project.tabChanges': 'Изменения',
    'changes.notGitTitle': 'Не git-репозиторий',
    'changes.notGitText': 'В этом проекте нет git-репозитория, поэтому изменений нет.',
    'changes.emptyTitle': 'Изменений нет',
    'changes.emptyText': 'Рабочее дерево совпадает с последним коммитом. Новые файлы появятся после нажатия «Обновить».',
    'changes.listTitle': 'Изменения',
    'changes.chooseTitle': 'Выберите файл',
    'changes.chooseText': 'Нажмите на файл в списке изменений слева, чтобы увидеть diff.',
    'changes.binary': 'Бинарный файл — текстовый diff недоступен.',
    'changes.tooLarge': 'Файл слишком большой для diff.',
    'changes.noTextChanges': 'Текстовых изменений нет.',
    'changes.staged': 'в индексе',
    'changes.unstaged': 'в рабочей копии',
    'changes.missingInList': 'Файл больше не входит в изменения — возможно, он изменён, удалён или переименован.',
    'changes.diffFetchFailed': 'Не удалось получить diff: {message}',
    'changes.status.added': 'добавлен',
    'changes.status.modified': 'изменён',
    'changes.status.deleted': 'удалён',
    'changes.status.untracked': 'новый',
    'changes.status.conflict': 'конфликт',
    'search.title': 'Результаты поиска',
    'search.query': 'Запрос: «{query}»',
    'search.emptyTitle': 'Ничего не найдено',
    'search.emptyText': 'Попробуйте изменить запрос или нажмите «Обновить».',
    'search.truncated': 'Показаны первые 200 результатов. Уточните запрос, чтобы увидеть больше.',
    'search.kindName': 'имя файла',
    'search.kindContent': 'содержимое',
    'notices.projectGone': 'Проект больше не существует — показан список проектов.',
    'errors.refreshFailed': 'Не удалось обновить данные: {message}',
    'errors.refreshStatus': 'Ошибка обновления',
    'errors.loadTitle': 'Не удалось загрузить данные',
    'errors.loadFailed': 'Не удалось загрузить данные: {message}',
    'errors.loadStatus': 'Ошибка загрузки',
    'errors.openFolderFailed': 'Не удалось открыть папку: {message}',
    'errors.requestFailed': 'Ошибка запроса ({status})',
    'units.bytes': 'Б',
    'units.kb': 'КБ',
    'units.mb': 'МБ',
  },
};

let current = 'en';

if (typeof window !== 'undefined') {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (SUPPORTED.includes(saved)) current = saved;
  } catch {
    // localStorage may be unavailable (private mode, file://, tests).
  }
}

export function getLang() {
  return current;
}

export function setLang(lang) {
  current = SUPPORTED.includes(lang) ? lang : 'en';
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(STORAGE_KEY, current);
    } catch {
      // Ignore storage errors; the language still applies for this session.
    }
  }
  if (typeof document !== 'undefined') {
    document.documentElement.lang = current;
  }
  return current;
}

export function t(key, params = {}) {
  const template = (MESSAGES[current] && MESSAGES[current][key])
    ?? MESSAGES.en[key]
    ?? key;
  return template.replace(/\{(\w+)\}/g, (match, name) => (
    Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match
  ));
}
