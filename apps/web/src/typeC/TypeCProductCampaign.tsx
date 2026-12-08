import { useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2, Image, Pencil, Plus, Save, Send, Trash2, Upload } from 'lucide-react';
import { Button, Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@flowiq/ui';
import { apiFetchJson, getApiAuthToken } from '../services/apiClient';
import { buildApiUrl } from '../services/apiBase';
import { currency, dimensions, ProductArtwork, ProductCampaign, ProductLine, productPanel, ProductQuote, ProductSpec } from './productTypes';
import { TypeCProductDialog } from './TypeCProductDialog';

const localError = (error: unknown) => error instanceof Error ? error.message : 'The request failed. Try again.';

export function TypeCProductCampaign({ campaignId, query, onSaved, onDirtyChange, onBusyChange }: {
  campaignId: string | null; query: string; onSaved: (id: string) => void; onDirtyChange: (dirty: boolean) => void; onBusyChange: (busy: boolean) => void;
}) {
  const [campaign, setCampaign] = useState<ProductCampaign | null>(null);
  const [name, setName] = useState('');
  const [reference, setReference] = useState('');
  const [deliveryDate, setDeliveryDate] = useState('');
  const [products, setProducts] = useState<ProductSpec[]>([]);
  const [productDraft, setProductDraft] = useState<ProductLine | null>(null);
  const [editingProductId, setEditingProductId] = useState<string | null>(null);
  const [lines, setLines] = useState<ProductLine[]>([]);
  const [artwork, setArtwork] = useState<ProductArtwork[]>([]);
  const artworkInput = useRef<HTMLInputElement>(null);
  const [manageArtworkOpen, setManageArtworkOpen] = useState(false);
  const [artworkError, setArtworkError] = useState('');
  const [refreshingArtwork, setRefreshingArtwork] = useState(false);
  const [preview, setPreview] = useState<{ key: string; quote?: ProductQuote; error?: string }>();
  const [loading, setLoading] = useState(true);
  const [ready, setReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [pdf, setPDF] = useState<{ key: string; url: string; page: number } | null>(null);
  const artworkRequest = useRef<AbortController | null>(null);
  const [original, setOriginal] = useState('');
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      artworkRequest.current?.abort();
    };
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
  const pages = artwork.flatMap(file => file.pages.map(page => ({
    key: `${file.id}:${page.number}`, file, page,
    label: `${file.name} · page ${page.number}`,
  })));

  const artworkLabel = (key?: string) => pages.find(page => page.key === key)?.label ?? (key ? 'Assigned artwork unavailable' : 'Artwork not assigned');

  function openProduct(line?: ProductLine) {
    setEditingProductId(line?.productId ?? null);
    setProductDraft(line ? { ...line, kinds: line.kinds.map(kind => ({ ...kind })) } : { productId: '', multipleKinds: false, kinds: [{ name: 'Kind 1', quantity: 1, artwork: '' }] });
    void refreshArtwork();
  }

  function applyProduct() {
    if (!productDraft || readOnly || busy) return;
    setLines(current => editingProductId ? current.map(line => line.productId === editingProductId ? productDraft : line) : [...current, productDraft]);
    setProductDraft(null); setNotice('');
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

  function closePreview() {
    artworkRequest.current?.abort();
    setPDF(null);
  }

  async function openPage(key: string, file: ProductArtwork, page: number) {
    closePreview();
    const request = new AbortController();
    artworkRequest.current = request;
    setArtworkError('');
    try {
      const token = getApiAuthToken();
      const response = await fetch(buildApiUrl(route + '/artwork/' + encodeURIComponent(file.id) + query), {
        signal: request.signal,
        headers: token ? { Authorization: 'Bearer ' + token } : {},
      });
      if (!response.ok) throw new Error('Could not open the artwork PDF.');
      const blob = await response.blob();
      if (!request.signal.aborted) setPDF({ key, url: URL.createObjectURL(blob), page });
    } catch (error) {
      if (!request.signal.aborted) setArtworkError(localError(error));
    }
  }

  if (loading) return <p role="status">Loading product campaign…</p>;
  if (!ready) return <p role="alert">{error}</p>;

  return <div className="flex flex-1 flex-col gap-4">
    {error && <div role="alert" className="rounded-md border border-rose-400/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{error}</div>}
    {notice && <div role="status" className="rounded-md border border-emerald-400/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200">{notice}</div>}
    <input ref={artworkInput} hidden type="file" accept=".pdf,application/pdf" multiple onChange={event => {
      const files = Array.from(event.target.files ?? []); event.target.value = ''; void upload(files);
    }} />
    <form className="flex flex-1 flex-col gap-4" onSubmit={event => { event.preventDefault(); void save(); }}>
      <section className={productPanel + ' grid gap-4'}>
        <div className="grid items-center gap-4 md:grid-cols-2 xl:grid-cols-[minmax(0,1fr)_minmax(0,300px)_auto]">
          <label className="flex h-11 min-w-0 overflow-hidden rounded-lg border border-white/10 bg-slate-900/90 md:col-span-2 xl:col-span-3"><span className="inline-flex shrink-0 items-center whitespace-nowrap border-r border-white/10 px-3 text-xs font-semibold tracking-wide text-slate-300">Campaign Name</span><input className="min-w-0 flex-1 border-0 bg-slate-800/50 px-3 text-sm" required maxLength={200} placeholder="Campaign name" disabled={busy || readOnly} value={name} onChange={event => setName(event.target.value)} /></label>
          <label className="flex h-11 min-w-0 overflow-hidden rounded-lg border border-white/10 bg-slate-900/90"><span className="inline-flex shrink-0 items-center whitespace-nowrap border-r border-white/10 px-3 text-xs font-semibold tracking-wide text-slate-300">Reference or PO</span><input className="min-w-0 flex-1 border-0 bg-slate-800/50 px-3 text-sm" maxLength={200} placeholder="PO Number" disabled={busy || readOnly} value={reference} onChange={event => setReference(event.target.value)} /></label>
          <label className="flex h-11 min-w-0 overflow-hidden rounded-lg border border-white/10 bg-slate-900/90"><span className="inline-flex shrink-0 items-center whitespace-nowrap border-r border-white/10 px-3 text-xs font-semibold tracking-wide text-slate-300">Delivery Date</span><input className="min-w-0 flex-1 border-0 bg-transparent px-3 text-sm" type="date" disabled={busy || readOnly} value={deliveryDate} onChange={event => setDeliveryDate(event.target.value)} /></label>

        <div className="flex flex-wrap justify-end gap-3 md:col-span-2 xl:col-span-1">
          <div className="flex flex-wrap gap-2">
            {!readOnly && <Button type="button" variant="outline" disabled={!campaignId || busy || refreshingArtwork} onClick={() => artworkInput.current?.click()}><Upload className="h-4 w-4" />Upload artwork</Button>}
            <Button type="button" variant="outline" disabled={!campaignId || busy || refreshingArtwork} onClick={openArtworkLibrary}><Image className="h-4 w-4" />Manage artwork ({pages.length})</Button>
            {!readOnly && <Button type="button" variant="secondary" className="border border-violet-300/40 bg-violet-600 font-semibold text-white hover:bg-violet-500" disabled={busy || !availableProducts.length} onClick={() => openProduct()}><Plus className="h-4 w-4" />Add product</Button>}
          </div>
        </div>
        </div>
      </section>
      {lines.length > 0 && <section className={productPanel} aria-label="Campaign products">
        <div className="overflow-x-auto rounded-md border border-slate-700">
          <table className="dense-table w-full min-w-[840px] table-fixed border-collapse text-sm">
            <colgroup><col className="w-[28%]" /><col className="w-[10%]" /><col /><col className="w-[13%]" />{!readOnly && <col className="w-[100px]" />}</colgroup>
            <thead className="bg-slate-950 text-[11px] font-bold uppercase tracking-[0.12em] text-slate-300"><tr>{['Product', 'Quantity', 'Artwork', 'Price (ex GST)', ...(!readOnly ? ['Action'] : [])].map(label => <th key={label} scope="col" className="border-b border-slate-700 px-4 py-3 text-left">{label}</th>)}</tr></thead>
            <tbody>{lines.map(line => {
              const product = readOnly ? quoted.get(line.productId) : productMap.get(line.productId);
              const priced = quoted.get(line.productId);
              const kinds = line.multipleKinds ? line.kinds : line.kinds.slice(0, 1);
              const warnings = priced?.artworkWarnings?.flatMap((warnings, index) => (warnings || []).map(warning => `${line.multipleKinds ? kinds[index]?.name + ': ' : ''}${warning}`)) || [];
              return <tr key={line.productId} className="border-t border-slate-700 bg-slate-900 align-top even:bg-slate-800/50">
                <td className="px-4 py-3"><strong className="block break-words font-semibold">{product?.name ?? 'Catalogue product'}</strong>{product && <span className="mt-1 block text-xs text-slate-400">{dimensions(product)}</span>}</td>
                <td className="px-4 py-3"><strong className="font-semibold">{kinds.reduce((total, kind) => total + kind.quantity, 0)}</strong>{line.multipleKinds && <span className="mt-1 block text-xs text-slate-400">{kinds.length} kinds</span>}</td>
                <td className="px-4 py-3">
                  {product?.service ? <span className="text-slate-400">Not required</span> : <div className="grid gap-2">{kinds.map((kind, index) => <div key={index} className="min-w-0">
                    {line.multipleKinds && <span className="mb-0.5 block text-xs font-semibold">{kind.name} · Qty {kind.quantity}</span>}
                    <span className="block truncate" title={artworkLabel(kind.artwork)}>{product?.sides === 'DS' ? 'Front: ' : ''}{artworkLabel(kind.artwork)}</span>
                    {product?.sides === 'DS' && <span className="mt-0.5 block truncate text-slate-400" title={kind.sameArtworkBothSides ? 'Same artwork as front' : artworkLabel(kind.backArtwork)}>Back: {kind.sameArtworkBothSides ? 'Same artwork as front' : artworkLabel(kind.backArtwork)}</span>}
                  </div>)}</div>}
                  {warnings.length > 0 && <details className="mt-2 text-xs text-amber-200"><summary className="cursor-pointer">Artwork checks ({warnings.length})</summary><ul className="mt-1 grid gap-1">{warnings.map((warning, index) => <li key={index}>{warning}</li>)}</ul></details>}
                </td>
                <td className="px-4 py-3">{priced?.cents != null ? <strong className="font-semibold">{currency.format(priced.cents / 100)}</strong> : <span className="text-slate-400" title={priced?.issue}>Pending</span>}</td>
                {!readOnly && <td className="px-2 py-2"><div className="flex gap-1"><Button type="button" size="sm" variant="ghost" disabled={busy} aria-label={`Edit ${product?.name || 'product'}`} title="Edit product" onClick={() => openProduct(line)}><Pencil className="h-4 w-4" /></Button><Button type="button" size="sm" variant="ghost" disabled={busy} aria-label={`Remove ${product?.name || 'product'}`} title="Remove product" onClick={() => { setLines(current => current.filter(item => item.productId !== line.productId)); setNotice(''); }}><Trash2 className="h-4 w-4" /></Button></div></td>}
              </tr>;
            })}
            </tbody>
          </table>
        </div>
      </section>}
        <div className="mt-auto flex flex-wrap items-center justify-end gap-4 pt-4">
          <div aria-live="polite" className="mr-auto text-sm">{current?.error ? <p role="alert" className="text-rose-300">{current.error}</p> : quote?.lines.some(line => line.cents != null) ? <strong>{quote.lines.some(line => line.cents === null) ? 'Priced subtotal' : 'Total'} · {currency.format(quote.totalCents / 100)} ex GST</strong> : null}</div>
          {!readOnly && <div className="flex flex-wrap gap-2"><Button type="submit" variant="outline" disabled={busy}><Save className="h-4 w-4" />Save campaign</Button><Button type="button" className="fusion-primary" disabled={busy || !campaignId || !quote?.submissionReady || !quote.fingerprint || !deliveryDate || !name.trim()} onClick={() => void save(true)}><Send className="h-4 w-4" />Submit for ADS review</Button></div>}
          {campaign?.submissionStarted && campaign.status !== 'submitted' && <Button type="button" disabled={busy} onClick={() => void save(true)}>Resume PrintIQ submission</Button>}
        </div>
      {campaign?.status === 'submitted' && <section role="status" className="flex flex-wrap items-center gap-3 rounded-md border border-emerald-400/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200"><CheckCircle2 className="h-5 w-5 shrink-0" /><strong>Submitted for ADS review</strong>{campaign.quoteNo && <span>Quote: {campaign.quoteNo}</span>}{campaign.jobNos?.length > 0 && <span>Jobs: {campaign.jobNos.join(', ')}</span>}</section>}
    </form>
    <TypeCProductDialog line={productDraft} products={products.filter(product => product.id === editingProductId || availableProducts.some(available => available.id === product.id))} pages={pages} editing={Boolean(editingProductId)} campaignSaved={Boolean(campaignId)} onChange={setProductDraft} onClose={() => setProductDraft(null)} onSave={applyProduct} />
    <Dialog open={manageArtworkOpen} onOpenChange={open => { setManageArtworkOpen(open); if (!open) closePreview(); }}>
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
          {pages.map(({ key, file, page, label }) => {
            const preview = pdf?.key === key ? pdf : null;
            return <li key={key} className="grid min-w-0 gap-2 border-t border-slate-700 py-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="break-all">{label}<span className="block text-sm text-slate-400">{page.trimConfirmed ? `Trim ${page.width.toFixed(2)} × ${page.height.toFixed(2)} mm` : 'Explicit TrimBox unconfirmed'}</span></span>
                <Button type="button" variant="outline" aria-expanded={Boolean(preview)} onClick={() => preview ? closePreview() : void openPage(key, file, page.number)}>{preview ? 'Close preview' : 'View page'}</Button>
              </div>
              {preview && <iframe title={`Artwork PDF preview for ${label}`} className="h-96 w-full rounded-md border border-slate-700" src={preview.url + '#page=' + preview.page} />}
            </li>;
          })}
        </ul>
      </DialogContent>
    </Dialog>

  </div>;
}
