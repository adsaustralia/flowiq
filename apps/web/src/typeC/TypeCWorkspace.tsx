import { useEffect, useRef, useState } from 'react';
import { TenantRecord } from '@flowiq/shared';
import { Button, Input } from '@flowiq/ui';
import { ArrowLeft, Download, FileSpreadsheet, LoaderCircle, Pencil, Plus, Save, Trash2, Upload } from 'lucide-react';
import { AdminWorkspaceShell, EmbeddedWorkspaceContext } from '../components/AdminWorkspaceShell';
import { DashboardThemeSelect } from '../components/DashboardThemeSelect';
import { useAuth } from '../context/AuthContext';
import { TenantManagementScreen } from '../screens/TenantManagementScreen';
import { UserManagementScreen } from '../screens/UserManagementScreen';
import { apiFetchJson, getApiAuthToken } from '../services/apiClient';
import { buildApiUrl } from '../services/apiBase';
import { Campaign, Preview, Rate } from './types';
import { FusionLogo, TypeCDashboard } from './TypeCDashboard';
import { TypeCProductCampaign } from './TypeCProductCampaign';
import { TypeCProductCatalogue } from './TypeCProductCatalogue';

type View = 'home' | 'landing' | 'quote' | 'settings' | 'users' | 'tenants';
const number = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 });
const fieldClass = 'rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100';

export function TypeCWorkspace({ tenant, tenants, view, campaignId, onNavigate, onSelectTenant, onTenantsChanged }: {
  tenant: TenantRecord;
  tenants: TenantRecord[];
  view: string;
  campaignId: string | null;
  onNavigate: (view: View, campaignId?: string) => void;
  onSelectTenant: (id: string) => void;
  onTenantsChanged: () => void;
}) {
  const { session } = useAuth();
  const manager = session?.user.role !== 'user';
  const superAdmin = session?.user.role === 'super_admin';
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [rates, setRates] = useState<Rate[]>([]);
  const [discoveredStocks, setDiscoveredStocks] = useState<string[]>([]);
  const [editingStock, setEditingStock] = useState(false);
  const [draft, setDraft] = useState({ stock: '', rate: '', loadingPercent: '0' });
  const [actionTarget, setActionTarget] = useState<HTMLDivElement | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [productSettings, setProductSettings] = useState(false);
  const [productDirty, setProductDirty] = useState(false);
  const [productBusy, setProductBusy] = useState(false);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [campaign, setCampaign] = useState<Campaign | null>(null);
  const [campaignName, setCampaignName] = useState('');
  const [dirty, setDirty] = useState(false);
  const [loading, setLoading] = useState(false);
  const workbookPicker = useRef<HTMLInputElement>(null);
  const activeRequest = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  const query = `?tenantId=${encodeURIComponent(tenant.id)}`;
  const settings = view === 'settings' && superAdmin;
  const editor = view === 'quote';
  const productEditor = editor && Boolean(campaignId?.startsWith('product:'));
  const excelEditor = editor && !productEditor;
  const productId = productEditor && campaignId !== 'product:new' ? campaignId!.slice('product:'.length) : null;
  const openingCampaign = excelEditor && Boolean(campaignId) && campaign?.id !== campaignId;
  const dashboard = !editor && !settings && !(view === 'users' && manager) && !(view === 'tenants' && superAdmin);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; activeRequest.current?.abort(); };
  }, []);

  useEffect(() => {
    if (!dashboard) return;
    const controller = new AbortController();
    setLoading(true); setError('');
    void Promise.all([
      apiFetchJson<{ campaigns: Campaign[] }>(`/api/type-c/campaigns${query}`, { signal: controller.signal }),
      apiFetchJson<{ campaigns: Omit<Campaign, 'fileName'>[] }>(`/api/type-c/product-campaigns${query}`, { signal: controller.signal }),
    ]).then(([excel, products]) => {
      if (controller.signal.aborted) return;
      setCampaigns([...excel.campaigns, ...products.campaigns.map(item => ({
        ...item, id: 'product:' + item.id, fileName: '', workflow: 'product' as const,
      }))].sort((a,b) => b.updatedAt.localeCompare(a.updatedAt)));
    })
      .catch(e => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Unable to load campaigns'); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [dashboard, query]);

  useEffect(() => {
    if (!excelEditor || !campaignId) return;
    if (campaign?.id === campaignId) return; // Keep unsaved edits when returning from pricing settings.
    const controller = new AbortController();
    setLoading(true); setError('');
    void apiFetchJson<{ campaign: Campaign }>(`/api/type-c/campaigns/${encodeURIComponent(campaignId)}${query}`, { signal: controller.signal })
      .then(({ campaign: saved }) => {
        if (controller.signal.aborted) return;
        setCampaign(saved); setCampaignName(saved.name); setPreview(saved.preview || null); setFile(null); setDirty(false);
        setDiscoveredStocks(Array.from(new Set(saved.preview?.lines.map(line => line.stock).filter(Boolean) || [])).sort());
      })
      .catch(e => { if (!controller.signal.aborted) { setCampaign(null); setPreview(null); setError(e instanceof Error ? e.message : 'Unable to load campaign'); } })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [excelEditor, campaignId, query]);

  useEffect(() => {
    if (!settings) return;
    const controller = new AbortController();
    setError('');
    void apiFetchJson<{ rates: Rate[] }>(`/api/type-c/rates${query}`, { signal: controller.signal })
      .then(result => setRates(result.rates))
      .catch(e => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Unable to load pricing'); });
    return () => controller.abort();
  }, [settings, query]);

  function createCampaign(source: File) {
    setFile(source); setCampaign(null); setCampaignName(source.name.replace(/\.xlsx$/i, '').slice(0, 200));
    setPreview(null); setDiscoveredStocks([]); setDirty(true); setError(''); setNotice(''); setLoading(false);
    onNavigate('quote');
  }

  function leaveCampaign(action: () => void) {
    if (busy || productBusy) return;
    if (((excelEditor && dirty) || (productEditor && productDirty)) && !window.confirm('Leave this campaign with unsaved changes?')) return;
    action();
  }

  async function saveCampaign() {
    if (busy || loading || openingCampaign || (!file && !campaign) || !campaignName.trim()) return;
    const controller = new AbortController(); activeRequest.current = controller;
    setBusy(true); setError(''); setNotice('');
    try {
      const data = new FormData(); data.append('name', campaignName.trim());
      if (file) data.append('file', file);
      if (campaign) data.append('revision', String(campaign.revision));
      const path = campaign ? `/api/type-c/campaigns/${encodeURIComponent(campaign.id)}` : '/api/type-c/campaigns';
      const { campaign: saved } = await apiFetchJson<{ campaign: Campaign }>(`${path}${query}`, { method: campaign ? 'PUT' : 'POST', body: data, signal: controller.signal });
      if (!mounted.current) return;
      setCampaign(saved); setCampaignName(saved.name); setPreview(saved.preview || null); setDiscoveredStocks(Array.from(new Set(saved.preview?.lines.map(line => line.stock).filter(Boolean) || [])).sort()); setFile(null); setDirty(false); setNotice('Campaign saved.');
      onNavigate('quote', saved.id);
    } catch (e) { if (!controller.signal.aborted && mounted.current) setError(e instanceof Error ? e.message : 'Unable to save campaign'); }
    finally { if (mounted.current) setBusy(false); }
  }

  async function previewWorkbook() {
    if ((!file && !campaign) || busy || loading || openingCampaign) return;
    const controller = new AbortController();
    activeRequest.current = controller;
    setBusy(true); setError(''); setNotice('');
    try {
      const data = new FormData(); if (file) data.append('file', file);
      const savedQuery = !file && campaign ? `&campaignId=${encodeURIComponent(campaign.id)}&revision=${campaign.revision}` : '';
        const result = await apiFetchJson<Preview>(`/api/type-c/preview${query}${savedQuery}`, { method: 'POST', body: file ? data : undefined, signal: controller.signal });
        if (mounted.current) {
          setPreview(result);
          setDirty(true);
          setDiscoveredStocks(Array.from(new Set(result.lines.map(line => line.stock).filter(Boolean))).sort());
        }
    } catch (e) { if (!controller.signal.aborted && mounted.current) setError(e instanceof Error ? e.message : 'Unable to process workbook'); }
    finally { if (mounted.current) setBusy(false); }
  }

  async function downloadCampaign(saved: Campaign | null, source: File | null = null) {
    const fileName = source?.name ?? saved?.fileName;
    if (busy || !fileName) return;
    const data = source ? new FormData() : undefined;
    if (source && data) data.append('file', source);
    const savedQuery = !source && saved
      ? `&campaignId=${encodeURIComponent(saved.id)}&revision=${saved.revision}`
      : '';
    const controller = new AbortController(); activeRequest.current = controller;
    setBusy(true); setError(''); setNotice('');
    try {
        const token = getApiAuthToken();
        const response = await fetch(buildApiUrl(`/api/type-c/export${query}${savedQuery}`), {
          method: 'POST', body: data, signal: controller.signal,
          headers: token ? { Authorization: `Bearer ${token}` } : {},
        });
        if (!response.ok) {
          const body = await response.json().catch(() => ({}));
          throw new Error(body.error || 'Unable to generate workbook');
        }
        const blob = await response.blob();
        if (!mounted.current) return;
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a'); a.href = url; a.download = `ADS-${fileName.replace(/^ADS-/, '')}`;
        document.body.appendChild(a); a.click(); a.remove();
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
        setNotice('Workbook downloaded.');
    } catch (e) { if (!controller.signal.aborted && mounted.current) setError(e instanceof Error ? e.message : 'Unable to process workbook'); }
    finally { if (mounted.current) setBusy(false); }
  }

  async function saveRate(remove?: Rate) {
    if (busy) return;
    if (!remove && (!draft.stock.trim() || draft.rate.trim() === '' || draft.loadingPercent.trim() === '' || !Number.isFinite(Number(draft.rate)) || Number(draft.rate) < 0 || !Number.isFinite(Number(draft.loadingPercent)) || Number(draft.loadingPercent) < 0)) {
      setError('Enter a stock name, non-negative rate and loading percentage.'); return;
    }
    const controller = new AbortController(); activeRequest.current = controller;
    setBusy(true); setError(''); setNotice('');
    try {
      await apiFetchJson(`/api/type-c/rates${query}`, {
        method: remove ? 'DELETE' : 'PUT', signal: controller.signal,
        body: JSON.stringify(remove || { stock: draft.stock, rate: Number(draft.rate), loadingPercent: Number(draft.loadingPercent) }),
      });
      const result = await apiFetchJson<{ rates: Rate[] }>(`/api/type-c/rates${query}`, { signal: controller.signal });
      if (!mounted.current) return;
      setRates(result.rates);
      if (file) setPreview(null);
      setEditingStock(false);
      setDraft({ stock: '', rate: '', loadingPercent: '0' });
      setNotice(remove ? 'Stock pricing removed.' : 'Stock pricing saved. Preview your workbook again to use the updated pricing.');
    } catch (e) { if (!controller.signal.aborted && mounted.current) setError(e instanceof Error ? e.message : 'Unable to save pricing'); }
    finally { if (mounted.current) setBusy(false); }
  }

  function openSettings(products: boolean) {
    const open = () => { setProductSettings(products); onNavigate('settings'); };
    if (productEditor) leaveCampaign(open);
    else if (!busy && !productBusy) open();
  }

  const title = settings ? (productSettings ? 'Product Catalogue' : 'Excel Stock Pricing') : productEditor ? 'Product campaign' : view === 'users' && manager ? 'User Management' : view === 'tenants' && superAdmin ? 'Tenant Management' : editor ? campaign ? 'Edit Campaign' : 'Create Campaign' : 'Campaign Dashboard';
  const tenantSelector = superAdmin ? (
    <label className="rev360-field flex items-center gap-2 rounded-md border border-slate-700 bg-slate-900 pl-3 text-sm">
      Tenant
      <select className={fieldClass + ' border-0'} disabled={busy} value={tenant.id} onChange={e => onSelectTenant(e.target.value)}>
        {tenants.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}
      </select>
    </label>
  ) : null;

  return <AdminWorkspaceShell
    activeSection={settings ? 'settings' : view === 'users' ? 'users' : view === 'tenants' ? 'tenants' : 'landing'}
    canAccessManagement={manager} canAccessPrintingCosts={false} canAccessShippingCosts={superAdmin}
    pageTitle={title} topBarActions={<div className="fusion-theme-switch"><DashboardThemeSelect /></div>} actionTargetRef={setActionTarget}
    headerSubtitle={<>Instant quotes <strong>Instant proofing</strong></>}
    onOpenHome={() => leaveCampaign(() => onNavigate('home'))} onOpenLanding={() => leaveCampaign(() => onNavigate('landing'))}
    onOpenSettings={superAdmin ? () => openSettings(productEditor) : undefined}
    settingsMenuItems={superAdmin ? [
      { id: 'settings', label: 'Product Catalogue', active: settings && productSettings, onClick: () => openSettings(true) },
      { id: 'settings', label: 'Excel Stock Pricing', active: settings && !productSettings, onClick: () => openSettings(false) },
    ] : undefined}
    onOpenUsers={manager ? () => leaveCampaign(() => onNavigate('users')) : undefined}
    onOpenTenants={superAdmin ? () => leaveCampaign(() => onNavigate('tenants')) : undefined}
  >
    <EmbeddedWorkspaceContext.Provider value={{ actionTarget }}>
      {view === 'users' && manager ? <UserManagementScreen hideTenantPicker primaryActionClassName="fusion-primary h-10 px-5" tenantId={tenant.id} onBack={() => leaveCampaign(() => onNavigate('landing'))} /> :
        view === 'tenants' && superAdmin ? <TenantManagementScreen primaryActionClassName="fusion-primary h-10 px-5" onBack={() => leaveCampaign(() => onNavigate('landing'))} onTenantsChanged={onTenantsChanged} /> :
        <div className="dense-main flex min-h-0 flex-1 flex-col gap-4 text-slate-100">
          {excelEditor ? <section className="rev360-panel rounded-xl border border-slate-700 bg-slate-900 p-5">
            {editor ? <div className="mb-4 flex flex-wrap items-center justify-between gap-3"><FusionLogo compact /><Button type="button" variant="secondary" disabled={busy} onClick={() => leaveCampaign(() => onNavigate('landing'))}><ArrowLeft className="h-4 w-4" />Dashboard</Button></div> : null}
            <div className="flex items-start gap-3"><FileSpreadsheet className="mt-1 h-6 w-6 shrink-0 text-violet-300" /><div className="min-w-0">
              <h2 className="break-words text-xl font-bold">{openingCampaign ? 'Campaign details' : campaignName || 'Create Campaign'}</h2>
            </div></div>
          </section> : null}
          {error ? <div role="alert" className="rounded-md border border-rose-400/40 bg-rose-500/10 p-3 text-sm text-rose-200">{error}</div> : null}
          {notice ? <div role="status" className="rounded-md border border-emerald-400/30 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</div> : null}
          {dashboard ? <TypeCDashboard onCreateProducts={() => onNavigate('quote', 'product:new')} tenantSelector={tenantSelector} campaigns={campaigns} loading={loading} busy={busy} onCreate={createCampaign} onOpen={id => { setCampaign(null); setFile(null); setPreview(null); setDirty(false); setLoading(true); setError(''); setNotice(''); onNavigate('quote', id); }} onDownload={saved => void downloadCampaign(saved)} /> : productEditor ? <>
            <div><Button type="button" variant="secondary" disabled={productBusy} onClick={() => leaveCampaign(() => onNavigate('landing'))}><ArrowLeft className="h-4 w-4" />Dashboard</Button></div>
            <TypeCProductCampaign key={campaignId} campaignId={productId} query={query} onDirtyChange={setProductDirty} onBusyChange={setProductBusy} onSaved={id => onNavigate('quote', 'product:' + id)} />
          </> : excelEditor && (loading || (openingCampaign && !error)) ? <div role="status" className="flex items-center gap-2 p-6"><LoaderCircle className="h-5 w-5 animate-spin" />Loading campaign...</div> : openingCampaign ? null : settings ? <>
            {productSettings ? <TypeCProductCatalogue query={query} /> : <>
            {file || campaign ? <div><Button type="button" variant="secondary" disabled={busy} onClick={() => onNavigate('quote', campaign?.id)}><ArrowLeft className="h-4 w-4" />Back to campaign</Button></div> : null}
            {discoveredStocks.length ? <label className="grid gap-2 text-sm">Choose a stock from your uploaded workbook
              <select className={fieldClass} aria-label="Stock from uploaded workbook" disabled={busy} value="" onChange={e => { if (e.target.value) { setEditingStock(false); setDraft({ stock: e.target.value, rate: '', loadingPercent: '0' }); } }}>
                <option value="">Select a stock to configure</option>
                {discoveredStocks.filter(stock => !rates.some(rate => rate.stock.toLowerCase().replace(/\s+/g, ' ').trim() === stock.toLowerCase().replace(/\s+/g, ' ').trim())).map(stock => <option key={stock} value={stock}>{stock}</option>)}
              </select>
            </label> : null}
            <form className="rev360-panel grid gap-3 rounded-xl border border-slate-700 bg-slate-900 p-4 md:grid-cols-[minmax(220px,2fr)_1fr_1fr_auto] md:items-end" onSubmit={e => { e.preventDefault(); void saveRate(); }}>
              <label className="grid gap-1.5 text-sm">Stock and finish<textarea aria-label="Stock and finish" className={fieldClass} required rows={2} maxLength={2000} disabled={busy} readOnly={editingStock} value={draft.stock} onChange={e => setDraft(d => ({ ...d, stock: e.target.value }))} /></label>
              <label className="grid gap-1.5 text-sm">Rate per m²<Input aria-label="Rate per square metre" required type="number" min="0" max="1000000000" step="0.000001" disabled={busy} value={draft.rate} onChange={e => setDraft(d => ({ ...d, rate: e.target.value }))} /></label>
              <label className="grid gap-1.5 text-sm">DS loading (%)<Input aria-label="DS loading percentage" required type="number" min="0" max="10000" step="0.0001" disabled={busy} value={draft.loadingPercent} onChange={e => setDraft(d => ({ ...d, loadingPercent: e.target.value }))} /></label>
              <Button type="submit" disabled={busy} className="fusion-primary"><Save className="h-4 w-4" />{editingStock ? 'Update stock' : 'Save stock'}</Button>
              {editingStock ? <Button type="button" variant="secondary" disabled={busy} onClick={() => { setEditingStock(false); setDraft({ stock: '', rate: '', loadingPercent: '0' }); }}>Cancel edit</Button> : null}
            </form>
            <div className="overflow-x-auto rounded-md border border-slate-700"><table className="dense-table w-full text-sm"><thead><tr className="bg-slate-950 text-left"><th>Stock and finish</th><th>Rate / m²</th><th>DS loading</th><th>Actions</th></tr></thead><tbody>
              {rates.map(r => <tr key={r.stock} className="border-t border-slate-700 bg-slate-900"><td className="whitespace-pre-line">{r.stock}</td><td>{number(r.rate)}</td><td>{number(r.loadingPercent)}%</td><td><div className="flex gap-2"><Button type="button" variant="secondary" size="icon" disabled={busy} aria-label={`Edit ${r.stock}`} title="Edit stock pricing" onClick={() => { setEditingStock(true); setDraft({ stock: r.stock, rate: String(r.rate), loadingPercent: String(r.loadingPercent) }); }}><Pencil aria-hidden="true" className="h-4 w-4" /></Button><Button type="button" variant="destructive" size="icon" disabled={busy} aria-label={`Delete ${r.stock}`} title="Delete stock pricing" onClick={() => { if (window.confirm(`Delete pricing for ${r.stock}?`)) void saveRate(r); }}><Trash2 className="h-4 w-4" /></Button></div></td></tr>)}
              {!rates.length ? <tr><td colSpan={4}>No stock pricing configured. Upload a workbook to discover the stock names you need.</td></tr> : null}
            </tbody></table></div>
          </>}</> : <>
            <section className="rev360-panel rounded-xl border border-slate-700 bg-slate-900 p-5">
              <label className="mb-4 grid gap-2 text-sm font-semibold">Campaign name<Input aria-label="Campaign name" maxLength={200} disabled={busy} value={campaignName} onChange={e => { setCampaignName(e.target.value); setDirty(true); }} /></label>
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-slate-700 px-3 py-2">
                <div className="min-w-0">
                  <p className="text-xs font-semibold text-slate-400">Workbook</p>
                  <p className="break-all text-sm">{file?.name ?? campaign?.fileName ?? 'Select an .xlsx file up to 20 MB'}</p>
                </div>
                <input ref={workbookPicker} type="file" accept=".xlsx" hidden disabled={busy} onChange={e => {
                  const selected = e.target.files?.[0];
                  e.target.value = '';
                  if (!selected) return;
                  setFile(selected); setDirty(true); setPreview(null); setDiscoveredStocks([]); setError(''); setNotice('');
                }} />
                <Button type="button" variant="secondary" disabled={busy} onClick={() => workbookPicker.current?.click()}>
                  {file || campaign ? 'Change file' : 'Select workbook'}
                </Button>
              </div>
              <div className="mt-4 flex flex-wrap gap-3"><Button type="button" variant="secondary" disabled={(!file && !campaign) || busy} onClick={() => void previewWorkbook()}>{busy ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}Validate and preview</Button><Button type="button" className="fusion-primary" disabled={(!file && !campaign) || busy || !campaignName.trim() || (!dirty && Boolean(campaign))} onClick={() => void saveCampaign()}><Save className="h-4 w-4" />Save Campaign</Button><Button type="button" variant="secondary" disabled={busy || (file ? !preview || preview.missingStocks.length > 0 : !campaign?.ready || preview !== campaign.preview)} onClick={() => void downloadCampaign(campaign, file)}><Download className="h-4 w-4" />Generate and download</Button></div>
            </section>
            {preview ? <>
              {preview.missingStocks.length ? <section className="rounded-lg border border-amber-400/40 bg-amber-500/10 p-4 text-sm text-amber-200"><h3 className="font-bold">Missing stock pricing</h3><p className="mt-1">{superAdmin ? 'Add rates for these stocks, then preview again.' : 'Ask a super admin to configure these stocks, then preview again.'}</p><ul className="mt-2 space-y-2">{preview.missingStocks.map(stock => <li key={stock} className="flex flex-wrap items-center gap-3"><span className="whitespace-pre-line">{stock}</span>{superAdmin ? <Button type="button" variant="secondary" disabled={busy} onClick={() => { setEditingStock(false); setDraft({ stock, rate: '', loadingPercent: '0' }); setProductSettings(false); onNavigate('settings'); }}><Plus className="h-4 w-4" />Configure</Button> : null}</li>)}</ul></section> : null}
              <div className="flex flex-wrap justify-between gap-3 text-sm"><span>{preview.lines.length} items · Results start at row {preview.startRow}</span><strong>{preview.missingStocks.length ? 'Total pending missing stock pricing' : `Total price: ${number(preview.totalPrice)}`}</strong></div>
              <div className="max-h-[60vh] overflow-auto rounded-lg border border-slate-700"><table className="dense-table w-full min-w-[1000px] text-sm"><thead className="sticky top-0"><tr className="bg-slate-950 text-left">{['Column', 'Artwork', 'Dimensions (mm)', 'Stock', 'DS/SS', 'Clean Qty', 'SQM', 'Price'].map(h => <th key={h}>{h}</th>)}</tr></thead><tbody>{preview.lines.map(l => <tr key={l.column} className="border-t border-slate-700 bg-slate-900 even:bg-slate-800/50"><td>{l.column}</td><td className="min-w-48 max-w-sm break-words">{l.name}</td><td className="whitespace-nowrap">{l.dimensions}</td><td className="whitespace-pre-line">{l.stock}</td><td>{l.sides}</td><td>{number(l.quantity)}</td><td>{number(l.sqm)}</td><td>{l.price === null ? 'Rate required' : number(l.price)}</td></tr>)}</tbody></table></div>
            </> : null}
          </>}
        </div>}
    </EmbeddedWorkspaceContext.Provider>
  </AdminWorkspaceShell>;
}
