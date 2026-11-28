import assert from 'node:assert/strict'
import { mkdtemp, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { readUsage } from './save-usage.mjs'

const sessionId = '00000000-0000-4000-8000-000000000001'
const otherTurn = '00000000-0000-4000-8000-000000000002'
const projectTurn = '00000000-0000-4000-8000-000000000003'
const unfinishedTurn = '00000000-0000-4000-8000-000000000004'
const timestamp = '2026-11-28T13:00:00.000Z'

const event = (type, payload) => ({ timestamp, type, payload })
const message = (type, fields = {}) => event('event_msg', { type, ...fields })
const point = (turn_id, cwd) => [
  message('task_started', { turn_id }),
  event('turn_context', { turn_id, cwd }),
]
const usage = ([input_tokens, cached_input_tokens, output_tokens]) => ({ input_tokens, cached_input_tokens, output_tokens })
const tokens = (total, last) => message('token_count', {
  info: { total_token_usage: usage(total), last_token_usage: usage(last) },
})

test('only attributes increments to the project turn and marks completion', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'vyruchi-usage-test-'))
  t.after(async () => {
    const { unlink, rmdir } = await import('node:fs/promises')
    await unlink(join(dir, 'trace.jsonl'))
    await rmdir(dir)
  })
  const file = join(dir, 'trace.jsonl')
  const root = join(dir, 'viruchi-x5')
  const rows = [
    event('session_meta', { id: sessionId }),
    ...point(otherTurn, join(dir, 'viruchi-x5-other')),
    tokens([200, 100, 10], [200, 100, 10]),
    message('task_complete', { turn_id: otherTurn }),
    ...point(projectTurn, join(root, 'backend')),
    tokens([250, 120, 20], [50, 20, 10]),
    tokens([250, 120, 20], [50, 20, 10]),
    tokens([40, 10, 8], [40, 10, 8]),
    message('task_complete', { turn_id: projectTurn }),
    ...point(unfinishedTurn, root),
    tokens([60, 11, 11], [20, 1, 3]),
  ]
  await writeFile(file, rows.map(row => JSON.stringify(row)).join('\n') + '\n{incomplete', 'utf8')
  const { sessionId: parsedId, turns } = await readUsage(file, root)
  assert.equal(parsedId, sessionId)
  assert.equal(turns.get(otherTurn).belongs, false)
  assert.deepEqual(turns.get(projectTurn), {
    turn_id: projectTurn, started_at: timestamp, sums: [90, 30, 18],
    events: 2, belongs: true, completed_at: timestamp,
  })
  assert.equal(turns.get(unfinishedTurn).completed_at, undefined)
})
