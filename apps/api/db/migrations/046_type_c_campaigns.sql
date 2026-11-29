CREATE TABLE type_c_campaigns (
  id UUID PRIMARY KEY,
  tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  file_name TEXT NOT NULL,
  source_workbook BYTEA NOT NULL CHECK (octet_length(source_workbook) <= 20971520),
  preview JSONB NOT NULL,
  rates_snapshot JSONB NOT NULL,
  revision INTEGER NOT NULL DEFAULT 1,
  created_by UUID REFERENCES users(id) ON DELETE SET NULL,
  created_by_name TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX type_c_campaigns_tenant_updated ON type_c_campaigns(tenant_id,updated_at DESC);
