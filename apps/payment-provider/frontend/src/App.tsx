import { type FormEvent, useEffect, useMemo, useRef, useState } from 'react'

type Token = { id: string; agent_id: string; currency: string; max_total_cents: number; max_payment_cents: number; spent_cents: number; issued_at: string; expires_at: string; revoked_at?: string; status: string }
type Issued = { token: string; id: string; agent_id: string; currency: string; max_total_cents: number; max_payment_cents: number; expires_at: string }
type Toast = { kind: 'error' | 'success'; message: string }
const blank = { agent_id: '', currency: 'USD', total: '250', perPayment: '100', ttl: '1800' }
const money = (cents: number, currency = 'USD') => new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(cents / 100)
const date = (value: string) => new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try { const body = await response.json() as { error?: string }; message = body.error || message } catch { /* keep status */ }
    throw new Error(message)
  }
  return response.status === 204 ? undefined as T : response.json() as Promise<T>
}
const json = (body: unknown): RequestInit => ({ method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })

export default function App() {
  const [adminKey, setAdminKey] = useState(() => sessionStorage.getItem('payment-admin-key') ?? '')
  const [form, setForm] = useState(blank)
  const [tokens, setTokens] = useState<Token[]>([])
  const [issued, setIssued] = useState<Issued | null>(null)
  const [filter, setFilter] = useState('all')
  const [busy, setBusy] = useState('')
  const [toast, setToast] = useState<Toast | null>(null)
  const toastTimer = useRef<number | null>(null)
  const visible = useMemo(() => tokens.filter((token) => filter === 'all' || token.status === filter), [tokens, filter])
  const activeCount = tokens.filter((token) => token.status === 'active').length
  const totalBudget = tokens.reduce((sum, token) => sum + token.max_total_cents, 0)
  const totalSpent = tokens.reduce((sum, token) => sum + token.spent_cents, 0)
  const singleCurrency = new Set(tokens.map((token) => token.currency)).size === 1

  function saveKey(value: string) { setAdminKey(value); sessionStorage.setItem('payment-admin-key', value) }
  function clearToast() {
    if (toastTimer.current !== null) window.clearTimeout(toastTimer.current)
    toastTimer.current = null
    setToast(null)
  }
  function notify(kind: Toast['kind'], message: string) {
    if (toastTimer.current !== null) window.clearTimeout(toastTimer.current)
    setToast({ kind, message })
    toastTimer.current = window.setTimeout(() => { setToast(null); toastTimer.current = null }, 5000)
  }
  useEffect(() => () => { if (toastTimer.current !== null) window.clearTimeout(toastTimer.current) }, [])
  function fail(reason: unknown) { notify('error', reason instanceof Error ? reason.message : 'Something went wrong') }
  async function loadTokens() {
    if (!adminKey.trim()) { notify('error', 'Enter the Payment Provider admin key to load token records.'); return }
    setBusy('load'); clearToast()
    try { setTokens(await request<Token[]>('/api/v1/agent-tokens', { headers: { 'X-Payment-Admin-Key': adminKey } })) } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  async function issueToken(event: FormEvent) {
    event.preventDefault()
    if (!adminKey.trim()) { notify('error', 'Enter the Payment Provider admin key before issuing a token.'); return }
    setBusy('issue'); clearToast(); setIssued(null)
    try {
      const result = await request<Issued>('/api/v1/agent-tokens', { ...json({ agent_id: form.agent_id.trim(), currency: form.currency.trim().toUpperCase(), max_total_cents: Math.round(Number(form.total) * 100), max_payment_cents: Math.round(Number(form.perPayment) * 100), ttl_seconds: Number(form.ttl) }), headers: { 'Content-Type': 'application/json', 'X-Payment-Admin-Key': adminKey } })
      setIssued(result); setTokens((current) => [ { ...result, spent_cents: 0, issued_at: new Date().toISOString(), status: 'active' }, ...current ])
      notify('success', 'Token issued. Copy the secret now; it cannot be retrieved again.')
    } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  async function revoke(token: Token) {
    if (!window.confirm(`Revoke the token issued to ${token.agent_id}?`)) return
    setBusy(`revoke-${token.id}`); clearToast()
    try {
      await request<void>(`/api/v1/agent-tokens/${token.id}`, { method: 'DELETE', headers: { 'X-Payment-Admin-Key': adminKey } })
      setTokens((current) => current.map((item) => item.id === token.id ? { ...item, status: 'revoked', revoked_at: new Date().toISOString() } : item))
      notify('success', 'Token revoked. The Agent can no longer use it for payments.')
    } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  async function copySecret() {
    if (!issued) return
    try { await navigator.clipboard.writeText(issued.token); notify('success', 'Bearer token copied.') } catch { notify('error', 'Clipboard access was blocked. Select and copy the token text.') }
  }

  return <div className="shell">
    <header className="top"><a className="brand" href="#top"><span>◈</span> commonmarket <small>PAYMENT OPERATIONS</small></a><div className="live"><i /> Provider controls online</div></header>
    <main id="top">
      <section className="hero"><div><div className="eyebrow">CONTROLLED AGENT SPENDING <b>◈</b></div><h1>Good limits make<br /><em>room to trust.</em></h1><p>Issue short-lived payment access, keep each Agent inside a clear budget, and revoke a credential whenever you need to.</p></div><aside className="hero-note"><span>PAYMENT ACCESS</span><b>Short lived.<br />Budget bound.</b><small>Issue · review · revoke</small></aside></section>
      <section className="access panel"><div className="access-copy"><span className="eyebrow">ADMINISTRATION</span><h2>Connect to the provider</h2><p>The key is held in this browser tab and sent only to the Payment Provider.</p></div><label>PAYMENT ADMIN KEY<input type="password" value={adminKey} onChange={(event) => saveKey(event.target.value)} placeholder="X-Payment-Admin-Key" autoComplete="off" /></label><button className="button dark" onClick={() => void loadTokens()} disabled={busy === 'load'}>{busy === 'load' ? 'Loading ledger…' : 'Load issued tokens ↗'}</button></section>
      <section className="stats"><article><span>ACTIVE TOKENS</span><b>{tokens.length ? activeCount : '—'}</b><small>Credentials currently available</small></article><article><span>ISSUED BUDGET</span><b>{tokens.length ? singleCurrency ? money(totalBudget, tokens[0].currency) : 'Multiple' : '—'}</b><small>{singleCurrency ? 'Recorded token ceilings' : 'Multiple currencies; see each token'}</small></article><article><span>RECORDED SPEND</span><b>{tokens.length ? singleCurrency ? money(totalSpent, tokens[0].currency) : 'Multiple' : '—'}</b><small>{singleCurrency ? 'Across loaded token records' : 'Multiple currencies; see each token'}</small></article></section>
      <section className="grid">
        <section className="panel issue"><div className="eyebrow">01 / ISSUE NEW ACCESS</div><h2>Set the guardrails.</h2><p>Each token is bound to one Agent, one currency, and a maximum lifetime.</p><form onSubmit={issueToken}><label>AGENT UUID<input required value={form.agent_id} onChange={(event) => setForm({ ...form, agent_id: event.target.value })} placeholder="00000000-0000-4000-8000-000000000000" autoComplete="off" /></label><label>LIMIT CURRENCY<input required minLength={3} maxLength={3} value={form.currency} onChange={(event) => setForm({ ...form, currency: event.target.value.toUpperCase() })} /></label><div className="pair"><label>TOTAL SPEND LIMIT<div className="money-input"><span>{form.currency}</span><input required type="number" min="0.01" step="0.01" value={form.total} onChange={(event) => setForm({ ...form, total: event.target.value })} /></div></label><label>PER PAYMENT LIMIT<div className="money-input"><span>{form.currency}</span><input required type="number" min="0.01" step="0.01" value={form.perPayment} onChange={(event) => setForm({ ...form, perPayment: event.target.value })} /></div></label></div><label>TOKEN LIFETIME<select value={form.ttl} onChange={(event) => setForm({ ...form, ttl: event.target.value })}><option value="300">5 minutes</option><option value="900">15 minutes</option><option value="1800">30 minutes</option><option value="3600">1 hour</option></select></label><button className="button dark full" disabled={busy === 'issue'}>{busy === 'issue' ? 'Issuing…' : 'Issue payment token ↗'}</button></form>
          {issued && <div className="secret"><div><span>ONE TIME BEARER TOKEN</span><button onClick={() => void copySecret()}>Copy ↗</button></div><code>{issued.token}</code><p>Copy it once, then paste it in Agent workspace → Agent access. No server config edit or restart is needed.</p></div>}
        </section>
        <section className="panel ledger"><div className="ledger-head"><div><div className="eyebrow">02 / ACCESS LEDGER</div><h2>Issued to Agents</h2></div><button className="link" disabled={busy === 'load'} onClick={() => void loadTokens()}>Refresh ↻</button></div><div className="filters" aria-label="Filter token status">{['all', 'active', 'expired', 'revoked'].map((status) => <button key={status} className={filter === status ? 'selected' : ''} onClick={() => setFilter(status)}>{status === 'all' ? `All ${tokens.length}` : status}</button>)}</div>
          {visible.length ? <div className="token-list">{visible.map((token) => { const percent = token.max_total_cents > 0 ? Math.min(100, token.spent_cents / token.max_total_cents * 100) : 0; return <article className="token" key={token.id}><div className="token-head"><div className="avatar">✳</div><div className="identity"><b>Agent {token.agent_id.slice(0, 8)}…</b><small>Issued {date(token.issued_at)}</small></div><span className={`status ${token.status}`}>{token.status}</span></div><div className="limits"><div><span>TOTAL CEILING</span><b>{money(token.max_total_cents, token.currency)}</b></div><div><span>PER PAYMENT</span><b>{money(token.max_payment_cents, token.currency)}</b></div><div><span>SPENT</span><b>{money(token.spent_cents, token.currency)}</b></div><div><span>AVAILABLE</span><b>{money(Math.max(0, token.max_total_cents - token.spent_cents), token.currency)}</b></div></div><div className="meter"><i style={{ width: `${percent}%` }} /></div><div className="usage">{percent.toFixed(0)}% of total spend limit used <span>Expires {date(token.expires_at)}</span></div><div className="token-foot"><code>{token.id}</code>{token.status === 'active' && <button disabled={busy === `revoke-${token.id}`} onClick={() => void revoke(token)}>{busy === `revoke-${token.id}` ? 'Revoking…' : 'Revoke token'}</button>}</div></article> })}</div> : <div className="empty"><span>◈</span><b>{tokens.length ? 'No tokens in this view.' : 'No ledger loaded.'}</b><p>{tokens.length ? 'Choose another status to view token records.' : 'Enter the admin key and load the ledger to see limits and payment activity.'}</p></div>}
        </section>
      </section>
      <div className="security-note"><span>i</span><p>Token secrets are displayed only once. The ledger shows token IDs, limits, recorded spend, expiry, and status. Revocation takes effect for subsequent payment attempts.</p></div>
      {toast && <div className={`toast ${toast.kind === 'error' ? 'error' : ''}`} role={toast.kind === 'error' ? 'alert' : 'status'}><b>{toast.kind === 'error' ? 'Couldn’t complete that.' : 'Done.'}</b> {toast.message}<button onClick={clearToast} aria-label="Dismiss notification">×</button></div>}
    </main>
    <footer><b>c commonmarket</b><span>Payment access, with clear boundaries.</span><a href="http://localhost:5173">Back to the market ↗</a></footer>
  </div>
}
