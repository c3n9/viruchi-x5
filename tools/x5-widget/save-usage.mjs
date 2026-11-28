import { createReadStream } from 'node:fs'
import { mkdir, rename, writeFile } from 'node:fs/promises'
import { createInterface } from 'node:readline'
import { isAbsolute, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { randomUUID } from 'node:crypto'
import { setTimeout as delay } from 'node:timers/promises'

const project = fileURLToPath(new URL('../../', import.meta.url))
const uuid = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/i
const counters = ['input_tokens', 'cached_input_tokens', 'output_tokens']

function inProject(directory, root) {
  if (typeof directory !== 'string' || !isAbsolute(directory)) return false
  const path = relative(root, directory)
  return path !== '..' && !path.startsWith(`..${sep}`) && !isAbsolute(path)
}

function counts(usage) {
  if (!usage) return null
  const values = counters.map(key => usage[key])
  return values.every(value => Number.isSafeInteger(value) && value >= 0) && values[1] <= values[0] ? values : null
}

export async function readUsage(path, root) {
  let sessionId, active, previous
  const turns = new Map()
  const input = createInterface({ input: createReadStream(path, { encoding: 'utf8' }), crlfDelay: Infinity })
  for await (const line of input) {
    let event
    try { event = JSON.parse(line) } catch { continue }
    const data = event?.payload
    if (!data) continue
    if (event.type === 'session_meta' && uuid.test(data.id) && !sessionId) sessionId = data.id
    if (event.type === 'event_msg' && ['task_started', 'turn_started'].includes(data.type) &&
        uuid.test(data.turn_id) && active?.turn_id !== data.turn_id) {
      active = { turn_id: data.turn_id, started_at: event.timestamp, sums: [0, 0, 0], events: 0, belongs: false }
      turns.set(active.turn_id, active)
    }
    if (event.type === 'turn_context' && active?.turn_id === data.turn_id) active.belongs = inProject(data.cwd, root)
    if (event.type === 'event_msg' && ['task_complete', 'turn_completed'].includes(data.type) && active?.turn_id === data.turn_id) {
      active.completed_at = event.timestamp
      active = null
    }
    if (event.type !== 'event_msg' || data.type !== 'token_count' || !data.info) continue
    const total = counts(data.info.total_token_usage)
    const last = counts(data.info.last_token_usage)
    let delta = last
    if (total && previous && total.every((value, i) => value >= previous[i])) {
      const difference = total.map((value, i) => value - previous[i])
      delta = difference[1] <= difference[0] ? difference : last
    }
    if (total) previous = total
    if (!active || !delta?.some(Boolean)) continue
    active.sums = active.sums.map((value, i) => value + delta[i])
    active.events++
  }
  return { sessionId, turns }
}

async function snapshot(sessionId, turn) {
  const [input, cached, output] = turn.sums
  const tokens = input - cached + output
  const row = {
    session_id: sessionId, turn_id: turn.turn_id, started_at: turn.started_at,
    completed_at: turn.completed_at, input_tokens: input, cached_input_tokens: cached,
    output_tokens: output, counted_tokens: tokens, whole_buckwheat_packs: Math.floor(tokens / 1000),
  }
  const directory = join(project, '.x5-usage', 'turns')
  await mkdir(directory, { recursive: true })
  const destination = join(directory, `${turn.turn_id}.json`)
  const temporary = join(directory, `${randomUUID()}.tmp`)
  await writeFile(temporary, `${JSON.stringify(row, null, 2)}\n`, { flag: 'wx' })
  await rename(temporary, destination)
  return { turn_id: row.turn_id, counted_tokens: row.counted_tokens }
}

async function waitForTurn(path, turnID, timeoutMs, expectedSession) {
  const timeout = Date.now() + timeoutMs
  do {
    const { sessionId, turns } = await readUsage(path, project)
    if (expectedSession && sessionId && expectedSession !== sessionId) return
    const turn = turns.get(turnID)
    if (turn?.completed_at) {
      if (sessionId && turn.belongs && turn.events) return snapshot(sessionId, turn)
      return
    }
    await delay(1_000)
  } while (Date.now() < timeout)
  throw new Error('Событие завершения запроса не появилось в журнале Codex')
}

async function run([mode, transcript, turnID]) {
  if (mode === '--hook') {
    let stdin = ''
    for await (const chunk of process.stdin) stdin += chunk
    const hook = JSON.parse(stdin)
    if (hook.hook_event_name === 'Stop' && hook.transcript_path && uuid.test(hook.turn_id) &&
        uuid.test(hook.session_id) && inProject(hook.cwd, project)) {
      await waitForTurn(hook.transcript_path, hook.turn_id, 15_000, hook.session_id)
    }
    console.log('{}')
    return
  }
  if (!['--backfill', '--wait'].includes(mode) || !transcript || (mode === '--wait' && !uuid.test(turnID))) {
    throw new Error('Использование: --backfill ПУТЬ_К_ЖУРНАЛУ или --wait ПУТЬ_К_ЖУРНАЛУ ID_ЗАПРОСА')
  }
  const path = resolve(transcript)
  if (mode === '--wait') {
    console.log(JSON.stringify(await waitForTurn(path, turnID, 15 * 60_000) ?? null))
    return
  }
  const { sessionId, turns } = await readUsage(path, project)
  if (!sessionId) throw new Error('Журнал не содержит идентификатор сессии Codex')
  const ready = [...turns.values()].filter(turn => turn.belongs && turn.events && turn.completed_at)
  console.log(JSON.stringify(await Promise.all(ready.map(turn => snapshot(sessionId, turn)))))
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  run(process.argv.slice(2)).catch(error => {
    console.error(`Не удалось сохранить расход X5: ${error.message}`)
    process.exitCode = 1
  })
}
