const assert = require('node:assert/strict');
const { test } = require('node:test');
const { default: useHookTable } = require('../../packages/hooks/src/use-table.ts');

test('stale results never replace current rows, counts or loading state', async () => {
  const responses = [];
  const counts = [];
  const table = useHookTable({
    apiFn: () =>
      new Promise((resolve) => {
        responses.push(resolve);
      }),
    transformer: (total) => ({ data: [{ index: 1, total }], pageNum: total, pageSize: 10, total }),
    immediate: false,
    columns: () => [],
    getColumns: () => [],
    getColumnChecks: () => [],
    onFetched: ({ total }) => {
      counts.push(total);
    }
  });
  const old = table.getData();
  const next = table.getData();
  responses[1](2);
  await next;
  responses[0](1);
  await old;
  assert.deepEqual(table.data.value, [{ index: 1, total: 2 }]);
  assert.deepEqual(counts, [2]);
  const third = table.getData();
  const fourth = table.getData();
  responses[2](3);
  await third;
  assert.equal(table.loading.value, true);
  responses[3](4);
  await fourth;
  assert.equal(table.loading.value, false);
});
