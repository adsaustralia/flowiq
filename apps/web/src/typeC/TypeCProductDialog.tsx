import { Plus, Save, Trash2 } from 'lucide-react';
import { Button, Dialog, DialogContent, DialogHeader, DialogTitle } from '@flowiq/ui';
import { dimensions, ProductKind, ProductLine, ProductSpec, productField } from './productTypes';

export function TypeCProductDialog({ line, products, pages, editing, campaignSaved, onChange, onClose, onSave }: {
  line: ProductLine | null; products: ProductSpec[]; pages: { key: string; label: string }[];
  editing: boolean; campaignSaved: boolean; onChange: (line: ProductLine) => void; onClose: () => void; onSave: () => void;
}) {
  const product = products.find(product => product.id === line?.productId);
  function patchKind(index: number, patch: Partial<ProductKind>) {
    if (line) onChange({ ...line, kinds: line.kinds.map((kind, i) => i === index ? { ...kind, ...patch } : kind) });
  }
  return <Dialog open={Boolean(line)} onOpenChange={open => { if (!open) onClose(); }}>
    <DialogContent className="max-h-[85vh] overflow-y-auto" style={{ width: 'min(calc(100vw - 2rem), 48rem)' }}>
      <DialogHeader><DialogTitle>{editing ? 'Edit product' : 'Add product'}</DialogTitle></DialogHeader>
      {line && <form className="grid gap-4" onSubmit={event => { event.preventDefault(); onSave(); }}>
        <label className="grid gap-1 text-sm font-medium">Product
          <select className={productField} required value={line.productId} onChange={event => onChange({ productId: event.target.value, multipleKinds: false, kinds: [{ name: 'Kind 1', quantity: 1, artwork: '' }] })}>
            <option value="">Select a product</option>
            {products.map(product => <option key={product.id} value={product.id}>{product.name}</option>)}
          </select>
        </label>
        {product && <>
          <div className="rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-300">{dimensions(product)}</div>
          {!product.service && <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={line.multipleKinds} onChange={event => onChange({ ...line, multipleKinds: event.target.checked })} />Use multiple kinds / creatives</label>}
          {(line.multipleKinds ? line.kinds : line.kinds.slice(0, 1)).map((kind, index) => <section key={index} className="grid gap-3 rounded-md border border-slate-700 p-4">
            <div className="flex items-center justify-between"><h3 className="text-sm font-semibold">{line.multipleKinds ? `Kind ${index + 1}` : 'Product details'}</h3>
              {line.multipleKinds && index > 0 && <Button type="button" size="sm" variant="ghost" aria-label={`Remove kind ${index + 1}`} onClick={() => onChange({ ...line, kinds: line.kinds.filter((_, i) => i !== index) })}><Trash2 className="h-4 w-4" /></Button>}
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              {line.multipleKinds && <label className="grid gap-1 text-sm">Kind name<input className={productField} required maxLength={200} value={kind.name} onChange={event => patchKind(index, { name: event.target.value })} /></label>}
              <label className="grid gap-1 text-sm">Quantity<input className={productField} type="number" required min="1" max="1000000" step="1" value={kind.quantity || ''} onChange={event => patchKind(index, { quantity: Number(event.target.value) })} /></label>
            </div>
            {!product.service && <>
              <label className="grid gap-1 text-sm">{product.sides === 'DS' ? 'Front artwork' : 'Artwork'}
                <select className={productField} disabled={!campaignSaved || !pages.length} value={kind.artwork} onChange={event => patchKind(index, { artwork: event.target.value, backArtwork: kind.backArtwork === event.target.value ? '' : kind.backArtwork })}>
                  <option value="">Assign artwork later</option>{pages.map(page => <option key={page.key} value={page.key}>{page.label}</option>)}
                </select>
              </label>
              {product.sides === 'DS' && <>
                <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={Boolean(kind.sameArtworkBothSides)} onChange={event => patchKind(index, { sameArtworkBothSides: event.target.checked })} />Use front artwork on both sides</label>
                {!kind.sameArtworkBothSides && <label className="grid gap-1 text-sm">Back artwork<select className={productField} disabled={!campaignSaved || !pages.length} value={kind.backArtwork || ''} onChange={event => patchKind(index, { backArtwork: event.target.value })}>
                  <option value="">Assign artwork later</option>{pages.filter(page => page.key !== kind.artwork).map(page => <option key={page.key} value={page.key}>{page.label}</option>)}
                </select></label>}
              </>}
              {!pages.length && <p className="text-sm text-slate-400">{campaignSaved ? 'Upload a PDF from the campaign toolbar, then edit this product to assign artwork.' : 'Save the campaign first, then upload and assign artwork.'}</p>}
            </>}
          </section>)}
          {line.multipleKinds && <div><Button type="button" variant="outline" disabled={line.kinds.length >= 100} onClick={() => {
            let number = line.kinds.length + 1;
            while (line.kinds.some(kind => kind.name === `Kind ${number}`)) number++;
            onChange({ ...line, kinds: [...line.kinds, { name: `Kind ${number}`, quantity: 1, artwork: '' }] });
          }}><Plus className="h-4 w-4" />Add kind</Button></div>}
        </>}
        <div className="flex justify-end gap-2 border-t border-slate-700 pt-4"><Button type="button" variant="outline" onClick={onClose}>Cancel</Button><Button type="submit" disabled={!product}><Save className="h-4 w-4" />{editing ? 'Apply changes' : 'Add product'}</Button></div>
      </form>}
    </DialogContent>
  </Dialog>;
}
