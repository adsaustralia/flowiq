-- Existing tenants retain their type and the legacy creation default remains A.
ALTER TABLE tenants DROP CONSTRAINT tenants_tenant_type_check;
ALTER TABLE tenants ADD CONSTRAINT tenants_tenant_type_check CHECK (tenant_type IN ('A', 'B', 'C'));

CREATE TABLE type_c_stock_rates (
  tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  stock_key TEXT NOT NULL,
  stock_name TEXT NOT NULL,
  rate NUMERIC(16,6) NOT NULL CHECK (rate >= 0),
  loading_percent NUMERIC(10,4) NOT NULL DEFAULT 0 CHECK (loading_percent >= 0),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (tenant_id, stock_key)
);
