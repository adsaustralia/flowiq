import {
  AuthRole,
  AuthUser,
  CalculatorMappingInput,
  CalculatorMappingRecord,
  MarketDeliveryAddressInput,
  MarketDeliveryAddressRecord,
  MarketAssetPrintingCostInput,
  MarketAssetPrintingCostRecord,
  MarketPrintingCostInput,
  MarketPrintingCostRecord,
  MarketSheetSizeInput,
  MarketSheetSizeRecord,
  MarketAssetShippingCostInput,
  MarketAssetShippingCostRecord,
  MarketMetadata,
  MaterialMappingInput,
  MaterialMappingRecord,
  MaterialInput,
  MaterialRecord,
  MarketShippingRateInput,
  MarketShippingRateRecord,
  PrintIqOptionsCacheStatus,
  SheetNameOverrideRecord,
  SheetNameOverrides,
  CustomPrintCostInput,
  CustomPrintCostRecord,
  TenantRecord,
} from '@flowiq/shared';
import { apiFetchJson } from './apiClient';

export async function fetchTenants() {
  return apiFetchJson<{ tenants: TenantRecord[] }>('/api/admin/tenants');
}

export async function createTenant(payload: { name: string; code: string; type?: 'A' | 'B' | 'C' }) {
  return apiFetchJson<{ tenant: TenantRecord }>('/api/admin/tenants', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function updateTenant(tenantId: string, payload: { name: string; code: string }) {
  return apiFetchJson<{ tenant: TenantRecord }>(`/api/admin/tenants/${encodeURIComponent(tenantId)}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export async function deleteTenant(tenantId: string) {
  return apiFetchJson<{ deleted: boolean }>(`/api/admin/tenants/${encodeURIComponent(tenantId)}`, {
    method: 'DELETE',
  });
}

export async function fetchUsers(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ users: AuthUser[] }>(`/api/admin/users${query}`);
}

export async function createUser(payload: {
  name: string;
  email: string;
  password: string;
  role: AuthRole;
  tenantId?: string | null;
}) {
  return apiFetchJson<{ user: AuthUser }>('/api/admin/users', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function updateUser(
  userId: string,
  payload: {
    name?: string;
    password?: string;
    role?: AuthRole;
    active?: boolean;
    tenantId?: string | null;
  },
) {
  return apiFetchJson<{ user: AuthUser }>(`/api/admin/users/${encodeURIComponent(userId)}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export async function deleteUser(userId: string) {
  return apiFetchJson<{ deleted: boolean }>(`/api/admin/users/${encodeURIComponent(userId)}`, {
    method: 'DELETE',
  });
}

export async function fetchPrintIqOptionsStatus() {
  return apiFetchJson<PrintIqOptionsCacheStatus>('/api/admin/printiq-options/status');
}

export async function refreshPrintIqOptionsCache() {
  return apiFetchJson<
    {
      message: string;
      stocks: { count: number; updatedAt: string | null };
      processes: { count: number; updatedAt: string | null };
    }
  >('/api/admin/printiq-options/refresh', {
    method: 'POST',
  });
}

export async function fetchCalculatorMappings(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ mappings: CalculatorMappingRecord[] }>(`/api/admin/calculator-mappings${query}`);
}

export async function createCalculatorMapping(payload: CalculatorMappingInput, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ mapping: CalculatorMappingRecord }>(`/api/admin/calculator-mappings${query}`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function updateCalculatorMapping(mappingId: string, payload: CalculatorMappingInput, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ mapping: CalculatorMappingRecord }>(`/api/admin/calculator-mappings/${encodeURIComponent(mappingId)}${query}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export async function deleteCalculatorMapping(mappingId: string, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ deleted: boolean }>(`/api/admin/calculator-mappings/${encodeURIComponent(mappingId)}${query}`, {
    method: 'DELETE',
  });
}

export async function importCalculatorMappings(markets: MarketMetadata[], tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ message: string; count: number }>(`/api/admin/calculator-mappings/import${query}`, {
    method: 'POST',
    body: JSON.stringify({ markets }),
  });
}

export async function fetchMarketDeliveryAddresses(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ addresses: MarketDeliveryAddressRecord[] }>(`/api/admin/market-delivery-addresses${query}`);
}

export async function upsertMarketDeliveryAddress(payload: MarketDeliveryAddressInput, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ address: MarketDeliveryAddressRecord }>(`/api/admin/market-delivery-addresses${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function deleteMarketDeliveryAddress(payload: MarketDeliveryAddressInput, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ deleted: boolean }>(`/api/admin/market-delivery-addresses${query}`, {
    method: 'DELETE',
    body: JSON.stringify(payload),
  });
}

export async function fetchMarketShippingRates(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ rates: MarketShippingRateRecord[] }>(`/api/admin/market-shipping-rates${query}`);
}

export async function upsertMarketShippingRate(payload: MarketShippingRateInput, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ rate: MarketShippingRateRecord }>(`/api/admin/market-shipping-rates${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchMarketAssetPrintingCosts(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketAssetPrintingCostRecord[] }>(`/api/admin/market-asset-printing-costs${query}`);
}

export async function fetchMarketPrintingCosts(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketPrintingCostRecord[] }>(`/api/admin/market-printing-costs${query}`);
}

export async function upsertMarketPrintingCosts(payload: { costs: MarketPrintingCostInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketPrintingCostRecord[] }>(`/api/admin/market-printing-costs${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function upsertMarketAssetPrintingCosts(payload: { costs: MarketAssetPrintingCostInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketAssetPrintingCostRecord[] }>(`/api/admin/market-asset-printing-costs${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchCustomPrintCosts(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: CustomPrintCostRecord[] }>(`/api/admin/custom-print-costs${query}`);
}

export async function upsertCustomPrintCosts(payload: { costs: CustomPrintCostInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: CustomPrintCostRecord[] }>(`/api/admin/custom-print-costs${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchMarketSheetSizes(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ sizes: MarketSheetSizeRecord[] }>(`/api/admin/market-sheet-sizes${query}`);
}

export async function upsertMarketSheetSizes(payload: { sizes: MarketSheetSizeInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ sizes: MarketSheetSizeRecord[] }>(`/api/admin/market-sheet-sizes${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchMarketAssetShippingCosts(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketAssetShippingCostRecord[] }>(`/api/admin/market-asset-shipping-costs${query}`);
}

export async function upsertMarketAssetShippingCosts(payload: { costs: MarketAssetShippingCostInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ costs: MarketAssetShippingCostRecord[] }>(`/api/admin/market-asset-shipping-costs${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchAdminSheetNameOverrides(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ settings: SheetNameOverrideRecord }>(`/api/admin/sheet-name-overrides${query}`);
}

export async function upsertAdminSheetNameOverrides(payload: { overrides: SheetNameOverrides; multipleArtworkFormats?: Record<string, boolean>; customPrintCostFormats?: Record<string, boolean>; customSheetSizeFormats?: Record<string, boolean>; productCodes?: Record<string, string> }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ settings: SheetNameOverrideRecord }>(`/api/admin/sheet-name-overrides${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchMaterialMappings(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ mappings: MaterialMappingRecord[] }>(`/api/admin/material-mappings${query}`);
}

export async function upsertMaterialMappings(payload: { mappings: MaterialMappingInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ mappings: MaterialMappingRecord[] }>(`/api/admin/material-mappings${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export async function fetchMaterials(tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ materials: MaterialRecord[] }>(`/api/admin/materials${query}`);
}

export async function replaceMaterials(payload: { materials: MaterialInput[] }, tenantId?: string) {
  const query = tenantId ? `?tenantId=${encodeURIComponent(tenantId)}` : '';
  return apiFetchJson<{ materials: MaterialRecord[] }>(`/api/admin/materials${query}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}
