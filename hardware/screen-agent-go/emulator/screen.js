const lcd = document.querySelector('#lcd')
const connection = document.querySelector('#connection')
const frames = new EventSource('/screen/frames')
let touch
let pending = Promise.resolve()

frames.onmessage = ({ data }) => {
  connection.textContent = ''
  if (data) lcd.src = `data:image/png;base64,${data}`
  else lcd.removeAttribute('src')
}
frames.onerror = () => { connection.textContent = 'Écran déconnecté. Reconnexion…' }

function coordinates(event) {
  const bounds = lcd.getBoundingClientRect()
  return {
    x: Math.max(0, Math.min(319, Math.floor((event.clientX - bounds.left) * 320 / bounds.width))),
    y: Math.max(0, Math.min(239, Math.floor((event.clientY - bounds.top) * 240 / bounds.height))),
  }
}

function send(gesture) {
  pending = pending.then(async () => {
    const response = await fetch('/screen/gesture', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(gesture),
    })
    if (!response.ok) throw new Error('gestures unavailable')
  }).catch(() => { connection.textContent = 'Appui non transmis. Réessaie.' })
}

lcd.addEventListener('pointerdown', event => {
  if (touch || event.button !== 0) return
  lcd.setPointerCapture(event.pointerId)
  touch = { id: event.pointerId, start: coordinates(event) }
  send({ Press: true })
})

lcd.addEventListener('pointerup', event => {
  if (touch?.id !== event.pointerId) return
  const end = coordinates(event)
  send({ X0: touch.start.x, Y0: touch.start.y, X1: end.x, Y1: end.y })
  touch = undefined
})

function cancelTouch(event) {
  if (touch?.id !== event.pointerId) return
  touch = undefined
  send({ Cancel: true })
}
lcd.addEventListener('pointercancel', cancelTouch)
lcd.addEventListener('lostpointercapture', cancelTouch)

lcd.addEventListener('keydown', event => {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && event.key !== 'Enter') return
  event.preventDefault()
  send({ Press: true })
  if (event.key === 'Enter') send({ X0: 160, Y0: 105, X1: 160, Y1: 105 })
  else {
    const start = event.key === 'ArrowLeft' ? 250 : 70
    send({ X0: start, Y0: 120, X1: 320 - start, Y1: 120 })
  }
})
