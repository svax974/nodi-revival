import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError, loraApi, type LoraSnapshot } from '../api'

const phases = { ready: 'Connectée', syncing: 'Synchronisation', disconnected: 'Déconnectée' }
const delivery: Record<string, string> = {
  submitted: 'Soumis à la radio', queued: 'En file radio', meshAcknowledged: 'Accusé mesh',
  received: 'Reçu', failed: 'Échec', unknown: 'État inconnu',
}
const address = (node: number) => `!${node.toString(16).padStart(8, '0')}`

export function LoraView() {
  const [snapshot, setSnapshot] = useState<LoraSnapshot>()
  const [error, setError] = useState<number>()
  const [text, setText] = useState('')
  const [to, setTo] = useState('')
  const [channel, setChannel] = useState('0')
  const [sending, setSending] = useState(false)
  const [notice, setNotice] = useState('')
  const composer = useRef<AbortController | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    async function poll() {
      if (document.visibilityState === 'visible') {
        try {
          const value = await loraApi.snapshot(controller.signal)
          if (controller.signal.aborted) return
          setSnapshot(value)
          setError(undefined)
        } catch (failure) {
          if (controller.signal.aborted) return
          setSnapshot(undefined)
          setError(failure instanceof ApiError ? failure.status : 503)
        }
      }
      timer = setTimeout(poll, 2500)
    }
    void poll()
    return () => {
      controller.abort()
      composer.current?.abort()
      clearTimeout(timer)
    }
  }, [])

  const bytes = new TextEncoder().encode(text).length
  const destination = snapshot?.nodes.find((node) => String(node.id) === to)
  const canSend = snapshot?.status.phase === 'ready' && !!text.trim() && bytes <= 200 && (!to || !!destination)
  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSend || composer.current) return
    const controller = new AbortController()
    composer.current = controller
    setSending(true)
    setNotice('')
    try {
      await loraApi.send({ text, to: destination?.id, channel: Number(channel) }, controller.signal)
      if (!controller.signal.aborted) {
        setText('')
        setNotice('Message soumis à la radio.')
      }
    } catch {
      if (!controller.signal.aborted) setNotice('Envoi non confirmé. Consultez le journal avant de réessayer.')
    } finally {
      composer.current = null
      if (!controller.signal.aborted) setSending(false)
    }
  }

  return (
    <main className="panel lora-console">
      <header className="panel__heading">
        <h1>Radio Meshtastic</h1>
        {snapshot ? <span role="status">{phases[snapshot.status.phase]}{snapshot.status.simulated ? ' · Simulation' : ''}</span> : null}
      </header>
      {error === 401 ? <p>Ouvrez une session dans les <a href="/settings">réglages</a> pour accéder à la messagerie.</p>
        : error ? <p role="status">{error === 404 ? 'La radio LoRa est désactivée.' : 'Le service radio est indisponible.'}</p>
          : null}
      {!snapshot && !error ? <p role="status">Lecture de la radio…</p> : null}
      {snapshot ? (
        <div className="lora-console__grid">
          <section aria-label="Journal radio">
            <h2>Journal radio</h2>
            <p>{snapshot.status.nodeCount} nœud(s) · {snapshot.status.messageCount} message(s)</p>
            <ol>
              {[...snapshot.messages].reverse().map((message) => (
                <li key={`${message.from}:${message.id}`}>
                  <small>{snapshot.nodes.find((node) => node.id === message.from)?.name || address(message.from)} · canal {message.channel} · {delivery[message.delivery] ?? message.delivery}</small>
                  <p>{message.text}</p>
                </li>
              ))}
            </ol>
          </section>
          <form onSubmit={(event) => void send(event)}>
            <h2>Nouveau message</h2>
            <label>Destination
              <select value={to} onChange={(event) => setTo(event.target.value)} disabled={sending}>
                <option value="">Tous les nœuds du canal</option>
                {to && !destination ? <option value={to}>Nœud indisponible</option> : null}
                {snapshot.nodes.filter((node) => node.id !== snapshot.status.nodeId).map((node) => (
                  <option key={node.id} value={node.id}>{node.name || address(node.id)}</option>
                ))}
              </select>
            </label>
            <label>Canal
              <select value={channel} onChange={(event) => setChannel(event.target.value)} disabled={sending}>
                {Array.from({ length: 8 }, (_, index) => <option key={index}>{index}</option>)}
              </select>
            </label>
            <label>Message <small>{bytes}/200 octets</small>
              <textarea rows={3} value={text} onChange={(event) => setText(event.target.value)} disabled={sending} required />
            </label>
            <button type="submit" className="button" disabled={!canSend || sending}>
              {sending ? 'Envoi…' : 'Envoyer'}
            </button>
            <p role="status">{notice}</p>
          </form>
        </div>
      ) : null}
    </main>
  )
}
