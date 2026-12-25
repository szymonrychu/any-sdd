-- +goose Up
-- external_ref names an imported document, comment or decision in its source
-- system, as for specs and tasks: admin import-origin skips a ref it finds.
ALTER TABLE plan_docs ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX plan_docs_external_ref ON plan_docs (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE retro_docs ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX retro_docs_external_ref ON retro_docs (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE research_docs ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX research_docs_external_ref ON research_docs (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE impl_plan_docs ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX impl_plan_docs_external_ref ON impl_plan_docs (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE custom_docs ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX custom_docs_external_ref ON custom_docs (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE comments ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX comments_external_ref ON comments (tenant_id, external_ref) WHERE external_ref <> '';
ALTER TABLE decisions ADD COLUMN external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX decisions_external_ref ON decisions (tenant_id, external_ref) WHERE external_ref <> '';
