CREATE TABLE type_c_products (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    sku TEXT NOT NULL DEFAULT '',
    stock TEXT NOT NULL DEFAULT '',
    width_mm DOUBLE PRECISION NOT NULL,
    height_mm DOUBLE PRECISION NOT NULL,
    sides TEXT NOT NULL CHECK (sides IN ('SS', 'DS')),
    service BOOLEAN NOT NULL DEFAULT FALSE,
    pricing JSONB,
    UNIQUE (tenant_id, name)
);

CREATE TABLE type_c_product_campaigns (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    reference TEXT NOT NULL DEFAULT '',
    delivery_date DATE,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted')),
    lines JSONB NOT NULL DEFAULT '[]',
    quote JSONB NOT NULL DEFAULT '{}',
    revision INTEGER NOT NULL DEFAULT 1,
    created_by_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX type_c_product_campaigns_tenant_updated ON type_c_product_campaigns(tenant_id, updated_at DESC);

CREATE TABLE type_c_product_artwork (
    id UUID PRIMARY KEY,
    campaign_id UUID NOT NULL REFERENCES type_c_product_campaigns(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    pdf BYTEA NOT NULL CHECK (octet_length(pdf) <= 20971520),
    pages JSONB NOT NULL,
    sha256 BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (campaign_id, sha256)
);
