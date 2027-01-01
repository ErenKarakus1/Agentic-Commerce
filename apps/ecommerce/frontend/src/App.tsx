import { type FormEvent, useEffect, useMemo, useRef, useState } from 'react'

type Shop = { id: string; name: string; description: string }
type Product = { id: string; shop_id: string; name: string; description: string; price_cents: number; currency: string; stock: number; active: boolean }
type SearchResult = { criteria: { intent: string; max_total_cents: number | null; max_price_cents: number | null; min_price_cents: number | null; currency: string | null }; results: { product: Product; shop_name: string; matched_term: string }[]; comparison?: { summary: string; tradeoffs: string[]; recommended_product_id: string | null; recommendation_reason: string } }
type Payment = { id: string; order_id: string; agent_id: string; payment_reference?: string; amount_cents: number; currency: string; status: string; scheduled_at?: string; created_at: string }
type Order = { id: string; status: string; total_cents: number; currency: string; created_at: string; paid_at?: string; payment_reference?: string; items: { product_id: string; product_name: string; quantity: number; unit_price_cents: number; subtotal_cents: number }[] }
type HistoryEntry = { order_id: string; payment_reference: string; total_cents: number; currency: string; items: Order['items']; purchased_at: string }
type Token = { id: string; agent_id: string; currency: string; max_total_cents: number; max_payment_cents: number; spent_cents: number; issued_at: string; expires_at: string; revoked_at?: string; status: string }
type IssuedToken = { token: string; id: string; agent_id: string; currency: string; max_total_cents: number; max_payment_cents: number; expires_at: string }
type BagLine = { product: Product; quantity: number }
type Page = 'market' | 'agent' | 'manage' | 'tokens'

const commerce = '/api/commerce'
const agent = '/api/agent'
const paymentAPI = '/api/payments'
const agentWorkspaceURL = 'http://localhost:5174/'

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const body = await response.json() as { error?: string }
      if (body.error) message = body.error
    } catch { /* use the status message */ }
    throw new Error(message)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

function jsonBody(body: unknown): RequestInit {
  return { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
}

function money(cents: number, currency = 'USD') {
  try { return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(cents / 100) }
  catch { return `${(cents / 100).toFixed(2)} ${currency}` }
}

function dateLabel(value?: string) {
  if (!value) return '—'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

function App() {
  const [page, setPage] = useState<Page>('market')
  const [shops, setShops] = useState<Shop[]>([])
  const [products, setProducts] = useState<Product[]>([])
  const [shopFilter, setShopFilter] = useState('all')
  const [catalogQuery, setCatalogQuery] = useState('')
  const [catalogBusy, setCatalogBusy] = useState(true)
  const [catalogError, setCatalogError] = useState('')
  const [bag, setBag] = useState<Record<string, BagLine>>({})
  const [agentPrompt, setAgentPrompt] = useState('')
  const [searchResponse, setSearchResponse] = useState<SearchResult | null>(null)
  const [criteriaPrompt, setCriteriaPrompt] = useState('')
  const [searchBusy, setSearchBusy] = useState(false)
  const [agentKey, setAgentKey] = useState(() => sessionStorage.getItem('agent-api-key') ?? '')
  const [ecommerceAdminKey, setEcommerceAdminKey] = useState(() => sessionStorage.getItem('ecommerce-admin-key') ?? '')
  const [adminKey, setAdminKey] = useState(() => sessionStorage.getItem('payment-admin-key') ?? '')
  const [busyAction, setBusyAction] = useState('')
  const [notice, setNotice] = useState('')
  const noticeTimer = useRef<number | null>(null)
  const [orderLookupID, setOrderLookupID] = useState('')
  const [lookedUpOrder, setLookedUpOrder] = useState<Order | null>(null)
  const [orderLookupBusy, setOrderLookupBusy] = useState(false)
  const [purchase, setPurchase] = useState<{ order: Order; payment: Payment } | null>(null)
  const [scheduleDate, setScheduleDate] = useState('')
  const [scheduledPayments, setScheduledPayments] = useState<Payment[]>([])
  const [purchaseHistory, setPurchaseHistory] = useState<HistoryEntry[]>([])
  const [tokens, setTokens] = useState<Token[]>([])
  const [newToken, setNewToken] = useState<IssuedToken | null>(null)
  const [tokenForm, setTokenForm] = useState({ agent_id: '', currency: 'USD', total: '250', perPayment: '100', ttl: '1800' })

  const shopCounts = useMemo(() => {
    const counts = new Map<string, number>()
    for (const product of products) counts.set(product.shop_id, (counts.get(product.shop_id) ?? 0) + 1)
    return counts
  }, [products])
  const visibleProducts = useMemo(() => products.filter((product) => shopFilter === 'all' || product.shop_id === shopFilter), [products, shopFilter])
  const bagItems = Object.values(bag)
  const bagCount = bagItems.reduce((total, line) => total + line.quantity, 0)
  const bagTotal = bagItems.reduce((total, line) => total + line.product.price_cents * line.quantity, 0)
  const bagCurrency = bagItems[0]?.product.currency ?? 'USD'

  async function loadCatalog(query = catalogQuery, includeArchived = false) {
    setCatalogBusy(true)
    setCatalogError('')
    try {
      const params = new URLSearchParams()
      if (query.trim()) params.set('q', query.trim())
      if (includeArchived) params.set('include_archived', 'true')
      const suffix = params.size ? `?${params.toString()}` : ''
      const [nextShops, nextProducts] = await Promise.all([
        request<Shop[]>(`${commerce}/shops`),
        request<Product[]>(`${commerce}/products${suffix}`),
      ])
      setShops(nextShops)
      setProducts(nextProducts)
    } catch (error) { setCatalogError(error instanceof Error ? error.message : 'Catalog could not load') }
    finally { setCatalogBusy(false) }
  }

  useEffect(() => { void loadCatalog('') }, [])
  useEffect(() => () => { if (noticeTimer.current !== null) window.clearTimeout(noticeTimer.current) }, [])

  function tell(message: string) {
    if (noticeTimer.current !== null) window.clearTimeout(noticeTimer.current)
    setNotice(message)
    noticeTimer.current = window.setTimeout(() => { setNotice(''); noticeTimer.current = null }, 5000)
  }

  function clearNotice() {
    if (noticeTimer.current !== null) window.clearTimeout(noticeTimer.current)
    noticeTimer.current = null
    setNotice('')
  }

  function addToBag(product: Product) {
    const shopName = shops.find((shop) => shop.id === product.shop_id)?.name ?? 'the catalog'
    const destination = new URL(agentWorkspaceURL)
    destination.searchParams.set('request', `Find ${product.name} from ${shopName}`)
    window.location.assign(destination.toString())
  }

  function changeQuantity(productId: string, quantity: number) {
    setBag((current) => {
      const next = { ...current }
      if (quantity <= 0) delete next[productId]
      else if (next[productId]) next[productId] = { ...next[productId], quantity: Math.min(quantity, next[productId].product.stock) }
      return next
    })
  }

  function saveAgentKey(value: string) {
    setAgentKey(value)
    sessionStorage.setItem('agent-api-key', value)
  }

  function saveAdminKey(value: string) {
    setAdminKey(value)
    sessionStorage.setItem('payment-admin-key', value)
  }

  function saveEcommerceAdminKey(value: string) {
    setEcommerceAdminKey(value)
    sessionStorage.setItem('ecommerce-admin-key', value)
  }

  async function runAgentSearch(event: FormEvent) {
    event.preventDefault()
    if (!agentPrompt.trim()) return
    setSearchBusy(true)
    setPurchase(null)
    try {
      const result = await request<SearchResult>(`${agent}/search`, jsonBody({ request: agentPrompt.trim() }))
      setSearchResponse(result)
      setCriteriaPrompt(agentPrompt.trim())
      if (!result.results.length) tell('No matching products found. Try a broader description.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Agent search failed') }
    finally { setSearchBusy(false) }
  }

  async function submitPurchase(scheduled: boolean) {
    if (!agentKey.trim()) { tell('Enter the Agent API key to continue.'); return }
    if (!bagItems.length) { tell('Add at least one product to the Agent brief.'); return }
    if (scheduled && !scheduleDate) { tell('Choose when the payment should run.'); return }
    setBusyAction(scheduled ? 'schedule' : 'purchase')
    try {
      const constraints = criteriaPrompt === agentPrompt.trim() ? searchResponse?.criteria : undefined
      const body = {
        items: bagItems.map((line) => ({ product_id: line.product.id, quantity: line.quantity })),
        natural_language: agentPrompt.trim() || undefined,
        max_total_cents: constraints?.max_total_cents ?? (bagTotal > 0 ? bagTotal : undefined),
        min_price_cents: constraints?.min_price_cents ?? undefined,
        max_price_cents: constraints?.max_price_cents ?? undefined,
        currency: constraints?.currency ?? undefined,
        ...(scheduled ? { scheduled_at: new Date(scheduleDate).toISOString() } : {}),
      }
      const path = scheduled ? `${agent}/scheduled-purchases` : `${agent}/purchases`
      const result = await request<{ order: Order; payment: Payment; history_saved?: boolean }>(path, {
        ...jsonBody(body), headers: { 'Content-Type': 'application/json', 'X-Agent-API-Key': agentKey },
      })
      setPurchase(result)
      if (!scheduled) {
        setBag({})
        if (result.history_saved && result.payment.payment_reference) {
          setPurchaseHistory((current) => [{ order_id: result.order.id, payment_reference: result.payment.payment_reference!, total_cents: result.order.total_cents, currency: result.order.currency, items: result.order.items, purchased_at: new Date().toISOString() }, ...current].slice(0, 100))
        }
      }
      tell(scheduled ? 'Payment scheduled. You can follow its status below.' : 'Purchase completed.')
      if (scheduled) await loadScheduledPayments()
    } catch (error) { tell(error instanceof Error ? error.message : 'Purchase could not be completed') }
    finally { setBusyAction('') }
  }

  async function loadScheduledPayments() {
    if (!agentKey.trim()) { tell('Enter the Agent API key to view schedules.'); return }
    setBusyAction('schedules')
    try {
      const result = await request<Payment[]>(`${agent}/scheduled-purchases`, { headers: { 'X-Agent-API-Key': agentKey } })
      setScheduledPayments(result)
    } catch (error) { tell(error instanceof Error ? error.message : 'Scheduled payments could not load') }
    finally { setBusyAction('') }
  }

  async function loadPurchaseHistory() {
    if (!agentKey.trim()) { tell('Enter the Agent API key to view purchase history.'); return }
    setBusyAction('history')
    try {
      const result = await request<HistoryEntry[]>(`${agent}/purchase-history`, { headers: { 'X-Agent-API-Key': agentKey } })
      setPurchaseHistory(result)
    } catch (error) { tell(error instanceof Error ? error.message : 'Purchase history could not load') }
    finally { setBusyAction('') }
  }

  async function lookupOrder(event: FormEvent) {
    event.preventDefault()
    if (!orderLookupID.trim()) return
    setOrderLookupBusy(true)
    setLookedUpOrder(null)
    try {
      const order = await request<Order>(`${commerce}/order-tracking/${encodeURIComponent(orderLookupID.trim())}`)
      setLookedUpOrder(order)
    } catch (error) { tell(error instanceof Error ? error.message : 'Order could not be found') }
    finally { setOrderLookupBusy(false) }
  }

  async function loadTokens() {
    if (!adminKey.trim()) { tell('Enter the Payment Provider admin key first.'); return }
    setBusyAction('tokens')
    try {
      const result = await request<Token[]>(`${paymentAPI}/agent-tokens`, { headers: { 'X-Payment-Admin-Key': adminKey } })
      setTokens(result)
    } catch (error) { tell(error instanceof Error ? error.message : 'Tokens could not load') }
    finally { setBusyAction('') }
  }

  async function issueToken(event: FormEvent) {
    event.preventDefault()
    if (!adminKey.trim()) { tell('Enter the Payment Provider admin key first.'); return }
    const total = Math.round(Number(tokenForm.total) * 100)
    const perPayment = Math.round(Number(tokenForm.perPayment) * 100)
    const ttl = Number(tokenForm.ttl)
    setBusyAction('issue')
    try {
      const result = await request<IssuedToken>(`${paymentAPI}/agent-tokens`, {
        ...jsonBody({ agent_id: tokenForm.agent_id.trim(), currency: tokenForm.currency.trim().toUpperCase(), max_total_cents: total, max_payment_cents: perPayment, ttl_seconds: ttl }),
        headers: { 'Content-Type': 'application/json', 'X-Payment-Admin-Key': adminKey },
      })
      setNewToken(result)
      await loadTokens()
      tell('Token issued. Copy the bearer token now; it cannot be displayed again.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Token could not be issued') }
    finally { setBusyAction('') }
  }

  async function revokeToken(token: Token) {
    if (!window.confirm(`Revoke this token for agent ${token.agent_id}?`)) return
    setBusyAction(`revoke-${token.id}`)
    try {
      await request<void>(`${paymentAPI}/agent-tokens/${token.id}`, { method: 'DELETE', headers: { 'X-Payment-Admin-Key': adminKey } })
      setTokens((current) => current.map((item) => item.id === token.id ? { ...item, status: 'revoked', revoked_at: new Date().toISOString() } : item))
      tell('Payment token revoked.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Token could not be revoked') }
    finally { setBusyAction('') }
  }

  const chosenIds = new Set(bagItems.map((line) => line.product.id))

  return (
    <div className="app-shell">
      <div className="announcement"><span className="announcement-dot" /> Independent shops, all in one place <span className="announcement-right">A better way to find your next favorite thing&nbsp; ↗</span></div>
      <header className="topbar">
        <button className="wordmark" onClick={() => setPage('market')} aria-label="Common Market home"><span className="brand-symbol">c</span> common<span>market</span></button>
        <nav className="main-nav" aria-label="Main navigation">
          <button className={page === 'market' ? 'nav-link active' : 'nav-link'} onClick={() => { setPage('market'); void loadCatalog('') }}>Discover</button>
          <a className="nav-link app-link" href={agentWorkspaceURL}>Agent workspace <span className="nav-spark">✳</span></a>
          <button className={page === 'manage' ? 'nav-link active' : 'nav-link'} onClick={() => { setPage('manage'); void loadCatalog('', true) }}>Manage</button>
          <a className="nav-link app-link" href="http://localhost:5175/">Payment Provider <span>↗</span></a>
        </nav>
        <a className="bag-trigger" href={agentWorkspaceURL}><span className="bag-icon">✳</span><span>Open Agent</span><b>↗</b></a>
      </header>

      <main>
        {page === 'market' && <>
          <section className="hero">
            <div className="hero-copy">
              <div className="eyebrow"><span /> A little more thoughtful</div>
              <h1>Good things,<br /><em>from good shops.</em></h1>
              <p>Meet the independent makers and neighborhood shops that make everyday finds feel special.</p>
              <form className="hero-search" onSubmit={(event) => { event.preventDefault(); void loadCatalog(catalogQuery) }}>
                <span className="search-glyph">⌕</span>
                <input value={catalogQuery} onChange={(event) => setCatalogQuery(event.target.value)} placeholder="Try ceramic mugs, linen, coffee..." aria-label="Search products" />
                <button type="submit" aria-label="Search">↗</button>
              </form>
              <div className="hero-note"><span className="avatar-stack"><i>M</i><i>A</i><i>J</i></span> Curated from <strong>{shops.length || 'local'} independent shops</strong></div>
            </div>
            <div className="hero-art" aria-label="Colorful still life illustration">
              <div className="art-sun" />
              <div className="art-card art-card-one"><span className="art-bowl" /><small>slow mornings</small></div>
              <div className="art-card art-card-two"><span className="art-vase"><i /></span><small>made by hand</small></div>
              <div className="art-leaf leaf-one" /><div className="art-leaf leaf-two" />
              <div className="art-stamp">MADE<br />WITH<br /><b>CARE</b></div>
              <div className="art-caption">FIND YOUR<br /><strong>EVERYDAY</strong><br />FAVORITE <span>↗</span></div>
            </div>
            <div className="hero-index">01 <span>/ 03</span></div>
          </section>

          <section className="shop-strip">
            <div className="section-kicker">A GOOD PLACE TO START</div>
            <div className="shop-strip-row">
              <h2>Little shops,<br />big personality.</h2>
              <div className="shop-pills">
                <button className={shopFilter === 'all' ? 'shop-pill selected' : 'shop-pill'} onClick={() => setShopFilter('all')}>Everything <span>{products.length}</span></button>
                {shops.map((shop, index) => <button key={shop.id} className={shopFilter === shop.id ? 'shop-pill selected' : 'shop-pill'} onClick={() => setShopFilter(shop.id)}><span className={`mini-shop mini-${index % 4}`}>{shop.name.charAt(0)}</span>{shop.name}<span>{shopCounts.get(shop.id) ?? 0}</span></button>)}
              </div>
            </div>
          </section>

          <section className="catalog-section">
            <div className="catalog-heading"><div><div className="section-kicker">THE GOOD STUFF</div><h2>Things you’ll want to keep.</h2></div><div className="catalog-meta"><span className="live-dot" /> {visibleProducts.length} finds <span className="heading-rule" /> <a href={`${agentWorkspaceURL}?request=${encodeURIComponent('Help me find something thoughtful from these shops.')}`}>Need a hand? Ask your agent <b>↗</b></a></div></div>
            {catalogError && <div className="error-banner">Couldn’t reach the catalog: {catalogError}</div>}
            {catalogBusy ? <div className="loading-panel"><span className="spinner" />Gathering the good stuff...</div> : visibleProducts.length ? <div className="product-grid">{visibleProducts.map((product, index) => <ProductCard key={product.id} product={product} shopName={shops.find((shop) => shop.id === product.shop_id)?.name ?? 'Independent shop'} index={index} onAdd={addToBag} />)}</div> : <div className="empty-panel"><span>✳</span><h3>Nothing here just yet.</h3><p>Try another shop or search for something else.</p></div>}
          </section>

          <section className="order-lookup"><div className="lookup-copy"><div className="section-kicker">ALREADY FOUND SOMETHING?</div><h2>See how it’s going.</h2><p>Paste your order UUID to check its latest payment status and item details.</p></div><form onSubmit={lookupOrder}><label htmlFor="order-uuid">ORDER UUID</label><div className="lookup-input"><input id="order-uuid" value={orderLookupID} onChange={(event) => setOrderLookupID(event.target.value)} placeholder="Paste your order ID" /><button className="button button-dark" disabled={orderLookupBusy || !orderLookupID.trim()}>{orderLookupBusy ? 'Looking...' : <>Find order <span>↗</span></>}</button></div></form>{lookedUpOrder && <div className="looked-up-order"><div className="lookup-order-top"><div><div className="section-kicker">ORDER {lookedUpOrder.id}</div><span className="lookup-date">Created {dateLabel(lookedUpOrder.created_at)}</span></div><StatusPill status={lookedUpOrder.status} /></div><div className="lookup-order-items">{lookedUpOrder.items.map((item) => <div key={item.product_id}><span>{item.quantity} × {item.product_name}</span><b>{money(item.subtotal_cents, lookedUpOrder.currency)}</b></div>)}</div><div className="lookup-order-total"><span>Total</span><b>{money(lookedUpOrder.total_cents, lookedUpOrder.currency)}</b></div>{lookedUpOrder.paid_at && <small className="paid-note">Paid {dateLabel(lookedUpOrder.paid_at)}</small>}</div>}</section>

          <section className="agent-invite"><div className="invite-mark">✳</div><div><div className="section-kicker">A SHOPPING PARTNER WITH GOOD TASTE</div><h2>Tell your agent what you have in mind.</h2><p>It’ll search across shops, compare similar finds, and keep your budget in mind.</p></div><a className="button button-light" href={agentWorkspaceURL}>Meet your agent <span>↗</span></a></section>
        </>}

        {page === 'agent' && <section className="workspace-page">
          <div className="workspace-intro"><div><div className="eyebrow"><span /> YOUR PERSONAL SHOPPER</div><h1>Let’s find<br /><em>your kind of good.</em></h1><p>Describe what you’re looking for. Your agent will search across every shop and keep your limits in mind.</p></div><div className="workspace-doodle">✳<span>YOUR<br />AGENT<br />IS READY</span></div></div>
          <div className="agent-layout">
            <div className="agent-main">
              <form className="prompt-card" onSubmit={runAgentSearch}><div className="prompt-label"><span className="prompt-icon">✳</span><div><b>What are we looking for?</b><small>Use plain language — budget, style, shop, anything.</small></div><span className="step-chip">01 / SEARCH</span></div><textarea value={agentPrompt} onChange={(event) => { setAgentPrompt(event.target.value); setSearchResponse(null); setCriteriaPrompt('') }} placeholder="I’m looking for a thoughtful housewarming gift under $80. Something handmade, maybe ceramic, and available now..." rows={4} /><div className="prompt-foot"><span>⌘ &nbsp;Your agent reads between the lines.</span><button className="button button-dark" disabled={searchBusy || !agentPrompt.trim()}>{searchBusy ? <><span className="spinner light-spinner" /> Thinking</> : <>Find my match <span>↗</span></>}</button></div></form>
              {searchResponse && <div className="agent-results"><div className="results-heading"><div><div className="section-kicker">A FEW GOOD MATCHES</div><h2>Here’s what turned up.</h2></div><span className="result-count">{searchResponse.results.length} finds</span></div><div className="criteria-row">{searchResponse.criteria.max_total_cents != null && <span>Budget up to {money(searchResponse.criteria.max_total_cents, searchResponse.criteria.currency ?? 'USD')}</span>}{searchResponse.criteria.max_price_cents != null && <span>Per item under {money(searchResponse.criteria.max_price_cents, searchResponse.criteria.currency ?? 'USD')}</span>}{searchResponse.criteria.currency && <span>{searchResponse.criteria.currency}</span>}</div>
                {searchResponse.comparison && <div className="comparison-callout"><span className="comparison-label">AGENT COMPARISON</span><p>{searchResponse.comparison.summary}</p>{searchResponse.comparison.tradeoffs.length > 0 && <ul>{searchResponse.comparison.tradeoffs.map((tradeoff, index) => <li key={`${index}-${tradeoff}`}>{tradeoff}</li>)}</ul>}{searchResponse.comparison.recommended_product_id && <div className="comparison-pick"><b>Recommended: {searchResponse.results.find((result) => result.product.id === searchResponse.comparison?.recommended_product_id)?.product.name}</b><span>{searchResponse.comparison.recommendation_reason}</span></div>}</div>}
                <div className="agent-product-list">{searchResponse.results.map((result, index) => <div className="agent-product" key={result.product.id}><div className={`result-art art-tone-${index % 4}`}><span>{result.product.name.slice(0, 1)}</span><i /></div><div className="result-copy">{searchResponse.comparison?.recommended_product_id === result.product.id && <span className="comparison-badge">AGENT’S PICK</span>}<div className="result-shop">{result.shop_name} <span>·</span> {result.matched_term}</div><h3>{result.product.name}</h3><p>{result.product.description || 'A thoughtful find from an independent shop.'}</p><strong>{money(result.product.price_cents, result.product.currency)} · {result.product.stock > 0 ? `${result.product.stock} in stock` : 'out of stock'}</strong></div><button disabled={!chosenIds.has(result.product.id) && result.product.stock < 1} className={chosenIds.has(result.product.id) ? 'select-product selected' : 'select-product'} onClick={() => chosenIds.has(result.product.id) ? changeQuantity(result.product.id, 0) : addToBag(result.product)}>{chosenIds.has(result.product.id) ? '✓ Added' : '+ Add'}</button></div>)}</div>
              </div>}
              {purchase && <div className="purchase-receipt"><div className="receipt-check">✓</div><div><div className="section-kicker">{purchase.payment.status === 'scheduled' ? 'PAYMENT SCHEDULED' : 'ORDER COMPLETE'}</div><h2>{purchase.payment.status === 'scheduled' ? 'It’s on the calendar.' : 'A good choice.'}</h2><p>Order <code>{purchase.order.id}</code> · {money(purchase.order.total_cents, purchase.order.currency)} <button className="copy-id-button" onClick={() => { void navigator.clipboard.writeText(purchase.order.id); tell('Order UUID copied.') }}>Copy ID</button></p>{purchase.payment.scheduled_at && <p>Payment planned for {dateLabel(purchase.payment.scheduled_at)}</p>}</div></div>}
            </div>
            <aside className="agent-sidebar"><div className="side-title"><div><span className="section-kicker">YOUR SHORTLIST</span><h2>Agent brief <span>{bagCount}</span></h2></div><button className="text-button" onClick={() => setBag({})} disabled={!bagCount}>Clear</button></div>
              {bagItems.length ? <><div className="bag-lines">{bagItems.map((line) => <div className="bag-line" key={line.product.id}><div className="bag-thumb">{line.product.name.slice(0, 1)}</div><div className="bag-line-copy"><b>{line.product.name}</b><small>{money(line.product.price_cents, line.product.currency)} each</small><div className="quantity-control"><button onClick={() => changeQuantity(line.product.id, line.quantity - 1)} aria-label="Decrease quantity">−</button><span>{line.quantity}</span><button onClick={() => changeQuantity(line.product.id, line.quantity + 1)} aria-label="Increase quantity">+</button></div></div><strong>{money(line.product.price_cents * line.quantity, line.product.currency)}</strong></div>)}</div><div className="bag-total"><span>Current total</span><b>{money(bagTotal, bagCurrency)}</b></div></> : <div className="bag-empty"><span>◌</span><p>Your shortlist is waiting.<br />Add a find from Discover or Agent search.</p></div>}
              <label className="key-label">AGENT ACCESS KEY <span>stored for this tab only</span><input type="password" value={agentKey} onChange={(event) => saveAgentKey(event.target.value)} placeholder="Enter X-Agent-API-Key" autoComplete="off" /></label>
              <button className="button button-dark full-button" disabled={!bagItems.length || busyAction === 'purchase'} onClick={() => void submitPurchase(false)}>{busyAction === 'purchase' ? 'Working on it...' : <>Purchase shortlist <span>↗</span></>}</button>
              <div className="schedule-box"><div className="schedule-title"><span>◷</span><b>Plan it for later</b></div><input type="datetime-local" value={scheduleDate} onChange={(event) => setScheduleDate(event.target.value)} /><button className="button button-outline full-button" disabled={!bagItems.length || busyAction === 'schedule'} onClick={() => void submitPurchase(true)}>{busyAction === 'schedule' ? 'Scheduling...' : 'Schedule payment'}</button></div>
              <button className="scheduled-link" onClick={() => void loadScheduledPayments()}>{busyAction === 'schedules' ? 'Loading schedules...' : 'See scheduled payments'} <span>↗</span></button>
              <button className="scheduled-link history-link" onClick={() => void loadPurchaseHistory()}>{busyAction === 'history' ? 'Loading history...' : 'Remembered purchases'} <span>↗</span></button>
            </aside>
          </div>
          {scheduledPayments.length > 0 && <section className="schedule-list"><div className="catalog-heading"><div><div className="section-kicker">YOUR PAYMENT CALENDAR</div><h2>Coming up, or already done.</h2></div></div><div className="schedule-table">{scheduledPayments.map((payment) => <div className="schedule-row" key={payment.id}><div><b>{money(payment.amount_cents, payment.currency)}</b><small>Order {payment.order_id.slice(0, 8)}…</small></div><span>{dateLabel(payment.scheduled_at)}</span><StatusPill status={payment.status} /><code>{payment.id.slice(0, 8)}…</code></div>)}</div></section>}
          {purchaseHistory.length > 0 && <section className="schedule-list history-list"><div className="catalog-heading"><div><div className="section-kicker">WHAT YOU’VE PICKED BEFORE</div><h2>Your purchase memory.</h2></div><button className="text-button" onClick={() => void loadPurchaseHistory()}>↻ Refresh</button></div><div className="schedule-table">{purchaseHistory.map((entry) => <div className="history-row" key={entry.order_id}><div className="history-order"><b>{money(entry.total_cents, entry.currency)}</b><small>{dateLabel(entry.purchased_at)}</small></div><div className="history-items">{entry.items.map((item) => `${item.quantity} × ${item.product_name}`).join(' · ')}</div><code>{entry.order_id.slice(0, 8)}…</code></div>)}</div><p className="history-note">When you ask for something “like last time” or “your usual,” the Agent can use these product names to understand what you mean.</p></section>}
        </section>}

        {page === 'manage' && <ManagePage shops={shops} products={products} adminKey={ecommerceAdminKey} onAdminKeyChange={saveEcommerceAdminKey} onRefresh={() => loadCatalog('', true)} tell={tell} />}

        {page === 'tokens' && <section className="workspace-page token-page"><div className="workspace-intro token-intro"><div><div className="eyebrow"><span /> PAYMENT PROVIDER</div><h1>Clear limits.<br /><em>Good boundaries.</em></h1><p>Issue short-lived payment access for an Agent, see what each token can spend, and revoke access whenever you need.</p></div><div className="token-doodle">$<span>SPEND<br />WITH<br />CARE</span></div></div>
          <div className="admin-key-card"><div><span className="key-shield">⌑</span><div><b>Admin access</b><small>Your key stays in this browser tab and is sent only to the Payment Provider.</small></div></div><input type="password" value={adminKey} onChange={(event) => saveAdminKey(event.target.value)} placeholder="Enter X-Payment-Admin-Key" autoComplete="off" /><button className="button button-dark" onClick={() => void loadTokens()} disabled={busyAction === 'tokens'}>{busyAction === 'tokens' ? 'Loading...' : 'Load issued tokens'}</button></div>
          <div className="token-layout"><section className="token-form-card"><div className="section-kicker">ISSUE NEW ACCESS</div><h2>Set the guardrails.</h2><p>Choose the Agent identity, limit currency, total budget, per-payment ceiling, and token lifetime.</p><form onSubmit={issueToken}><label>AGENT UUID<input required value={tokenForm.agent_id} onChange={(event) => setTokenForm({ ...tokenForm, agent_id: event.target.value })} placeholder="00000000-0000-0000-0000-000000000000" /></label><label>LIMIT CURRENCY<input required minLength={3} maxLength={3} value={tokenForm.currency} onChange={(event) => setTokenForm({ ...tokenForm, currency: event.target.value.toUpperCase() })} /></label><div className="form-pair"><label>TOTAL SPEND LIMIT<input type="number" min="0.01" step="0.01" required value={tokenForm.total} onChange={(event) => setTokenForm({ ...tokenForm, total: event.target.value })} /><small>{tokenForm.currency} amount</small></label><label>PER PAYMENT LIMIT<input type="number" min="0.01" step="0.01" required value={tokenForm.perPayment} onChange={(event) => setTokenForm({ ...tokenForm, perPayment: event.target.value })} /><small>{tokenForm.currency} amount</small></label></div><label>EXPIRES AFTER<select value={tokenForm.ttl} onChange={(event) => setTokenForm({ ...tokenForm, ttl: event.target.value })}><option value="300">5 minutes</option><option value="900">15 minutes</option><option value="1800">30 minutes</option><option value="3600">1 hour</option></select></label><button className="button button-dark full-button" disabled={busyAction === 'issue'}>{busyAction === 'issue' ? 'Issuing...' : <>Issue payment token <span>↗</span></>}</button></form>{newToken && <div className="issued-secret"><div className="secret-header"><span>ONE-TIME TOKEN</span><button onClick={() => { void navigator.clipboard.writeText(newToken.token); tell('Token copied.') }}>Copy</button></div><code>{newToken.token}</code><p>Copy it now and configure the Agent. This secret won’t be shown again.</p></div>}</section>
            <section className="token-list-card"><div className="token-list-heading"><div><div className="section-kicker">ACCESS LEDGER</div><h2>Issued to Agents <span>{tokens.length}</span></h2></div><button className="text-button" onClick={() => void loadTokens()}>↻ Refresh</button></div>{tokens.length ? <div className="token-list">{tokens.map((token) => <div className="token-item" key={token.id}><div className="token-item-top"><div className="token-avatar">✳</div><div className="token-identity"><b>Agent {token.agent_id.slice(0, 8)}…</b><small>Issued {dateLabel(token.issued_at)}</small></div><StatusPill status={token.status} /></div><div className="limit-grid"><div><small>TOTAL LIMIT</small><b>{money(token.max_total_cents, token.currency)}</b></div><div><small>PER PAYMENT</small><b>{money(token.max_payment_cents, token.currency)}</b></div><div><small>SPENT</small><b>{money(token.spent_cents, token.currency)}</b></div><div><small>EXPIRES</small><b>{dateLabel(token.expires_at)}</b></div></div><div className="spend-bar"><span style={{ width: `${Math.min(100, token.max_total_cents ? token.spent_cents / token.max_total_cents * 100 : 0)}%` }} /></div><div className="token-item-foot"><code>{token.id}</code>{token.status === 'active' && <button className="revoke-button" disabled={busyAction === `revoke-${token.id}`} onClick={() => void revokeToken(token)}>{busyAction === `revoke-${token.id}` ? 'Revoking...' : 'Revoke access'}</button>}</div></div>)}</div> : <div className="token-empty"><span>⌑</span><h3>No token records loaded.</h3><p>Enter your admin key and load the ledger to see issued limits and statuses.</p></div>}</section>
          </div>
        </section>}
      </main>
      <footer className="footer"><div className="footer-brand"><span className="brand-symbol">c</span> common<span>market</span></div><p>Good things find their way.</p><div>Independent by nature <span>·</span> Thoughtful by design</div></footer>
      {notice && <div className="toast" role="status"><span>✳</span>{notice}<button onClick={clearNotice} aria-label="Dismiss notification">×</button></div>}
    </div>
  )
}

function ProductCard({ product, shopName, index, onAdd }: { product: Product; shopName: string; index: number; onAdd: (product: Product) => void }) {
  return <article className="product-card"><div className={`product-art product-tone-${index % 6}`}><div className="art-noise" /><div className={`product-object object-${index % 6}`}><span>{product.name.slice(0, 1)}</span></div><span className="product-edition">CM / {String(index + 1).padStart(2, '0')}</span><button className="favorite-button" disabled={product.stock < 1} aria-label={`Ask Agent about ${product.name}`} onClick={() => onAdd(product)}>＋</button><span className="product-stock">{product.stock > 0 ? 'READY TO SHIP' : 'OUT OF STOCK'}</span></div><div className="product-details"><div className="product-shop-name">{shopName}</div><div className="product-name-row"><h3>{product.name}</h3><strong>{money(product.price_cents, product.currency)}</strong></div><div className="product-card-foot"><span>{product.stock > 0 ? `${product.stock} in stock` : 'Currently unavailable'}</span><button disabled={product.stock < 1} onClick={() => onAdd(product)}>Ask Agent <b>↗</b></button></div></div></article>
}

function ManagePage({ shops, products, adminKey, onAdminKeyChange, onRefresh, tell }: { shops: Shop[]; products: Product[]; adminKey: string; onAdminKeyChange: (value: string) => void; onRefresh: () => Promise<void>; tell: (message: string) => void }) {
  const [shopName, setShopName] = useState('')
  const [shopDescription, setShopDescription] = useState('')
  const [product, setProduct] = useState({ id: '', shop_id: '', name: '', description: '', price: '', currency: 'USD', stock: '1' })
  const [busy, setBusy] = useState(false)
  const editing = Boolean(product.id)

  async function createShop(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    try {
      await request<Shop>(`${commerce}/shops`, { ...jsonBody({ name: shopName.trim(), description: shopDescription.trim() }), headers: { 'Content-Type': 'application/json', 'X-Ecommerce-Admin-Key': adminKey } })
      setShopName('')
      setShopDescription('')
      await onRefresh()
      tell('Shop created.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Shop could not be created') }
    finally { setBusy(false) }
  }

  async function saveProduct(event: FormEvent) {
    event.preventDefault()
    if (!editing && !product.shop_id) { tell('Choose a shop for this product.'); return }
    setBusy(true)
    const body = { ...(editing ? {} : { shop_id: product.shop_id }), name: product.name.trim(), description: product.description.trim(), price_cents: Math.round(Number(product.price) * 100), currency: product.currency.trim().toUpperCase(), stock: Number(product.stock) }
    try {
      await request<Product>(editing ? `${commerce}/products/${product.id}` : `${commerce}/products`, { ...jsonBody(body), method: editing ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json', 'X-Ecommerce-Admin-Key': adminKey } })
      setProduct({ id: '', shop_id: '', name: '', description: '', price: '', currency: 'USD', stock: '1' })
      await onRefresh()
      tell(editing ? 'Product updated.' : 'Product added to the catalog.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Product could not be saved') }
    finally { setBusy(false) }
  }

  function editProduct(item: Product) {
    setProduct({ id: item.id, shop_id: item.shop_id, name: item.name, description: item.description, price: (item.price_cents / 100).toFixed(2), currency: item.currency, stock: String(item.stock) })
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  async function archiveProduct(item: Product) {
    if (!window.confirm(`Archive “${item.name}”? Existing order records will remain available.`)) return
    setBusy(true)
    try {
      await request<void>(`${commerce}/products/${item.id}`, { method: 'DELETE', headers: { 'X-Ecommerce-Admin-Key': adminKey } })
      if (product.id === item.id) setProduct({ id: '', shop_id: '', name: '', description: '', price: '', currency: 'USD', stock: '1' })
      await onRefresh()
      tell('Product archived.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Product could not be archived') }
    finally { setBusy(false) }
  }

  async function reactivateProduct(item: Product) {
    setBusy(true)
    try {
      await request<Product>(`${commerce}/products/${item.id}`, {
        method: 'PUT', headers: { 'Content-Type': 'application/json', 'X-Ecommerce-Admin-Key': adminKey },
        body: JSON.stringify({ name: item.name, description: item.description, price_cents: item.price_cents, currency: item.currency, stock: item.stock, active: true }),
      })
      await onRefresh()
      tell('Product is back on the shelf.')
    } catch (error) { tell(error instanceof Error ? error.message : 'Product could not be reactivated') }
    finally { setBusy(false) }
  }

  return <section className="workspace-page manage-page"><div className="workspace-intro manage-intro"><div><div className="eyebrow"><span /> SHOPKEEPER DESK</div><h1>Keep the good<br /><em>things coming.</em></h1><p>Add a new shop, keep prices and stock up to date, and retire products that have had their moment.</p></div><div className="manage-doodle">✣<span>MADE<br />HERE</span></div></div>
    <div className="manage-access"><div className="manage-access-copy"><span className="key-shield">⌑</span><div><span className="manage-access-kicker">SHOPKEEPER ACCESS</span><b>Catalog admin</b><small>Needed to create, edit, or archive shops and products.</small></div></div><label className="manage-access-field"><span>ADMIN KEY</span><input type="password" value={adminKey} onChange={(event) => onAdminKeyChange(event.target.value)} placeholder="Paste ECOMMERCE_ADMIN_KEY" autoComplete="off" /></label><div className="manage-access-status"><i className={adminKey.trim() ? 'key-status ready' : 'key-status'} />{adminKey.trim() ? 'Key entered for this tab' : 'Enter the key to manage the catalog'}</div></div>
    <div className="manage-forms"><form className="manage-card shop-create-form" onSubmit={createShop}><div className="section-kicker">01 / OPEN A SHOP</div><h2>Bring a new shop in.</h2><p>A short name and a little introduction get it started.</p><label>SHOP NAME<input required maxLength={120} value={shopName} onChange={(event) => setShopName(event.target.value)} placeholder="e.g. Small Hours Studio" /></label><label>ABOUT THIS SHOP<textarea maxLength={2000} rows={3} value={shopDescription} onChange={(event) => setShopDescription(event.target.value)} placeholder="What makes this shop worth a visit?" /></label><button className="button button-dark full-button" disabled={busy}>{busy ? 'Saving...' : <>Create shop <span>↗</span></>}</button></form>
      <form className="manage-card product-form" onSubmit={saveProduct}><div className="section-kicker">02 / {editing ? 'EDIT THE DETAILS' : 'ADD A FIND'}</div><h2>{editing ? 'A little update.' : 'Put something good on the shelf.'}</h2><p>{editing ? 'Changes apply to future orders. Past order snapshots stay as they were.' : 'Give the item a name, price, and a shop to call home.'}</p>{!editing && <label>SHOP<select required value={product.shop_id} onChange={(event) => setProduct({ ...product, shop_id: event.target.value })}><option value="">Choose a shop</option>{shops.map((shop) => <option key={shop.id} value={shop.id}>{shop.name}</option>)}</select></label>}<label>PRODUCT NAME<input required maxLength={160} value={product.name} onChange={(event) => setProduct({ ...product, name: event.target.value })} placeholder="e.g. Sunday Morning Mug" /></label><label>DESCRIPTION<textarea maxLength={4000} rows={3} value={product.description} onChange={(event) => setProduct({ ...product, description: event.target.value })} placeholder="A few details about the piece..." /></label><div className="form-pair"><label>PRICE<input required type="number" min="0.01" step="0.01" value={product.price} onChange={(event) => setProduct({ ...product, price: event.target.value })} /></label><label>CURRENCY<input required maxLength={3} minLength={3} value={product.currency} onChange={(event) => setProduct({ ...product, currency: event.target.value.toUpperCase() })} /></label></div><label>AVAILABLE STOCK<input required type="number" min="0" step="1" value={product.stock} onChange={(event) => setProduct({ ...product, stock: event.target.value })} /></label><div className="manage-form-actions"><button type="submit" className="button button-dark" disabled={busy}>{busy ? 'Saving...' : editing ? 'Save changes' : 'Add product'} <span>↗</span></button>{editing && <button type="button" className="button button-outline" onClick={() => setProduct({ id: '', shop_id: '', name: '', description: '', price: '', currency: 'USD', stock: '1' })}>Cancel edit</button>}</div></form>
    </div>
    <section className="managed-list"><div className="token-list-heading"><div><div className="section-kicker">SHOP CATALOG</div><h2>Products <span>{products.length}</span></h2></div><small className="manage-archive-hint">Archived products stay out of Discover and Agent search.</small></div>{products.length ? <div className="managed-table">{products.map((item) => <div className={item.active ? 'managed-row' : 'managed-row archived-row'} key={item.id}><div className="managed-thumb">{item.name.slice(0, 1)}</div><div className="managed-product-copy"><b>{item.name} {!item.active && <span className="archived-label">ARCHIVED</span>}</b><small>{shops.find((shop) => shop.id === item.shop_id)?.name ?? 'Shop'} · {item.stock} in stock</small></div><strong>{money(item.price_cents, item.currency)}</strong><button className="text-button" disabled={busy} onClick={() => editProduct(item)}>Edit</button>{item.active ? <button className="revoke-button" disabled={busy} onClick={() => void archiveProduct(item)}>Archive</button> : <button className="restore-button" disabled={busy} onClick={() => void reactivateProduct(item)}>Restore</button>}</div>)}</div> : <div className="token-empty"><span>✳</span><h3>No products in this shop yet.</h3><p>Create a shop, then add its first product.</p></div>}</section>
  </section>
}

function StatusPill({ status }: { status: string }) {
  return <span className={`status-pill status-${status}`}>{status.replaceAll('_', ' ')}</span>
}

export default App
