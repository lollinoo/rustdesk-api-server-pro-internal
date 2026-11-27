const assert = require('node:assert/strict');
const { test } = require('node:test');
const { AxiosError } = require('axios');
const { createRequest, REQUEST_ID_KEY } = require('../../packages/axios/src/index.ts');

test('only in-flight requests own cancellable signals', async () => {
  const signals = [];
  const ids = [];
  const request = createRequest({
    adapter: async (config) => {
      signals.push(config.signal);
      ids.push(String(config.headers.get(REQUEST_ID_KEY)));
      if (config.url === '/failed' || (config.url === '/retry' && ids.length === 3)) {
        throw new AxiosError('network error', 'ERR_NETWORK', config);
      }
      return { data: 'ok', headers: {}, status: 200, statusText: 'OK', config };
    }
  });
  await request({ url: '/done' });
  await assert.rejects(request({ url: '/failed' }));
  await request({ url: '/retry', 'axios-retry': { retries: 1 } });
  assert.equal(signals.length, 4);
  assert.equal(ids[2], ids[3]);
  assert.equal(signals[2], signals[3]);
  request.cancelAllRequest();
  assert.ok(signals.every((signal) => !signal.aborted));
});

test('cancelling a pending request leaves caller-owned signals alone', async () => {
  let started;
  const ready = new Promise((resolve) => {
    started = resolve;
  });
  const request = createRequest({
    adapter: (config) =>
      new Promise((_resolve, reject) => {
        started(String(config.headers.get(REQUEST_ID_KEY)));
        config.signal.addEventListener('abort', () => reject(new Error('aborted')));
      })
  });
  const pending = request({ url: '/pending' });
  request.cancelRequest(await ready);
  await assert.rejects(pending);
  const caller = new AbortController();
  const external = request({ url: '/external', signal: caller.signal });
  await new Promise((resolve) => setTimeout(resolve, 0));
  request.cancelAllRequest();
  assert.equal(caller.signal.aborted, false);
  caller.abort();
  await assert.rejects(external);
});
