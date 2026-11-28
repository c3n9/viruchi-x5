import fixture from '../../docs/demo/scenarios.json' with { type: 'json' }

const money = new Intl.NumberFormat('ru-RU', { style: 'currency', currency: fixture.currency, maximumFractionDigits: 2, minimumFractionDigits: 0 })

export function formatMoney(kopecks) {
  return money.format(kopecks / 100)
}

const { order, outcomes } = fixture

export function paymentOutcome(state) {
  switch (state) {
    case 'received':
      return {
        title: 'Передача подтверждена',
        rows: [
          ['Покупка по чеку', order.actualPurchase],
          ['Награда', order.reward],
          ['Выплата помощнику', outcomes.received.payout],
          ['Возврат заказчику', outcomes.received.refund],
        ],
        note: 'Выплата запускается после проверки чека и подтверждения передачи.',
      }
    case 'dispute':
      return {
        title: 'Открыт спор',
        rows: [
          ['В резерве до решения', outcomes.dispute.reserved],
          ['Выплата помощнику', outcomes.dispute.payout],
          ['Возврат заказчику', outcomes.dispute.refund],
        ],
        note: 'Расчёт ждёт решения. Средства остаются в резерве.',
      }
    case 'noHelper':
      return {
        title: 'Поручение закрыто без отклика',
        rows: [
          ['В резерве после закрытия', outcomes.noHelper.reserved],
          ['Выплата помощнику', outcomes.noHelper.payout],
          ['Возврат заказчику', outcomes.noHelper.refund],
        ],
        note: 'После закрытия поручения заказчику возвращается вся предоплата.',
      }
    default:
      throw new RangeError('Неизвестный сценарий расчёта')
  }
}

export const routes = {
  helper: {
    title: 'Три остановки после магазина',
    description: 'Пунктир — привычный путь. Зелёная линия — дополнительные остановки. Для каждого заказа действует своё окно доставки.',
    stops: ['Заказ А · 17:00–18:30', 'Заказ Б · 17:30–18:45', 'Заказ В · 18:00–19:00'],
    mapText: 'Собственный путь до магазина и три остановки помощника. Адреса вымышленные.',
  },
  recipient: {
    title: 'Только ваше поручение',
    description: 'Видны точка отправления, участок до вашей остановки и согласованное окно доставки.',
    stops: ['Заказ А · 17:00–18:30'],
    mapText: 'Условный участок от магазина до одной остановки получателя.',
  },
}

export const alternatives = {
  noDelivery: {
    title: 'Попросить соседа о покупке',
    description: 'Если курьер не приезжает и самостоятельно сходить трудно, небольшую покупку можно поручить соседу. Сценарий работает, когда находится помощник с подходящим маршрутом и временем.',
  },
  flexible: {
    title: 'Соседское поручение',
    description: 'Подходит для небольшого списка с гибким временем, когда рядом есть помощник с подходящим маршрутом.',
  },
  urgent: {
    title: 'Курьер или самостоятельная покупка',
    description: 'Для срочной или большой корзины проверьте наличие слота у курьера, условия магазина и возможность купить самому.',
  },
}
