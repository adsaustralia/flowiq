import { useEffect, useState } from 'react';
import { Pencil, Plus, Save } from 'lucide-react';
import { Button, Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@flowiq/ui';
import { apiFetchJson } from '../services/apiClient';
import { CatalogueProduct, currency, productField, productPanel, ProductPricing } from './productTypes';

const bands = ['1', '2–9', '10–49', '50–99', '100–249', '250–499', '500+'];
const blankProduct = (): CatalogueProduct => ({ id: '', name: '', sku: '', stock: '', width: 0, height: 0, sides: 'SS', service: false, pricing: null });
const blankPricing = (): ProductPricing => ({
  method: 'item', rateCents: 0, minimumQuantity: 1, unitTiers: Array(7).fill(null),
  discountBps: Array(7).fill(0), fixed: [],
});

export function TypeCProductCatalogue({ query }: { query: string }) {
  const [products, setProducts] = useState<CatalogueProduct[]>([]);
  const [draft, setDraft] = useState(blankProduct);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [dialogOpen, setDialogOpen] = useState(false);
  const [dialogError, setDialogError] = useState('');
  const [testQuantity, setTestQuantity] = useState('13');
  const [testResult, setTestResult] = useState<{ key: string; message: string }>();
  const testKey = JSON.stringify([draft, testQuantity]);
  const endpoint = '/api/type-c/catalogue' + query;
  const pricing = draft.pricing;

  useEffect(() => {
    const controller = new AbortController();
    setBusy(true); setDialogOpen(false); setError(''); setNotice('');
    void apiFetchJson<{ products: CatalogueProduct[] }>(endpoint, { signal: controller.signal })
      .then(({ products }) => setProducts(products))
      .catch(error => { if (!controller.signal.aborted) setError(error.message); })
      .finally(() => { if (!controller.signal.aborted) setBusy(false); });
    return () => controller.abort();
  }, [endpoint]);

  async function update(method: 'POST' | 'PUT') {
    setBusy(true); setError(''); setDialogError(''); setNotice('');
    try {
      const result = await apiFetchJson<{ products: CatalogueProduct[] }>(endpoint, {
        method, body: method === 'PUT' ? JSON.stringify(draft) : undefined,
      });
      setProducts(result.products);
      if (method === 'PUT') setDialogOpen(false);
      setNotice(method === 'POST' ? 'FUSION catalogue loaded. Existing matching products were preserved.' : 'Product saved.');
    } catch (error) {
      (method === 'PUT' ? setDialogError : setError)(error instanceof Error ? error.message : 'Could not save catalogue');
    }
    finally { setBusy(false); }
  }

  async function testPricing() {
    setBusy(true);
    try {
      const result = await apiFetchJson<{ cents: number }>('/api/type-c/catalogue/test-price' + query, {
        method: 'POST', body: JSON.stringify({ product: draft, quantity: Number(testQuantity) }),
      });
      setTestResult({ key: testKey, message: currency.format(result.cents / 100) + ' ex GST' });
    } catch (error) {
      setTestResult({ key: testKey, message: error instanceof Error ? error.message : 'Could not calculate test price' });
    } finally { setBusy(false); }
  }

  function patchPrices(patch: Partial<ProductPricing>) {
    setDraft(current => ({ ...current, pricing: { ...(current.pricing ?? blankPricing()), ...patch } }));
  }

  function openProduct(product: CatalogueProduct) {
    setDraft(product); setDialogError(''); setTestResult(undefined); setTestQuantity('13'); setDialogOpen(true);
  }

  return <section className={productPanel + ' grid gap-4'}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="text-xl font-semibold">Product Catalogue</h2>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" disabled={busy} onClick={() => void update('POST')}>Load 55 FUSION products</Button>
        <Button type="button" variant="secondary" disabled={busy} onClick={() => openProduct(blankProduct())}><Plus className="h-4 w-4" />Add product</Button>
      </div>
    </div>
    {error && <p role="alert" className="text-rose-300">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    <div className="overflow-hidden rounded-md border border-slate-700 bg-slate-900 shadow-[0_10px_24px_rgba(2,6,23,0.22)]">
      <div className="border-b border-slate-700 px-4 py-3 text-sm font-semibold">Products ({products.length})</div>
      <div className="max-h-[65vh] overflow-auto">
        <table className="dense-table w-full min-w-[640px] border-collapse text-left text-sm">
          <thead className="sticky top-0 bg-slate-950 text-[11px] font-bold uppercase tracking-[0.15em] text-slate-300"><tr>{['Product name', 'Size (mm)', 'SS/DS', 'Pricing', 'Action'].map(heading => <th key={heading} scope="col" className="border border-slate-700 px-4 py-2">{heading}</th>)}</tr></thead>
          <tbody>{products.map(product => <tr key={product.id} className="border-t border-slate-700 bg-slate-900 even:bg-slate-800/50">
            <td className="px-4 py-3 font-medium">{product.name}</td>
            <td className="whitespace-nowrap px-4 py-3">{product.service ? 'Service' : `${product.width} × ${product.height}`}</td><td className="px-4 py-3">{product.service ? '—' : product.sides}</td>
            <td className="whitespace-nowrap px-4 py-3">{product.pricing ? ({ item: 'Per item', percentage: 'Percentage basis', area: 'Per square metre' }[product.pricing.method]) : 'Rate needed'}</td>
            <td className="w-20 px-4 py-2"><Button type="button" variant="ghost" size="sm" disabled={busy} aria-label={`Edit ${product.name}`} title={`Edit ${product.name}`} onClick={() => openProduct(product)}><Pencil className="h-4 w-4" /></Button></td>
          </tr>)}
          {!products.length && <tr><td colSpan={5} className="px-4 py-10 text-center text-slate-400">{busy ? 'Loading products…' : 'No products yet. Add a product to get started.'}</td></tr>}
          </tbody>
        </table>
      </div>
    </div>
    <Dialog open={dialogOpen} onOpenChange={open => { if (!busy) setDialogOpen(open); }}>
      <DialogContent className="max-h-[85vh] overflow-y-auto" style={{ width: 'min(calc(100vw - 2rem), 56rem)' }}>
        <DialogHeader><DialogTitle>{draft.id ? 'Edit product' : 'Add product'}</DialogTitle><DialogDescription>Enter the product details and pricing.</DialogDescription></DialogHeader>
        {dialogError && <p role="alert" className="text-rose-300">{dialogError}</p>}
    <form className="grid gap-4" onSubmit={event => { event.preventDefault(); void update('PUT'); }}>
      <fieldset disabled={busy} className="grid gap-4">
        <label>Product name<input className={productField} required maxLength={240} value={draft.name} onChange={event => setDraft({ ...draft, name: event.target.value })} /></label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={draft.service} onChange={event => setDraft({
          ...draft, service: event.target.checked, width: 0, height: 0,
          pricing: event.target.checked && pricing?.method === 'area' ? null : pricing,
        })} />Service (no artwork dimensions)</label>
        <div className="grid gap-3 sm:grid-cols-3">
          {!draft.service && <>
            <label>Width (mm)<input className={productField} type="number" min=".01" max="100000" step="any" required value={draft.width || ''} onChange={event => setDraft({ ...draft, width: Number(event.target.value) })} /></label>
            <label>Height (mm)<input className={productField} type="number" min=".01" max="100000" step="any" required value={draft.height || ''} onChange={event => setDraft({ ...draft, height: Number(event.target.value) })} /></label>
          </>}
          <label>SS/DS<select className={productField} value={draft.sides} onChange={event => setDraft({ ...draft, sides: event.target.value as CatalogueProduct['sides'] })}><option value="SS">SS · Single-sided</option><option value="DS">DS · Double-sided</option></select></label>
        </div>
        <label>Pricing method<select className={productField} value={pricing?.method ?? ''} onChange={event => {
          const method = event.target.value as ProductPricing['method'] | '';
          if (method) patchPrices({ method }); else setDraft({ ...draft, pricing: null });
        }}>
          <option value="">Rate needed</option><option value="item">Per item</option><option value="percentage">Percentage basis</option>{!draft.service && <option value="area">Per square metre</option>}
        </select></label>
        {pricing && <>
          <div className="grid gap-3 sm:grid-cols-2">
            <label>{pricing.method === 'area' ? 'AUD per m²' : 'Base AUD per item'}
              <input className={productField} type="number" min="0" max="1000000" step=".01" required value={Number.isFinite(pricing.rateCents) ? pricing.rateCents / 100 : ''} onChange={event => patchPrices({ rateCents: Math.round(event.target.valueAsNumber * 100) })} />
            </label>
            <label>Minimum order quantity<input className={productField} type="number" min="1" max="1000000" required value={pricing.minimumQuantity} onChange={event => patchPrices({ minimumQuantity: Number(event.target.value) })} /></label>
          </div>
          {pricing.method !== 'area' && <div className="grid gap-2 sm:grid-cols-3">
            {bands.map((band, index) => <label key={band}>{band} · {pricing.method === 'item' ? 'AUD each' : 'Discount %'}
              <input className={productField} type="number" min="0" max={pricing.method === 'item' ? 1000000 : 100} step=".01"
                required={pricing.method === 'percentage'} placeholder={pricing.method === 'item' ? 'Base unit price' : undefined}
                value={pricing.method === 'item' ? pricing.unitTiers?.[index] == null ? '' : pricing.unitTiers[index]! / 100 : Number.isFinite(pricing.discountBps?.[index]) ? pricing.discountBps[index] / 100 : ''}
                onChange={event => {
                  const value = event.target.valueAsNumber;
                  if (pricing.method === 'item') {
                    const unitTiers = Array.from({ length: 7 }, (_, i) => i === index ? Number.isNaN(value) ? null : Math.round(value * 100) : pricing.unitTiers?.[i] ?? null);
                    patchPrices({ unitTiers });
                  } else {
                    const discountBps = Array.from({ length: 7 }, (_, i) => i === index ? Math.round(value * 100) : pricing.discountBps?.[i] ?? 0);
                    patchPrices({ discountBps });
                  }
                }} />
            </label>)}
          </div>}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-semibold">Fixed-price bands</h3>
            <Button type="button" variant="outline" onClick={() => {
              const next = Math.max(0, ...pricing.fixed.map(band => band.to)) + 1;
              patchPrices({ fixed: [...pricing.fixed, { from: next, to: next, cents: 0 }] });
            }}>Add band</Button>
          </div>
          <p className="text-sm text-slate-400">Fixed totals override the pricing method within their quantity range.</p>
          {pricing.fixed.map((band, index) => <div key={index} className="grid items-end gap-2 sm:grid-cols-[1fr_1fr_1fr_auto]">
            {(['from', 'to', 'cents'] as const).map(field => <label key={field}>{field === 'from' ? 'From quantity' : field === 'to' ? 'To quantity' : 'Total AUD'}
              <input className={productField} type="number" min={field === 'cents' ? 0 : 1} max="1000000" step={field === 'cents' ? '.01' : '1'} required
                value={Number.isFinite(band[field]) ? band[field] / (field === 'cents' ? 100 : 1) : ''}
                onChange={event => patchPrices({ fixed: pricing.fixed.map((value, i) => i === index
                  ? { ...value, [field]: Math.round(event.target.valueAsNumber * (field === 'cents' ? 100 : 1)) } : value) })} />
            </label>)}
            <Button type="button" variant="outline" onClick={() => patchPrices({ fixed: pricing.fixed.filter((_, i) => i !== index) })}>Remove</Button>
          </div>)}
        </>}
        {pricing && <div className="flex flex-wrap items-end gap-2">
          <label>Test quantity<input className={productField} type="number" min="0" max="1000000" value={testQuantity} onChange={event => setTestQuantity(event.target.value)} /></label>
          <Button type="button" variant="outline" disabled={testQuantity === ''} onClick={() => void testPricing()}>Test price</Button>
          {testResult?.key === testKey && <p role="status">{testResult.message}</p>}
        </div>}
        <div className="flex justify-end gap-2 border-t border-slate-700 pt-4"><Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>Cancel</Button><Button type="submit" className="fusion-primary"><Save className="h-4 w-4" />Save product</Button></div>
      </fieldset>
    </form>
      </DialogContent>
    </Dialog>
  </section>;
}
