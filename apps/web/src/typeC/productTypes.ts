export type ProductSpec = {
  id: string; name: string; sku: string; stock: string; width: number; height: number; sides: 'SS' | 'DS'; service: boolean;
};
export type ProductPricing = {
  method: 'item' | 'percentage' | 'area'; rateCents: number; minimumQuantity: number;
  unitTiers: (number | null)[]; discountBps: number[];
  fixed: { from: number; to: number; cents: number }[];
};
export type CatalogueProduct = ProductSpec & { pricing: ProductPricing | null };
export type ProductKind = { name: string; quantity: number; artwork: string; backArtwork?: string; sameArtworkBothSides?: boolean };
export type ProductLine = { productId: string; multipleKinds: boolean; kinds: ProductKind[] };
export type ProductQuote = {
  fingerprint: string;
  lines: (ProductSpec & { quantity: number; cents: number | null; issue?: string; artworkWarnings: (string[] | null)[] })[];
  totalCents: number; ready: boolean; submissionReady: boolean;
};
export type ProductCampaign = {
  id: string; name: string; reference: string; deliveryDate: string; status: 'draft' | 'submitted';
  lines: ProductLine[]; quote: ProductQuote; revision: number;
  submissionStarted: boolean; quoteNo: string; jobNos: string[];
};
export type ProductArtwork = {
  id: string; name: string;
  pages: { number: number; width: number; height: number; trimConfirmed: boolean; bleedMm: number | null }[];
};
export const currency = new Intl.NumberFormat('en-AU', { style: 'currency', currency: 'AUD' });
export const productField = 'w-full min-w-0 rounded-md border border-slate-600 bg-slate-950 px-2 py-2 text-sm';
export const productPanel = 'rev360-panel rounded-xl border border-slate-700 bg-slate-900 p-4';
export function dimensions(product: ProductSpec) {
  return product.service ? 'Service' : `${product.width} × ${product.height} mm · ${product.sides}`;
}

function searchText(value: string) {
  return value.toLowerCase().normalize('NFKD').replace(/\p{Mark}/gu, '')
    .replace(/(?<=\d)\s*[x×]\s*(?=\d)/g, ' ')
    .replace(/[^\p{Letter}\p{Number}.]+/gu, ' ').trim();
}

export function matchesProductSearch(product: ProductSpec, query: string) {
  const words = searchText(query).split(/\s+/).filter(Boolean);
  const fields = searchText([
    product.name, product.sku, product.stock, product.sides, dimensions(product),
    product.sides === 'DS' ? 'double sided' : 'single sided',
  ].join(' '));
  return words.every(word => fields.includes(word));
}
