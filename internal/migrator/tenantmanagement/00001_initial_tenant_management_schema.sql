-- +goose Up
-- Baseline of the tenant management schema, generated from the GORM models in internal/models.
--
-- Object names are deliberately unqualified. The schema this lands in is configurable via
-- TENANT_MANAGEMENT_SCHEMA_NAME, and the migration connection runs with search_path pinned to
-- it, so a qualified name here would ignore that setting. The schema itself is created by the
-- application before goose runs, so this file only creates what lives inside it.

CREATE TABLE tenant (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    name text NOT NULL,
    clerk_organization_id text,
    initial_invitation_id text DEFAULT ''::text NOT NULL
);

ALTER TABLE ONLY tenant
    ADD CONSTRAINT tenant_pkey PRIMARY KEY (id);

-- Partial unique index: a Clerk organisation maps to at most one tenant, while tenants that
-- have not been linked to one yet all hold NULL and are exempt.
CREATE UNIQUE INDEX idx_clerk_org_id ON tenant USING btree (clerk_organization_id) WHERE (clerk_organization_id IS NOT NULL);

CREATE INDEX idx_tenant_deleted_at ON tenant USING btree (deleted_at);

-- +goose Down
-- Migrations here are forward only. There is no automated rollback: recover by restoring the
-- database from a backup and rolling the application version back instead.
