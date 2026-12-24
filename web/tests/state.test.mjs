import test from 'node:test';
import assert from 'node:assert/strict';
import { parseState, buildQuery } from '../static/state.mjs';

test('parseState defaults', () => {
  assert.deepEqual(parseState(''), { project: '', path: '', view: 'files', q: '' });
  assert.deepEqual(parseState('?'), { project: '', path: '', view: 'files', q: '' });
});

test('parseState reads all fields and rejects unknown view', () => {
  const state = parseState('?project=backend&path=src%2Fmain.go&view=changes&q=needle');
  assert.deepEqual(state, {
    project: 'backend',
    path: 'src/main.go',
    view: 'changes',
    q: 'needle',
  });
  assert.equal(parseState('?project=backend&view=unknown').view, 'files');
});

test('buildQuery omits empty fields and default view', () => {
  assert.equal(buildQuery({ project: '', path: '', view: 'files', q: '' }), '');
  assert.equal(
    buildQuery({ project: 'backend', path: 'src/main.go', view: 'files', q: '' }),
    '?project=backend&path=src%2Fmain.go',
  );
  assert.equal(
    buildQuery({ project: 'backend', path: '', view: 'changes', q: '' }),
    '?project=backend&view=changes',
  );
});

test('buildQuery encodes spaces, ampersand, hash and Cyrillic', () => {
  const state = { project: 'my project', path: 'a&b#c', view: 'files', q: 'привет' };
  const query = buildQuery(state);
  assert.equal(query, '?project=my+project&path=a%26b%23c&q=%D0%BF%D1%80%D0%B8%D0%B2%D0%B5%D1%82');
  assert.deepEqual(parseState(query), state);
});

test('state survives query round-trip', () => {
  const state = { project: 'backend', path: 'internal/server/server.go', view: 'changes', q: 'search me' };
  assert.deepEqual(parseState(buildQuery(state)), state);
});

test('buildQuery keeps changes view and search query, empty query is omitted', () => {
  const state = { project: 'backend', path: '', view: 'changes', q: 'поиск по проекту' };
  const query = buildQuery(state);
  const params = new URLSearchParams(query);
  assert.equal(params.get('project'), 'backend');
  assert.equal(params.get('view'), 'changes');
  assert.equal(params.get('q'), 'поиск по проекту');
  assert.deepEqual(parseState(query), state);

  const emptyQuery = buildQuery({ ...state, q: '' });
  assert.equal(new URLSearchParams(emptyQuery).has('q'), false);
  assert.equal(emptyQuery, '?project=backend&view=changes');
});
