import { useState, type FormEvent } from 'react'

/** The password form of the protected settings, shared by every screen that changes the box. */
export function SettingsLogin({ intro, pending, onLogin }: { intro: string; pending: boolean; onLogin: (password: string) => void }) {
  const [password, setPassword] = useState('')
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    onLogin(password)
    setPassword('')
  }
  return <form className="settings-login" onSubmit={submit}>
    <p>{intro}</p>
    <label className="field"><span>MOT DE PASSE</span><input type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required /></label>
    <button className="button button--primary" type="submit" disabled={pending}>{pending ? 'CONNEXION…' : 'SE CONNECTER'}</button>
  </form>
}
