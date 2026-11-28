import assert from 'node:assert/strict'
import test from 'node:test'
import fixture from '../../docs/demo/scenarios.json' with { type: 'json' }
import { alternatives, formatMoney, paymentOutcome, routes } from '../src/scenarios.js'

test('the illustrative scenarios conserve the amount reserved in the order', () => {
  const { itemBudget, reward, fee, actualPurchase } = fixture.order
  const total = itemBudget + reward + fee
  for (const outcome of Object.values(fixture.outcomes)) {
    assert.equal(outcome.reserved + outcome.payout + outcome.refund, total)
  }
  const { received, dispute, noHelper } = fixture.outcomes
  assert.equal(received.payout, actualPurchase + reward)
  assert.equal(received.refund, itemBudget - actualPurchase)
  assert.equal(dispute.payout, 0)
  assert.equal(noHelper.refund, total)
})

test('payment choices show the correct amounts and handle an unknown state', () => {
  assert.equal(paymentOutcome('received').rows[2][1], 102000)
  assert.equal(paymentOutcome('dispute').rows[0][1], 115000)
  assert.equal(paymentOutcome('dispute').rows[1][1], 0)
  assert.equal(paymentOutcome('noHelper').rows[2][1], 115000)
  assert.throws(() => paymentOutcome('unrecognized'), RangeError)
  assert.match(formatMoney(102000), /^1\s020\s₽$/u)
  assert.match(formatMoney(1), /^0,01\s₽$/u)
})

test('only the helper sees the three example stops', () => {
  assert.equal(routes.helper.stops.length, 3)
  assert.deepEqual(routes.recipient.stops, [routes.helper.stops[0]])
  assert.equal(new Set(Object.values(alternatives).map(alternative => alternative.title)).size, 3)
})
