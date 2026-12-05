ALTER TABLE type_c_product_campaigns
    ADD COLUMN printiq_progress JSONB,
    ADD COLUMN quote_no TEXT NOT NULL DEFAULT '',
    ADD COLUMN job_nos JSONB NOT NULL DEFAULT '[]';
