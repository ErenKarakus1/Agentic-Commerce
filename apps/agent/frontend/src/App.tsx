import { type FormEvent, useEffect, useRef, useState } from 'react'

type Product = { id: string; name: string; description: string; price_cents: number; currency: string; stock: number }
type HistoryMatch = { order_id: string; currency: string; purchased_at: string; is_demo: boolean; items: { product_name: string; quantity: number; subtotal_cents: number }[] }
type SearchResult = { criteria: { intent: string; quantity: number; scheduled_at?: string | null; search_terms: string[]; requested_items?: { search_term: string; quantity: number }[]; min_price_cents: number | null; max_price_cents: number | null; max_total_cents: number | null; currency: string | null; shop_name: string | null; in_stock_only: boolean; sort_by: string }; results: { product: Product; shop_name: string; matched_term: string }[]; unmatched_items?: { search_term: string; quantity: number }[]; purchase_history?: HistoryMatch[] | null; comparison?: { summary: string; tradeoffs: string[]; recommended_product_id: string | null; recommendation_reason: string }; action?: { kind: 'purchase' | 'schedule'; order: Order; payment: Payment } }
type OrderItem = { product_id: string; product_name: string; quantity: number; subtotal_cents: number }
type Order = { id: string; status: string; total_cents: number; currency: string; items: OrderItem[]; created_at: string }
type Payment = { id: string; order_id: string; amount_cents: number; currency: string; status: string; scheduled_at?: string; created_at: string }
type History = { order_id: string; total_cents: number; currency: string; items: OrderItem[]; purchased_at: string; is_demo: boolean }
type Toast = { kind: 'error' | 'success'; message: string }
type OpenAIStatus = 'checking' | 'configured' | 'missing' | 'unavailable'
class HttpError extends Error { constructor(message: string, readonly status: number) { super(message) } }
const readKey = () => sessionStorage.getItem('agent-api-key') ?? ''
const money = (cents: number, currency = 'USD') => new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(cents / 100)
const date = (value: string) => new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try { const body = await response.json() as { error?: string }; message = body.error || message } catch { /* keep status */ }
    throw new HttpError(message, response.status)
  }
  return response.status === 204 ? undefined as T : response.json() as Promise<T>
}
const json = (body: unknown): RequestInit => ({ method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
const subtractOrderStock = (results: SearchResult['results'], order: Order) => {
  const quantities = new Map(order.items.map((item) => [item.product_id, item.quantity]))
  return results.map((result) => ({ ...result, product: { ...result.product, stock: Math.max(0, result.product.stock - (quantities.get(result.product.id) ?? 0)) } }))
}
function initialQuantities(response: SearchResult): Record<string, string> {
  const quantities: Record<string, string> = {}
  if (response.action) {
    for (const item of response.action.order.items) quantities[item.product_id] = String(item.quantity)
    return quantities
  }

  const recommendation = response.comparison?.recommended_product_id
  if (recommendation && response.results.some((result) => result.product.id === recommendation)) {
    quantities[recommendation] = String(Math.max(1, response.criteria.quantity))
    return quantities
  }

  const requestedItems = response.criteria.requested_items ?? []
  if (requestedItems.length) {
    for (const requested of requestedItems) {
      const matches = response.results.filter((result) => result.matched_term.toLowerCase() === requested.search_term.toLowerCase())
      if (matches.length === 1) {
        const id = matches[0].product.id
        quantities[id] = String((Number(quantities[id]) || 0) + requested.quantity)
      }
    }
    return quantities
  }

  if (response.results.length === 1) {
    quantities[response.results[0].product.id] = String(Math.max(1, response.criteria.quantity))
  }
  return quantities
}

export default function App() {
  const [apiKey, setApiKey] = useState(readKey)
  const [openAIStatus, setOpenAIStatus] = useState<OpenAIStatus>('checking')
  const [paymentToken, setPaymentToken] = useState(() => sessionStorage.getItem('payment-agent-token') ?? '')
  const [prompt, setPrompt] = useState(() => new URLSearchParams(window.location.search).get('request') ?? '')
  const [search, setSearch] = useState<SearchResult | null>(null)
  const [selected, setSelected] = useState<Record<string, string>>({})
  const [scheduleAt, setScheduleAt] = useState('')
  const [scheduled, setScheduled] = useState<Payment[]>([])
  const [history, setHistory] = useState<History[]>([])
  const [purchase, setPurchase] = useState<{ order: Order; payment: Payment } | null>(null)
  const [busy, setBusy] = useState('')
  const [toast, setToast] = useState<Toast | null>(null)
  const toastTimer = useRef<number | null>(null)
  const pendingIdempotencyKeys = useRef(new Map<string, string>())
  const total = search?.results.reduce((sum, item) => sum + (Number(selected[item.product.id] ?? '0') || 0) * item.product.price_cents, 0) ?? 0
  const orderedHistory = [...history].sort((a, b) => Date.parse(b.purchased_at) - Date.parse(a.purchased_at) || b.order_id.localeCompare(a.order_id))
  const orderedSchedules = [...scheduled].sort((a, b) => {
    const activeA = a.status === 'scheduled' || a.status === 'canceling'
    const activeB = b.status === 'scheduled' || b.status === 'canceling'
    if (activeA !== activeB) return activeA ? -1 : 1
    if (activeA && activeB) return Date.parse(a.scheduled_at ?? '') - Date.parse(b.scheduled_at ?? '') || a.id.localeCompare(b.id)
    return Date.parse(b.created_at) - Date.parse(a.created_at) || b.id.localeCompare(a.id)
  })

  function saveKey(value: string) { setApiKey(value); sessionStorage.setItem('agent-api-key', value) }
  function savePaymentToken(value: string) { setPaymentToken(value); sessionStorage.setItem('payment-agent-token', value) }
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
  useEffect(() => {
    let mounted = true
    void request<{ openai_api_key_configured: boolean }>('/api/v1/config')
      .then((config) => { if (mounted) setOpenAIStatus(config.openai_api_key_configured ? 'configured' : 'missing') })
      .catch(() => { if (mounted) setOpenAIStatus('unavailable') })
    return () => { mounted = false }
  }, [])
  function fail(reason: unknown) { notify('error', reason instanceof Error ? reason.message : 'Something went wrong') }
  function idempotencyKey(fingerprint: string) {
    let key = pendingIdempotencyKeys.current.get(fingerprint)
    if (!key) { key = crypto.randomUUID(); pendingIdempotencyKeys.current.set(fingerprint, key) }
    return key
  }
  function clearDefinitiveFailure(fingerprint: string, reason: unknown) {
    if (reason instanceof HttpError && reason.status < 500) pendingIdempotencyKeys.current.delete(fingerprint)
  }
  async function find(event: FormEvent) {
    event.preventDefault(); if (!prompt.trim()) return
    if (!apiKey.trim()) { notify('error', 'Enter the Agent API key before searching or comparing products.'); return }
    setBusy('search'); clearToast(); setPurchase(null)
    const searchRequest = { request: prompt.trim(), time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone }
    const keyFingerprint = `search:${JSON.stringify(searchRequest)}`
    try {
      const result = await request<SearchResult>('/api/v1/search', {
        ...json(searchRequest),
        headers: { 'Content-Type': 'application/json', 'Idempotency-Key': idempotencyKey(keyFingerprint), ...(apiKey.trim() ? { 'X-Agent-API-Key': apiKey.trim() } : {}), ...(paymentToken.trim() ? { 'X-Payment-Agent-Token': paymentToken.trim() } : {}) },
      })
      pendingIdempotencyKeys.current.delete(keyFingerprint)
      setSearch(result.action ? { ...result, results: subtractOrderStock(result.results, result.action.order) } : result); setSelected(initialQuantities(result))
      if (result.action) {
        setPurchase({ order: result.action.order, payment: result.action.payment })
        notify('success', result.action.kind === 'schedule' ? 'I found a match and scheduled the payment.' : 'I found a match and completed the purchase.')
        if (result.action.kind === 'schedule') await loadSchedules()
        else await loadHistory()
      } else if (result.criteria.intent === 'purchase' || result.criteria.intent === 'schedule') {
        notify('error', 'I could not find an available match within those constraints. Try a broader request.')
      }
    } catch (reason) { clearDefinitiveFailure(keyFingerprint, reason); fail(reason) } finally { setBusy('') }
  }
  async function loadHistory() {
    if (!apiKey.trim()) { notify('error', 'Enter the Agent API key to view purchase history.'); return }
    setBusy('history')
    try { setHistory(await request<History[]>('/api/v1/purchase-history', { headers: { 'X-Agent-API-Key': apiKey } })) } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  async function loadSchedules() {
    if (!apiKey.trim()) { notify('error', 'Enter the Agent API key to view schedules.'); return }
    setBusy('schedules')
    try { setScheduled(await request<Payment[]>('/api/v1/scheduled-purchases', { headers: { 'X-Agent-API-Key': apiKey } })) } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  async function cancelSchedule(payment: Payment) {
    setBusy(`cancel-${payment.id}`)
    try {
      const cancelled = await request<{ payment: Payment; stock_updates: { product_id: string; stock: number }[] }>(`/api/v1/scheduled-purchases/${payment.id}`, { method: 'DELETE', headers: { 'X-Agent-API-Key': apiKey } })
      setScheduled((current) => current.map((item) => item.id === cancelled.payment.id ? cancelled.payment : item))
      const stockByID = new Map(cancelled.stock_updates.map((item) => [item.product_id, item.stock]))
      setSearch((current) => current ? { ...current, results: current.results.map((result) => stockByID.has(result.product.id) ? { ...result, product: { ...result.product, stock: stockByID.get(result.product.id)! } } : result) } : current)
      notify('success', 'Schedule cancelled. Its stock and token budget reservation were released.')
    } catch (reason) { fail(reason) } finally { setBusy('') }
  }
  useEffect(() => {
    if (!apiKey.trim()) return
    const timer = window.setTimeout(() => {
      void (async () => { await loadHistory(); await loadSchedules() })()
    }, 350)
    return () => window.clearTimeout(timer)
  }, [apiKey])
  async function checkout(scheduledPayment: boolean) {
    if (!apiKey.trim()) { notify('error', 'Enter the Agent API key before purchasing.'); return }
    const invalidQuantity = Object.entries(selected).find(([productID, rawQuantity]) => {
      const quantity = Number(rawQuantity)
      const stock = search?.results.find(({ product }) => product.id === productID)?.product.stock ?? 0
      return rawQuantity.trim() === '' || !Number.isInteger(quantity) || quantity < 0 || quantity > stock
    })
    if (invalidQuantity) { notify('error', 'Enter a whole quantity between zero and the available stock before checkout.'); return }
    const items = Object.entries(selected).filter(([, rawQuantity]) => Number(rawQuantity) > 0).map(([product_id, rawQuantity]) => ({ product_id, quantity: Number(rawQuantity) }))
    if (!items.length) { notify('error', 'Choose at least one product.'); return }
    if (scheduledPayment && !scheduleAt) { notify('error', 'Choose a time for the scheduled payment.'); return }
    const criteria = search?.criteria
    const cap = criteria?.max_total_cents ?? total
    const purchaseRequest = { items, natural_language: prompt.trim(), max_total_cents: cap || undefined, min_price_cents: criteria?.min_price_cents ?? undefined, max_price_cents: criteria?.max_price_cents ?? undefined, currency: criteria?.currency ?? undefined, ...(scheduledPayment ? { scheduled_at: new Date(scheduleAt).toISOString() } : {}) }
    const keyFingerprint = `purchase:${JSON.stringify(purchaseRequest)}`
    setBusy(scheduledPayment ? 'schedule' : 'purchase'); clearToast(); setPurchase(null)
    try {
      const result = await request<{ order: Order; payment: Payment }>(scheduledPayment ? '/api/v1/scheduled-purchases' : '/api/v1/purchases', {
        ...json(purchaseRequest),
        headers: { 'Content-Type': 'application/json', ...(scheduledPayment ? {} : { 'Idempotency-Key': idempotencyKey(keyFingerprint) }), 'X-Agent-API-Key': apiKey, ...(paymentToken.trim() ? { 'X-Payment-Agent-Token': paymentToken.trim() } : {}) },
      })
      if (!scheduledPayment) pendingIdempotencyKeys.current.delete(keyFingerprint)
      setSearch((current) => current ? { ...current, results: subtractOrderStock(current.results, result.order) } : current)
      setSelected({})
      setPurchase(result); notify('success', scheduledPayment ? 'Payment scheduled.' : 'Purchase completed.')
      if (!scheduledPayment) await loadHistory()
      else await loadSchedules()
    } catch (reason) { if (!scheduledPayment) clearDefinitiveFailure(keyFingerprint, reason); fail(reason) } finally { setBusy('') }
  }
  function chooseProduct(product: Product, rawQuantity: string) {
    if (Number(rawQuantity) > 0) {
      const otherCurrency = search?.results.find(({ product: item }) => item.currency !== product.currency && Number(selected[item.id] ?? '0') > 0)?.product.currency
      if (otherCurrency) { notify('error', `One order can only use one currency. Remove the ${otherCurrency} selection first.`); return }
    }
    clearToast()
    setSelected({ ...selected, [product.id]: rawQuantity })
  }

  return <div className="shell">
    <header className="top"><a className="brand" href="#top"><span>✳</span> commonmarket <small>PERSONAL SHOPPER</small></a><div className="live"><i /> Your Agent is ready</div></header>
    <main id="top">
      <section className="hero"><div><div className="eyebrow">YOUR PERSONAL SHOPPER <b>✳</b></div><h1>Tell me what<br /><em>you have in mind.</em></h1><p>Ask to find or compare for suggestions. Say “buy” to let the Agent choose the strongest match and pay within your token limits, or “schedule” with a time.</p></div><aside className="hero-note"><span>01—03</span><b>Find with<br />intention.</b><small>Find · compare · buy · schedule</small></aside></section>
      <section className="columns">
        <div className="primary">
          {openAIStatus === 'configured' ? <form className="panel search-panel" onSubmit={find}><div className="panel-head"><div><span className="eyebrow">START WITH A REQUEST</span><h2>What are we looking for?</h2></div><span className="step">01 / SEARCH</span></div><textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} placeholder="A handmade housewarming gift under $80, maybe ceramic, available now…" rows={4} /><button className="button dark" disabled={busy === 'search' || !prompt.trim()}>{busy === 'search' ? 'Thinking…' : <>Find good matches <b>↗</b></>}</button></form> : <section className="panel search-panel config-state" role="status"><div className="panel-head"><div><span className="eyebrow">AGENT CONFIGURATION</span><h2>{openAIStatus === 'missing' ? 'Natural-language search is unavailable.' : openAIStatus === 'checking' ? 'Checking Agent configuration…' : 'Agent configuration could not be checked.'}</h2></div><span className="step">01 / SEARCH</span></div>{openAIStatus === 'missing' ? <p>OpenAI API key isn’t set. Add <code>OPENAI_API_KEY</code> to <code>.env</code>, restart the Agent with <code>docker compose up -d --build agent</code>, then refresh this page.</p> : openAIStatus === 'unavailable' ? <p>Could not check whether the OpenAI API key is configured. Refresh the page or check that the Agent service is running.</p> : <p>The Agent is checking whether natural-language search is available.</p>}</section>}
          {search && <section className="panel results"><div className="panel-head"><div><span className="eyebrow">{search.criteria.intent === 'history' ? 'PURCHASE MEMORY' : 'THE AGENT HEARD'}</span><h2>{search.criteria.intent === 'history' ? 'Past purchases' : search.criteria.intent || 'Your request'}</h2></div><span className="step">{search.criteria.intent === 'history' ? `${search.purchase_history?.length ?? 0} PURCHASES` : `${search.results.length} FINDS`}</span></div><div className="chips">{search.criteria.search_terms.map((term) => <span key={term}>{term}</span>)}{search.criteria.shop_name && <span>from {search.criteria.shop_name}</span>}{search.criteria.max_total_cents != null && <span>order ≤ {money(search.criteria.max_total_cents, search.criteria.currency ?? 'USD')}</span>}{search.criteria.max_price_cents != null && <span>item ≤ {money(search.criteria.max_price_cents, search.criteria.currency ?? 'USD')}</span>}{search.criteria.in_stock_only && <span>in stock</span>}</div>
            {search.unmatched_items?.length ? <p className="empty">Couldn’t find: {search.unmatched_items.map((item) => `${item.quantity} × ${item.search_term}`).join(', ')}. No purchase was made.</p> : null}
            {search.purchase_history && (search.purchase_history.length ? <div className="history-query-results">{search.purchase_history.map((entry) => <article className="history-query-entry" key={entry.order_id}><div className="history-query-meta"><b>{date(entry.purchased_at)}</b>{entry.is_demo && <span className="sample-tag">SAMPLE</span>}<small>Order {entry.order_id}</small></div><div className="history-query-items">{entry.items.map((item, index) => <div key={`${entry.order_id}-${index}`}><span>{item.quantity} × {item.product_name}</span><b>{money(item.subtotal_cents, entry.currency)}</b></div>)}</div></article>)}</div> : <p className="empty">No matching items in your recent purchase history.</p>)}
            {search.comparison && <div className="comparison-card"><div className="comparison-heading"><span className="comparison-mark">↔</span><div><span className="eyebrow">SIDE-BY-SIDE THINKING</span><h3>Here’s how they stack up.</h3></div></div><p>{search.comparison.summary}</p>{search.comparison.tradeoffs.length > 0 && <ul>{search.comparison.tradeoffs.map((tradeoff, index) => <li key={`${index}-${tradeoff}`}>{tradeoff}</li>)}</ul>}{search.comparison.recommended_product_id && <div className="recommendation"><b>Agent’s pick: {search.results.find((result) => result.product.id === search.comparison?.recommended_product_id)?.product.name}</b><span>{search.comparison.recommendation_reason}</span></div>}</div>}
            {search.results.map(({ product, shop_name, matched_term }, index) => <article className="result" key={`${product.id}-${matched_term}`}><div className={`art art-${index % 4}`}>{product.name.slice(0, 1)}</div><div className="result-copy">{search.comparison?.recommended_product_id === product.id && <span className="recommendation-tag">AGENT’S PICK</span>}<span className="eyebrow">{shop_name} · {matched_term || 'MATCH'}</span><h3>{product.name}</h3><p>{product.description || 'A thoughtful find from an independent shop.'}</p><b>{money(product.price_cents, product.currency)}</b><small>{product.stock} available</small></div><label className="quantity">QUANTITY<input type="number" step="1" disabled={product.stock < 1} value={selected[product.id] ?? '0'} onChange={(event) => chooseProduct(product, event.target.value)} /></label></article>)}
            {!search.results.length && !search.purchase_history && <p className="empty">No matches yet. Try describing a different style, shop, or budget.</p>}
            {!!search.results.length && <div className="purchase-box"><div className="order-total"><span>Selected total</span><b>{money(total, search.criteria.currency ?? 'USD')}</b></div><div className="checkout-row"><label className="schedule-date">Schedule for<input type="datetime-local" value={scheduleAt} onChange={(event) => setScheduleAt(event.target.value)} /></label><button className="button outline" disabled={!total || Boolean(busy)} onClick={() => void checkout(true)}>Schedule payment</button><button className="button dark" disabled={!total || Boolean(busy)} onClick={() => void checkout(false)}>{busy === 'purchase' ? 'Working…' : 'Purchase now ↗'}</button></div></div>}
          </section>}
          {purchase && <section className="panel receipt"><div className="eyebrow">{purchase.payment.status.toUpperCase()}</div><h2>{purchase.payment.scheduled_at ? 'Payment scheduled' : 'Your purchase is in.'}</h2><p>Order {purchase.order.id}</p><div className="receipt-total"><span>{purchase.order.items.map((item) => `${item.quantity} × ${item.product_name}`).join(' · ')}</span><b>{money(purchase.order.total_cents, purchase.order.currency)}</b></div><small>Payment reference {purchase.payment.id}</small></section>}
        </div>
        <aside className="rail">
          <section className="panel access"><span className="eyebrow">PRIVATE CONNECTION</span><h2>Agent access</h2><p>Paste a token from the <a href="http://localhost:5175/">Payment Provider console</a>. Both credentials stay in this browser tab and are sent only when needed.</p><label>AGENT API KEY<input type="password" value={apiKey} onChange={(event) => saveKey(event.target.value)} placeholder="X-Agent-API-Key" autoComplete="off" /></label><label className="payment-token-field">PAYMENT PROVIDER TOKEN<input type="password" value={paymentToken} onChange={(event) => savePaymentToken(event.target.value)} placeholder="Paste the one-time bearer token" autoComplete="off" /></label><div className="secure"><span>◈</span> Both secrets stay in this tab; no restart needed</div></section>
          <section className="panel rail-card"><div className="panel-head"><div><span className="eyebrow">YOUR MEMORY</span><h2>Recent purchases</h2></div><button className="link" disabled={busy === 'history'} onClick={() => void loadHistory()}>{busy === 'history' ? 'Loading' : 'Refresh ↻'}</button></div>{orderedHistory.length ? orderedHistory.slice(0, 5).map((item) => <div className="memory" key={item.order_id}><div><b>{item.items.map((line) => line.product_name).join(', ')}</b><small>Order {item.order_id}</small><small>{date(item.purchased_at)}</small>{item.is_demo && <span className="sample-tag">SAMPLE PURCHASE</span>}</div><strong>{money(item.total_cents, item.currency)}</strong></div>) : <p className="empty small">Load your history to let the agent remember what you’ve bought.</p>}</section>
          <section className="panel rail-card"><div className="panel-head"><div><span className="eyebrow">COMING UP</span><h2>Scheduled payments</h2></div><button className="link" disabled={busy === 'schedules'} onClick={() => void loadSchedules()}>{busy === 'schedules' ? 'Loading' : 'Refresh ↻'}</button></div>{orderedSchedules.length ? orderedSchedules.slice(0, 5).map((payment) => <div className="memory" key={payment.id}><div><b>{money(payment.amount_cents, payment.currency)}</b><small>Order {payment.order_id}</small><small>{payment.scheduled_at ? date(payment.scheduled_at) : 'Time pending'}</small></div><div className="scheduled-actions"><span className={`status ${payment.status}`}>{payment.status.replaceAll('_', ' ')}</span>{(payment.status === 'scheduled' || payment.status === 'canceling') && <button className="cancel-schedule" disabled={busy === `cancel-${payment.id}`} onClick={() => void cancelSchedule(payment)}>{busy === `cancel-${payment.id}` ? 'Cancelling…' : payment.status === 'canceling' ? 'Retry cancel' : 'Cancel schedule'}</button>}</div></div>) : <p className="empty small">No scheduled payments loaded.</p>}</section>
          <div className="privacy-note"><span>✳</span><p>Limits are checked by the Payment Provider when a payment is made. The order ceiling you set here is also checked before checkout.</p></div>
        </aside>
      </section>
      {toast && <div className={`toast ${toast.kind === 'error' ? 'error' : ''}`} role={toast.kind === 'error' ? 'alert' : 'status'}><b>{toast.kind === 'error' ? 'Couldn’t complete that.' : 'Done.'}</b> {toast.message}<button onClick={clearToast} aria-label="Dismiss notification">×</button></div>}
    </main>
    <footer><b>c commonmarket</b><span>Thoughtful finds, with a little help.</span><a href="http://localhost:5173">Browse the market ↗</a></footer>
  </div>
}
