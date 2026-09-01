-- +goose Up
-- Baseline of the tenant schema, generated from the GORM models in internal/models.
--
-- Object names are deliberately unqualified. Every tenant owns a schema, and the migration
-- connection is opened with search_path pinned to it, so a qualified name here would send
-- every tenant's tables to the same place. The schema itself is created by the application
-- before goose runs, so this file only creates what lives inside it.

CREATE TABLE camera (
    id bigint NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    camera_grouping_id bigint NOT NULL,
    p2p_id text NOT NULL,
    port bigint NOT NULL,
    ddns_id_server_addr text NOT NULL,
    p2p_type text NOT NULL,
    oem_type text NOT NULL,
    protocol text NOT NULL
);

CREATE TABLE camera_daily_cross_count (
    id bigint NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    camera_id bigint NOT NULL,
    date date NOT NULL,
    cross_type text NOT NULL,
    detection_type text NOT NULL,
    hourly_data integer[],
    is_finalized boolean DEFAULT false NOT NULL
);

CREATE SEQUENCE camera_daily_cross_count_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE camera_daily_cross_count_id_seq OWNED BY camera_daily_cross_count.id;

CREATE TABLE camera_grouping (
    id bigint NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    name text NOT NULL
);

CREATE SEQUENCE camera_grouping_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE camera_grouping_id_seq OWNED BY camera_grouping.id;

CREATE SEQUENCE camera_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE camera_id_seq OWNED BY camera.id;

ALTER TABLE ONLY camera ALTER COLUMN id SET DEFAULT nextval('camera_id_seq'::regclass);

ALTER TABLE ONLY camera_daily_cross_count ALTER COLUMN id SET DEFAULT nextval('camera_daily_cross_count_id_seq'::regclass);

ALTER TABLE ONLY camera_grouping ALTER COLUMN id SET DEFAULT nextval('camera_grouping_id_seq'::regclass);

ALTER TABLE ONLY camera_daily_cross_count
    ADD CONSTRAINT camera_daily_cross_count_pkey PRIMARY KEY (id);

ALTER TABLE ONLY camera_grouping
    ADD CONSTRAINT camera_grouping_pkey PRIMARY KEY (id);

ALTER TABLE ONLY camera
    ADD CONSTRAINT camera_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_camera_daily_cross_count_unique ON camera_daily_cross_count USING btree (camera_id, date, cross_type, detection_type);

CREATE INDEX idx_camera_deleted_at ON camera USING btree (deleted_at);

CREATE INDEX idx_camera_grouping_deleted_at ON camera_grouping USING btree (deleted_at);

-- Partial unique index: two active cameras may not share a p2p_id, but soft deleted rows are
-- exempt, so a p2p_id becomes reusable once the camera holding it is removed.
CREATE UNIQUE INDEX idx_camera_p2p_id_active ON camera USING btree (p2p_id) WHERE (deleted_at IS NULL);

ALTER TABLE ONLY camera_daily_cross_count
    ADD CONSTRAINT fk_camera_daily_cross_count_camera FOREIGN KEY (camera_id) REFERENCES camera(id) ON DELETE CASCADE;

ALTER TABLE ONLY camera
    ADD CONSTRAINT fk_camera_grouping_cameras FOREIGN KEY (camera_grouping_id) REFERENCES camera_grouping(id);

-- +goose Down
-- Migrations here are forward only. There is no automated rollback: recover by restoring the
-- database from a backup and rolling the application version back instead.
