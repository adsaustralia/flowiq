import { type ReactNode, useRef, useState } from 'react';
import { Button, Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger, Input } from '@flowiq/ui';
import { Download, FileSpreadsheet, FolderOpen, LoaderCircle, Plus, Search } from 'lucide-react';
import { Campaign } from './types';
import './typeC.css';

const campaignDateFormat = new Intl.DateTimeFormat('en-AU', {
  day: 'numeric', month: 'numeric', year: 'numeric', timeZone: 'Australia/Sydney',
});

function formatCampaignDate(value: string) {
  const date = new Date(value);
  if (!value || !Number.isFinite(date.getTime())) return '—';
  return campaignDateFormat.formatToParts(date).map(part =>
    part.type === 'day' || part.type === 'month' ? String(Number(part.value)) : part.value,
  ).join('');
}

export function FusionLogo({ compact = false }: { compact?: boolean }) {
  return <img src="/images/fusion-logo.png" alt="Fusion" className={`fusion-wordmark h-auto max-w-full ${compact ? 'w-[150px]' : 'w-[282px] md:w-[343px] xl:w-[405px]'}`} />;
}

export function TypeCDashboard({ campaigns, loading, busy, onCreate, onCreateProducts, onOpen, onDownload, tenantSelector }: {
  tenantSelector?: ReactNode;
  campaigns: Campaign[]; loading: boolean; busy: boolean;
  onCreate: (file: File) => void; onCreateProducts: () => void; onOpen: (id: string) => void; onDownload: (campaign: Campaign) => void;
}) {
  const upload = useRef<HTMLInputElement>(null);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [choice, setChoice] = useState<'choose' | 'excel'>('choose');
  const [workbook, setWorkbook] = useState<File | null>(null);
  const [uploadError, setUploadError] = useState('');
  const [search, setSearch] = useState('');
  const matches = campaigns.filter(c => `${c.name} ${c.fileName} ${c.createdBy}`.toLowerCase().includes(search.trim().toLowerCase()));
  return <div className="fusion-dashboard flex min-h-0 flex-1 flex-col gap-4">
    <section className="rev360-hero relative overflow-hidden rounded-xl border border-white/10 bg-black px-6 py-6">
      <div className="pointer-events-none absolute inset-y-0 right-0 w-[48%] bg-gradient-to-l from-violet-600/20 to-transparent" />
      <div className="relative"><div className="w-fit"><FusionLogo /><p className="mt-1 text-right text-[8px] font-semibold uppercase tracking-[0.2em] text-slate-400">Powered by ADS</p></div>
        <h1 className="mt-5 text-2xl font-bold text-slate-100">Campaigns</h1>
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <Dialog open={uploadOpen} onOpenChange={open => {
            setUploadOpen(open);
            if (!open) { setChoice('choose'); setWorkbook(null); setUploadError(''); }
          }}>
            <DialogTrigger asChild>
              <Button className="fusion-primary" type="button" disabled={busy}><Plus className="h-4 w-4" />Create Campaign</Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Create Campaign</DialogTitle>
                <DialogDescription>{choice === 'choose' ? 'Choose how to build your campaign.' : 'Select an Excel workbook (.xlsx, up to 20 MB).'}</DialogDescription>
              </DialogHeader>
              {choice === 'choose' ? <div className="grid gap-2">
                <Button type="button" className="fusion-primary" onClick={() => { setUploadOpen(false); onCreateProducts(); }}>Select products</Button>
                <Button type="button" variant="secondary" onClick={() => setChoice('excel')}>Upload Excel workbook</Button>
              </div> : <>
              <div className="flex flex-wrap items-center gap-3">
                <input ref={upload} hidden type="file" accept=".xlsx" onChange={e => {
                  const file = e.target.files?.[0];
                  e.target.value = '';
                  if (!file) return;
                  const valid = /\.xlsx$/i.test(file.name) && file.size > 0 && file.size <= 20 * 1024 * 1024;
                  setWorkbook(valid ? file : null);
                  setUploadError(valid ? '' : 'Select a non-empty .xlsx workbook up to 20 MB.');
                }} />
                <Button type="button" variant="secondary" onClick={() => upload.current?.click()}>{workbook ? 'Change file' : 'Browse files'}</Button>
                {workbook ? <span className="min-w-0 break-all text-sm" role="status">{workbook.name}</span> : null}
              </div>
              {uploadError ? <p role="alert" className="text-sm text-rose-300">{uploadError}</p> : null}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="secondary" onClick={() => { setChoice('choose'); setWorkbook(null); setUploadError(''); }}>Back</Button>
                <Button type="button" className="fusion-primary" disabled={!workbook || busy} onClick={() => {
                  if (!workbook) return;
                  setUploadOpen(false);
                  setChoice('choose');
                  setWorkbook(null);
                  onCreate(workbook);
                }}>Continue</Button>
              </div></>}
            </DialogContent>
          </Dialog>
          <label className="rev360-field flex items-center gap-2 rounded-md border border-slate-700 bg-slate-900 px-3"><Search aria-hidden="true" className="h-4 w-4 text-slate-400" /><Input aria-label="Search campaigns" placeholder="Search campaign" className="border-0 bg-transparent shadow-none" value={search} onChange={e => setSearch(e.target.value)} /></label>
          {tenantSelector}
        </div>
      </div>
    </section>
    {loading ? <div role="status" className="rev360-panel flex justify-center rounded-lg border border-slate-700 bg-slate-900 p-12"><LoaderCircle className="h-6 w-6 animate-spin" /><span className="sr-only">Loading campaigns</span></div> :
      campaigns.length === 0 ? <div className="rev360-panel flex flex-col items-center gap-3 rounded-lg border border-slate-700 bg-slate-900 p-12 text-center"><FileSpreadsheet className="h-10 w-10 text-violet-300" /><h2 className="text-xl font-bold">No campaigns yet</h2><p className="text-sm text-slate-400">Create a campaign from the product catalogue or an Excel workbook.</p></div> :
        <div className="max-h-[60vh] overflow-auto rounded-lg border border-slate-700"><table className="dense-table w-full min-w-[1050px] text-sm"><thead className="sticky top-0 z-10"><tr className="bg-slate-950 text-left">{['Campaign', 'Workflow', 'Created by', 'Created at', 'Updated at', 'Items', 'Total price', 'Status', 'Actions'].map(h => <th key={h}>{h}</th>)}</tr></thead><tbody>
          {matches.map(c => <tr key={c.id} className="border-t border-slate-700 bg-slate-900 even:bg-slate-800/50"><td><button type="button" disabled={busy} className="max-w-xs break-words rounded text-left font-semibold hover:text-violet-300 focus-visible:outline-2 focus-visible:outline-violet-400" onClick={() => onOpen(c.id)}>{c.name}</button></td><td>{c.workflow === 'product' ? 'Product' : 'Excel'}</td><td>{c.createdBy}</td><td className="whitespace-nowrap" title={c.createdAt}>{formatCampaignDate(c.createdAt)}</td><td className="whitespace-nowrap" title={c.updatedAt}>{formatCampaignDate(c.updatedAt)}</td><td>{c.itemCount}</td><td>{c.ready ? c.totalPrice.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : 'Pending pricing'}</td><td><span className={`whitespace-nowrap rounded-full px-2 py-1 text-xs font-semibold ${c.ready ? 'bg-emerald-500/15 text-emerald-200' : 'bg-amber-500/15 text-amber-200'}`}>{c.status === 'submitted' ? 'Submitted' : c.ready ? 'Ready' : 'Draft'}</span></td><td><div className="flex gap-2"><Button type="button" variant="secondary" disabled={busy} aria-label={`Open ${c.name}`} title="Open campaign" onClick={() => onOpen(c.id)}><FolderOpen aria-hidden="true" className="h-4 w-4" /></Button>{c.workflow !== 'product' && <Button type="button" variant="secondary" disabled={busy || !c.ready} aria-label={`Download ${c.name}`} onClick={() => onDownload(c)}><Download className="h-4 w-4" /></Button>}</div></td></tr>)}
          {!matches.length ? <tr><td colSpan={9} className="py-8 text-center text-slate-400">No matching campaigns.</td></tr> : null}
        </tbody></table></div>}
  </div>;
}
