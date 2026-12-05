import { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@flowiq/ui';
import { apiFetchJson, getApiAuthToken } from '../services/apiClient';
import { buildApiUrl } from '../services/apiBase';
import { currency, dimensions, matchesProductSearch, ProductArtwork, ProductCampaign, productField, ProductKind, ProductLine, productPanel, ProductQuote, ProductSpec } from './productTypes';

const newKind = (number: number): ProductKind => ({ name: `Kind ${number}`, quantity: 1, artwork: '' });
const localError = (error: unknown) => error instanceof Error ? error.message : 'The request failed. Try again.';

export function TypeCProductCampaign({ campaignId, query, onSaved, onDirtyChange, onBusyChange }: {
  campaignId: string | null; query: string; onSaved: (id: string) => void; onDirtyChange: (dirty: boolean) => void; onBusyChange: (busy: boolean) => void;
}) {
  const [campaign, setCampaign] = useState<ProductCampaign | null>(null);
  const [name, setName] = useState('');
  const [reference, setReference] = useState('');
  const [deliveryDate, setDeliveryDate] = useState('');
  const [products, setProducts] = useState<ProductSpec[]>([]);
  const [selection, setSelection] = useState('');
  const [productSearch, setProductSearch] = useState('');
  const [lines, setLines] = useState<ProductLine[]>([]);
  const [artwork, setArtwork] = useState<ProductArtwork[]>([]);
  const artworkInput = useRef<HTMLInputElement>(null);
  const [manageArtworkOpen, setManageArtworkOpen] = useState(false);
  const [assignment, setAssignment] = useState<{ productId: string; kindIndex: number; side: 'artwork' | 'backArtwork' } | null>(null);
  const [artworkError, setArtworkError] = useState('');
  const [refreshingArtwork, setRefreshingArtwork] = useState(false);
  const [preview, setPreview] = useState<{ key: string; quote?: ProductQuote; error?: string }>();
  const [loading, setLoading] = useState(true);
  const [ready, setReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [pdf, setPDF] = useState<{ url: string; page: number } | null>(null);
  const [original, setOriginal] = useState('');
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  const readOnly = campaign?.status === 'submitted' || Boolean(campaign?.submissionStarted);
  const route = '/api/type-c/product-campaigns' + (campaignId ? '/' + encodeURIComponent(campaignId) : '');

  function apply(saved: ProductCampaign) {
    setCampaign(saved);
    setName(saved.name); setReference(saved.reference); setDeliveryDate(saved.deliveryDate);
    setLines(saved.lines);
    setOriginal(JSON.stringify([saved.name, saved.reference, saved.deliveryDate, saved.lines]));
  }

  useEffect(() => {
    const controller = new AbortController();
    const options = { signal: controller.signal };
    void Promise.all([
      apiFetchJson<{ products: ProductSpec[] }>('/api/type-c/products' + query, options),
      campaignId ? apiFetchJson<{ campaign: ProductCampaign }>(route + query, options) : Promise.resolve(null),
      campaignId ? apiFetchJson<{ files: ProductArtwork[] }>(route + '/artwork' + query, options) : Promise.resolve(null),
    ]).then(([catalogue, saved, files]) => {
      if (controller.signal.aborted) return;
      setProducts(catalogue.products);
      if (saved) apply(saved.campaign);
      else setOriginal(JSON.stringify(['', '', '', []]));
      if (files) setArtwork(files.files);
      setReady(true);
    }).catch(error => { if (!controller.signal.aborted) setError(localError(error)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [campaignId, query, route]);

  const dirty = ready && JSON.stringify([name, reference, deliveryDate, lines]) !== original;
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);

  useEffect(() => () => { if (pdf) URL.revokeObjectURL(pdf.url); }, [pdf]);

  const quoteBody = useMemo(() => JSON.stringify({ lines }), [lines]);
  const quoteKey = quoteBody + '|' + artwork.map(file => file.id).join(',');
  useEffect(() => {
    if (!ready || readOnly || !lines.length) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void apiFetchJson<ProductQuote>(route + '/quote' + query, { method: 'POST', body: quoteBody, signal: controller.signal })
        .then(quote => { if (!controller.signal.aborted) setPreview({ key: quoteKey, quote }); })
        .catch(error => { if (!controller.signal.aborted) setPreview({ key: quoteKey, error: localError(error) }); });
    }, 250);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [ready, readOnly, lines.length, route, query, quoteBody, quoteKey]);

  const current = preview?.key === quoteKey ? preview : undefined;
  const quote = readOnly ? campaign?.quote : current?.quote;
  const quoted = new Map(quote?.lines?.map(line => [line.id, line]));
  const productMap = new Map(products.map(product => [product.id, product]));
  const availableProducts = products.filter(product => !lines.some(line => line.productId === product.id));
  const matchingProducts = availableProducts.filter(product => matchesProductSearch(product, productSearch));
  const pages = artwork.flatMap(file => file.pages.map(page => ({
    key: `${file.id}:${page.number}`, file, page,
  }))).map((entry, index) => ({ ...entry, label: `Creative${index + 1} · ${entry.file.name} · page ${entry.page.number}` }));

  const assignedKind = assignment ? lines.find(line => line.productId === assignment.productId)?.kinds[assignment.kindIndex] : undefined;
  const assignablePages = assignment?.side === 'backArtwork' ? pages.filter(page => page.key !== assignedKind?.artwork) : pages;
  const artworkLabel = (key?: string) => pages.find(page => page.key === key)?.label ?? (key ? 'Assigned artwork unavailable' : 'Artwork not assigned');

  function patchLine(id: string, update: (line: ProductLine) => ProductLine) {
    setNotice('');
    setLines(current => current.map(line => line.productId === id ? update(line) : line));
  }

  async function save(submit = false) {
    if (busy || (submit && !quote?.fingerprint)) return;
    setBusy(true); setError(''); setNotice('');
    try {
      const { campaign: saved } = await apiFetchJson<{ campaign: ProductCampaign }>(route + query, {
        method: campaignId ? 'PUT' : 'POST',
        body: JSON.stringify({ name, reference, deliveryDate, lines, revision: campaign?.revision, submit, quoteFingerprint: submit ? quote?.fingerprint : undefined }),
      });
      if (!mounted.current) return;
      apply(saved);
      onDirtyChange(false);
      if (!campaignId) onSaved(saved.id);
      else setNotice(submit ? 'Submitted for ADS review.' : 'Campaign saved.');
    } catch (error) {
      if (!mounted.current) return;
      setError(localError(error));
      if (submit) {
        try {
          const { campaign: saved } = await apiFetchJson<{ campaign: ProductCampaign }>(route + query);
          if (saved.submissionStarted && mounted.current) { apply(saved); return; }
        } catch { /* Keep the original submission error visible. */ }
        // Invalidate the displayed quote until a fresh one can be reviewed.
        setPreview(undefined);
        try {
          const refreshed = await apiFetchJson<ProductQuote>(route + '/quote' + query, { method: 'POST', body: quoteBody });
          if (mounted.current) setPreview({ key: quoteKey, quote: refreshed });
        } catch (refreshError) {
          if (mounted.current) setPreview({ key: quoteKey, error: localError(refreshError) });
        }
      }
    }
    finally { if (mounted.current) setBusy(false); }
  }

  async function refreshArtwork() {
    if (!campaignId) return;
    setRefreshingArtwork(true); setArtworkError('');
    try {
      const result = await apiFetchJson<{ files: ProductArtwork[] }>(route + '/artwork' + query);
      if (mounted.current) setArtwork(result.files);
    } catch (error) {
      if (mounted.current) setArtworkError(localError(error));
    } finally {
      if (mounted.current) setRefreshingArtwork(false);
    }
  }

  function openArtworkLibrary() {
    setManageArtworkOpen(true);
    void refreshArtwork();
  }

  function openArtworkAssignment(productId: string, kindIndex: number, side: 'artwork' | 'backArtwork' = 'artwork') {
    setAssignment({ productId, kindIndex, side });
    void refreshArtwork();
  }

  function assignArtwork(key: string) {
    if (!assignment || readOnly || busy) return;
    patchLine(assignment.productId, line => ({
      ...line, kinds: line.kinds.map((kind, index) => index === assignment.kindIndex ? { ...kind, [assignment.side]: key } : kind),
    }));
    setAssignment(null);
  }

  async function upload(files: File[]) {
    if (!campaignId || !files.length || readOnly) return;
    setManageArtworkOpen(true); setBusy(true); setArtworkError(''); setNotice('');
    const errors: string[] = [];
    let uploaded = 0;
    try {
      for (const file of files) {
        try {
          const data = new FormData();
          data.append('file', file);
          const result = await apiFetchJson<{ file: ProductArtwork }>(route + '/artwork' + query, { method: 'POST', body: data });
          setArtwork(current => current.some(entry => entry.id === result.file.id) ? current : [...current, result.file]);
          uploaded++;
        } catch (error) { errors.push(file.name + ': ' + localError(error)); }
      }
      if (uploaded) await refreshArtwork();
      if (!mounted.current) return;
      if (errors.length) setArtworkError(errors.join(' · '));
      if (uploaded) setNotice(`${uploaded} PDF${uploaded === 1 ? '' : 's'} available in Manage Artwork.`);
    } finally { if (mounted.current) setBusy(false); }
  }

  async function openPage(file: ProductArtwork, page: number) {
    setArtworkError('');
    try {
      const token = getApiAuthToken();
      const response = await fetch(buildApiUrl(route + '/artwork/' + encodeURIComponent(file.id) + query), {
        headers: token ? { Authorization: 'Bearer ' + token } : {},
      });
      if (!response.ok) throw new Error('Could not open the artwork PDF.');
      const blob = await response.blob();
      if (mounted.current) setPDF({ url: URL.createObjectURL(blob), page });
    } catch (error) { if (mounted.current) setArtworkError(localError(error)); }
  }

  if (loading) return <p role="status">Loading product campaign…</p>;
  if (!ready) return <p role="alert">{error}</p>;

  return <div className="grid gap-4">
    {error && <p role="alert" className="text-rose-300">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    <section className={productPanel + ' flex flex-wrap items-center gap-3'} aria-label="Campaign artwork">
      <input ref={artworkInput} hidden type="file" accept=".pdf,application/pdf" multiple onChange={event => {
        const files = Array.from(event.target.files ?? []); event.target.value = ''; void upload(files);
      }} />
      {!readOnly && <Button type="button" disabled={!campaignId || busy || refreshingArtwork} onClick={() => artworkInput.current?.click()}>Upload Artwork</Button>}
      <Button type="button" variant="outline" disabled={!campaignId || busy || refreshingArtwork} onClick={openArtworkLibrary}>Manage Artwork ({pages.length})</Button>
      {!campaignId && <p className="text-sm">Save the campaign first to upload artwork.</p>}
    </section>
    <form className={productPanel + ' grid gap-4'} onSubmit={event => { event.preventDefault(); void save(); }}>
      <fieldset disabled={busy || readOnly} className="grid gap-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <label>Campaign name<input className={productField} required maxLength={200} value={name} onChange={event => setName(event.target.value)} /></label>
          <label>Reference or PO<input className={productField} maxLength={200} value={reference} onChange={event => setReference(event.target.value)} /></label>
          <label>Required delivery date<input className={productField} type="date" value={deliveryDate} onChange={event => setDeliveryDate(event.target.value)} /></label>
        </div>
        {!readOnly && <div className="grid gap-2">
          <label>Search products
            <input className={productField} type="search" value={productSearch} placeholder="Name, SKU, stock, size or SS/DS"
              onChange={event => { setProductSearch(event.target.value); setSelection(''); }}
              onKeyDown={event => { if (event.key === 'Enter') event.preventDefault(); }} />
          </label>
          <div className="flex flex-wrap items-end gap-2">
            <label className="min-w-0 flex-1">Product catalogue
              <select className={productField} value={selection} onChange={event => setSelection(event.target.value)}>
                <option value="">{!products.length ? 'No products configured' : !availableProducts.length ? 'All products added' : !matchingProducts.length ? 'No matching products' : 'Select a product'}</option>
                {matchingProducts.map(product => <option key={product.id} value={product.id}>{product.name} · {dimensions(product)}</option>)}
              </select>
            </label>
            <Button type="button" variant="outline" disabled={!selection} onClick={() => {
              setLines(current => [...current, { productId: selection, multipleKinds: false, kinds: [newKind(1)] }]);
              setSelection(''); setProductSearch('');
            }}>Add Product</Button>
          </div>
          {productSearch.trim() && <p className="text-sm text-slate-400" role="status">
            {matchingProducts.length} {matchingProducts.length === 1 ? 'product matches' : 'products match'} your search.
          </p>}
        </div>}
        {lines.map(line => {
          const product = readOnly ? quoted.get(line.productId) : productMap.get(line.productId);
          const priced = quoted.get(line.productId);
          const kinds = line.multipleKinds ? line.kinds : line.kinds.slice(0, 1);
          return <article key={line.productId} className="grid gap-3 rounded-lg border border-slate-700 p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div><h3 className="font-semibold">{product?.name ?? 'Catalogue product'}</h3>{product && <p className="text-sm text-slate-400">{dimensions(product)}{product.stock ? ' · ' + product.stock : ''}</p>}</div>
              {!readOnly && <Button type="button" variant="outline" onClick={() => setLines(current => current.filter(item => item.productId !== line.productId))}>Remove product</Button>}
            </div>
            {!product?.service && <label className="flex items-center gap-2"><input type="checkbox" checked={line.multipleKinds} onChange={event => patchLine(line.productId, item => ({ ...item, multipleKinds: event.target.checked }))} />Use multiple Kinds</label>}
            {kinds.map((kind, index) => <div key={index} className="grid gap-2 border-t border-slate-700 pt-2">
              <div className="grid items-end gap-2 md:grid-cols-3">
                {line.multipleKinds && <label>Kind {index + 1} name<input className={productField} required maxLength={200} value={kind.name} onChange={event => patchLine(line.productId, item => ({
                  ...item, kinds: item.kinds.map((row, i) => i === index ? { ...row, name: event.target.value } : row),
                }))} /></label>}
                <label>Quantity<input className={productField} type="number" required min="1" max="1000000" value={kind.quantity || ''} onChange={event => patchLine(line.productId, item => ({
                  ...item, kinds: item.kinds.map((row, i) => i === index ? { ...row, quantity: Number(event.target.value) } : row),
                }))} /></label>
              </div>
              {!product?.service && <div className="grid gap-2 sm:grid-cols-2">
                <div className="grid gap-1">
                  {product?.sides === 'DS' && <strong className="text-sm">Front</strong>}
                  <span className="break-all text-sm">{artworkLabel(kind.artwork)}</span>
                  {!readOnly && <div><Button type="button" variant="outline" disabled={!campaignId}
                    onClick={() => openArtworkAssignment(line.productId, index)}>{product?.sides === 'DS' ? 'Assign front artwork' : 'Assign Artwork'}</Button></div>}
                </div>
                {product?.sides === 'DS' && <div className="grid gap-1">
                  <strong className="text-sm">Back</strong>
                  <span className="break-all text-sm">{kind.sameArtworkBothSides ? 'Same artwork as front' : artworkLabel(kind.backArtwork)}</span>
                  {!readOnly && <>
                    <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={Boolean(kind.sameArtworkBothSides)}
                      onChange={event => patchLine(line.productId, item => ({ ...item, kinds: item.kinds.map((row, i) =>
                        i === index ? { ...row, sameArtworkBothSides: event.target.checked } : row) }))}
                    />Use front artwork on both sides</label>
                    {!kind.sameArtworkBothSides && <div><Button type="button" variant="outline" disabled={!campaignId}
                      onClick={() => openArtworkAssignment(line.productId, index, 'backArtwork')}>Assign back artwork</Button></div>}
                  </>}
                </div>}
              </div>}
              {priced?.artworkWarnings?.[index]?.map(warning => <p className="text-sm text-amber-200" key={warning}>{warning}</p>)}
              {line.multipleKinds && index > 0 && !readOnly && <div><Button type="button" size="sm" variant="outline" onClick={() => patchLine(line.productId, item => ({ ...item, kinds: item.kinds.filter((_, i) => index !== i) }))}>Remove Kind</Button></div>}
            </div>)}
            <div className="flex flex-wrap justify-between gap-2">
              {line.multipleKinds && !readOnly && <Button type="button" variant="outline" disabled={line.kinds.length >= 100} onClick={() => patchLine(line.productId, item => {
                let number = item.kinds.length + 1;
                while (item.kinds.some(kind => kind.name === `Kind ${number}`)) number++;
                return { ...item, kinds: [...item.kinds, newKind(number)] };
              })}>Add Kind</Button>}
              <strong>{priced?.cents != null ? currency.format(priced.cents / 100) : priced?.issue || 'Price pending'}</strong>
            </div>
          </article>;
        })}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div aria-live="polite">
            {current?.error ? <p role="alert">{current.error}</p> : quote ? <strong>{quote.lines?.some(line => line.cents === null) ? 'Priced subtotal' : 'Total'} · {currency.format(quote.totalCents / 100)} ex GST</strong> : lines.length ? 'Calculating…' : null}
          </div>
          {!readOnly && <div className="flex flex-wrap gap-2">
            <Button type="submit" variant="secondary">Save campaign</Button>
            <Button type="button" className="fusion-primary" disabled={!campaignId || !quote?.submissionReady || !quote.fingerprint || !deliveryDate || !name.trim()} onClick={() => void save(true)}>Submit for ADS review</Button>
          </div>}
        </div>
      </fieldset>
      {campaign?.status === 'submitted' ? <p role="status">Submitted for ADS review. PrintIQ quote: {campaign.quoteNo || 'Previously submitted'}{campaign.jobNos?.length ? ` · Jobs: ${campaign.jobNos.join(', ')}` : ''}</p> : campaign?.submissionStarted && <Button type="button" disabled={busy} onClick={() => void save(true)}>Resume PrintIQ submission</Button>}
    </form>
    <Dialog open={manageArtworkOpen} onOpenChange={open => { setManageArtworkOpen(open); if (!open) setPDF(null); }}>
      <DialogContent className="max-h-[85vh] overflow-y-auto" style={{ width: 'min(calc(100vw - 2rem), 52rem)' }}>
        <DialogHeader>
          <DialogTitle>Manage Artwork</DialogTitle>
          <DialogDescription>{artwork.length} PDFs · {pages.length} artwork pages</DialogDescription>
        </DialogHeader>
        <div className="flex flex-wrap gap-2">
          {!readOnly && <Button type="button" disabled={busy || refreshingArtwork} onClick={() => artworkInput.current?.click()}>Upload Artwork</Button>}
          <Button type="button" variant="outline" disabled={busy || refreshingArtwork} onClick={() => void refreshArtwork()}>Refresh library</Button>
        </div>
        {artworkError && <p role="alert">{artworkError}</p>}
        {(busy || refreshingArtwork) && <p role="status">{busy ? 'Uploading artwork…' : 'Loading artwork…'}</p>}
        {!pages.length && !busy && !refreshingArtwork && <p>No artwork pages saved for this campaign yet.</p>}
        <ul className="grid gap-2">
          {pages.map(({ key, file, page, label }) => <li key={key} className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-700 py-2">
            <span className="break-all">{label}<span className="block text-sm text-slate-400">{page.trimConfirmed ? `Trim ${page.width.toFixed(2)} × ${page.height.toFixed(2)} mm` : 'Explicit TrimBox unconfirmed'}</span></span>
            <Button type="button" variant="outline" onClick={() => void openPage(file, page.number)}>View page</Button>
          </li>)}
        </ul>
        {pdf && <div className="grid gap-2">
          <div><Button type="button" variant="outline" onClick={() => setPDF(null)}>Close preview</Button></div>
          <iframe title="Artwork PDF page" className="h-96 w-full rounded-md border border-slate-700" src={pdf.url + '#page=' + pdf.page} />
        </div>}
      </DialogContent>
    </Dialog>
    <Dialog open={Boolean(assignment)} onOpenChange={open => { if (!open) setAssignment(null); }}>
      <DialogContent className="max-h-[85vh] overflow-y-auto" style={{ width: 'min(calc(100vw - 2rem), 42rem)' }}>
        <DialogHeader><DialogTitle>{assignment?.side === 'backArtwork' ? 'Assign back artwork' : 'Assign Artwork'}</DialogTitle><DialogDescription>Choose a PDF page from this campaign’s library.</DialogDescription></DialogHeader>
        {artworkError && <p role="alert">{artworkError}</p>}
        {refreshingArtwork && <p role="status">Loading artwork…</p>}
        {!assignablePages.length && !refreshingArtwork && <p>{pages.length ? 'Upload another page or use the front artwork on both sides.' : 'No artwork pages are available. Upload a PDF first.'}</p>}
        <div className="grid gap-2">
          {assignablePages.map(({ key, label }) => <Button key={key} type="button" variant="outline" className="h-auto justify-start whitespace-normal break-all text-left"
            onClick={() => assignArtwork(key)}>{label}</Button>)}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" onClick={() => assignArtwork('')}>Clear assignment</Button>
          <Button type="button" variant="outline" disabled={refreshingArtwork} onClick={() => { setAssignment(null); openArtworkLibrary(); }}>Manage Artwork</Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>;
}
