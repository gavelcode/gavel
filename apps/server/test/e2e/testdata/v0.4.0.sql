--
-- PostgreSQL database dump
--


-- Dumped from database version 16.16
-- Dumped by pg_dump version 16.16

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: architecture_violations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.architecture_violations (
    id integer NOT NULL,
    evidence_id uuid NOT NULL,
    rule text NOT NULL,
    source_pkg text NOT NULL,
    target_pkg text NOT NULL,
    message text DEFAULT ''::text NOT NULL
);


--
-- Name: architecture_violations_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.architecture_violations ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.architecture_violations_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: casefile_file_coverage; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.casefile_file_coverage (
    casefile_id uuid NOT NULL,
    file_path text NOT NULL,
    covered_lines integer[] DEFAULT '{}'::integer[] NOT NULL,
    uncovered_lines integer[] DEFAULT '{}'::integer[] NOT NULL
);


--
-- Name: casefiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.casefiles (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    commit_sha text NOT NULL,
    branch text NOT NULL,
    started_at text NOT NULL,
    verdict_outcome text,
    verdict_evaluated_at text,
    total_findings integer DEFAULT 0 NOT NULL,
    new_findings integer DEFAULT 0 NOT NULL,
    existing_findings integer DEFAULT 0 NOT NULL,
    resolved_findings integer DEFAULT 0 NOT NULL,
    is_fresh_evaluation boolean DEFAULT false NOT NULL,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    tenant_id uuid NOT NULL
);


--
-- Name: coverage_by_language; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coverage_by_language (
    id integer NOT NULL,
    evidence_id uuid NOT NULL,
    language text NOT NULL,
    total_lines integer NOT NULL,
    covered_lines integer NOT NULL
);


--
-- Name: coverage_by_language_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.coverage_by_language ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.coverage_by_language_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: coverage_data; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coverage_data (
    evidence_id uuid NOT NULL,
    total_lines integer NOT NULL,
    covered_lines integer NOT NULL
);


--
-- Name: evidences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.evidences (
    id uuid NOT NULL,
    casefile_id uuid NOT NULL,
    subtype text NOT NULL,
    source text NOT NULL,
    collected_at text NOT NULL
);


--
-- Name: findings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.findings (
    id integer NOT NULL,
    evidence_id uuid NOT NULL,
    casefile_id uuid NOT NULL,
    project_id uuid NOT NULL,
    tool text NOT NULL,
    rule_id text NOT NULL,
    severity text NOT NULL,
    file_path text NOT NULL,
    line integer DEFAULT 0 NOT NULL,
    message text DEFAULT ''::text NOT NULL,
    fingerprint text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'new'::text NOT NULL,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL
);


--
-- Name: findings_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.findings ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.findings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: gavelspace_projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gavelspace_projects (
    gavelspace_name text NOT NULL,
    project_id uuid NOT NULL,
    target_pattern text DEFAULT ''::text NOT NULL,
    tenant_id uuid NOT NULL
);


--
-- Name: gavelspaces; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gavelspaces (
    name text NOT NULL,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    updated_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    tenant_id uuid NOT NULL
);


--
-- Name: goose_db_version; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.goose_db_version (
    id integer NOT NULL,
    version_id bigint NOT NULL,
    is_applied boolean NOT NULL,
    tstamp timestamp without time zone DEFAULT now() NOT NULL
);


--
-- Name: goose_db_version_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.goose_db_version ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (
    SEQUENCE NAME public.goose_db_version_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: iam_api_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iam_api_tokens (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name text NOT NULL,
    token_hash text NOT NULL,
    token_prefix text NOT NULL,
    scopes jsonb NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone,
    last_used_at timestamp with time zone,
    is_revoked boolean DEFAULT false NOT NULL
);


--
-- Name: iam_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iam_sessions (
    id uuid NOT NULL,
    token_hash text NOT NULL,
    user_id uuid NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    ip_address text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone NOT NULL,
    is_revoked boolean DEFAULT false NOT NULL
);


--
-- Name: iam_tenants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iam_tenants (
    id uuid NOT NULL,
    slug text NOT NULL,
    display_name text NOT NULL,
    status text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT iam_tenants_status_check CHECK ((status = ANY (ARRAY['active'::text, 'suspended'::text])))
);


--
-- Name: iam_users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iam_users (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    email text NOT NULL,
    display_name text NOT NULL,
    role text NOT NULL,
    password_hash text NOT NULL,
    must_change_password boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone NOT NULL,
    last_login_at timestamp with time zone,
    CONSTRAINT iam_users_role_check CHECK ((role = ANY (ARRAY['admin'::text, 'maintainer'::text, 'viewer'::text])))
);


--
-- Name: new_code_coverage_data; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.new_code_coverage_data (
    evidence_id uuid NOT NULL,
    covered_lines integer NOT NULL,
    coverable_lines integer NOT NULL
);


--
-- Name: pleadings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.pleadings (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    number integer NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    petitioner text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'open'::text NOT NULL,
    source_branch text DEFAULT ''::text NOT NULL,
    target_branch text DEFAULT ''::text NOT NULL,
    commit_sha text DEFAULT ''::text NOT NULL,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    updated_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    tenant_id uuid NOT NULL
);


--
-- Name: project_baselines; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_baselines (
    project_id uuid NOT NULL,
    branch text NOT NULL,
    fingerprints jsonb DEFAULT '[]'::jsonb NOT NULL,
    arch_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    coverage_percent double precision,
    coverage_by_file jsonb
);


--
-- Name: project_languages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_languages (
    project_id uuid NOT NULL,
    language text NOT NULL
);


--
-- Name: project_quality_gate_rules; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_quality_gate_rules (
    id integer NOT NULL,
    project_id uuid NOT NULL,
    subtype text NOT NULL,
    strategy_type text DEFAULT ''::text NOT NULL,
    strategy_params text DEFAULT ''::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL
);


--
-- Name: project_quality_gate_rules_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.project_quality_gate_rules ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.project_quality_gate_rules_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projects (
    id uuid NOT NULL,
    key text NOT NULL,
    name text NOT NULL,
    target_pattern text DEFAULT ''::text NOT NULL,
    default_branch text DEFAULT 'main'::text NOT NULL,
    visibility text DEFAULT 'private'::text NOT NULL,
    created_by text,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    updated_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL,
    tenant_id uuid NOT NULL
);


--
-- Name: rulings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.rulings (
    id integer NOT NULL,
    casefile_id uuid NOT NULL,
    subtype text NOT NULL,
    passed integer NOT NULL,
    detail text DEFAULT ''::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL
);


--
-- Name: rulings_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.rulings ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.rulings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: source_blobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.source_blobs (
    project_id uuid NOT NULL,
    commit_sha text NOT NULL,
    file_path text NOT NULL,
    content bytea NOT NULL,
    content_type text NOT NULL,
    size_bytes integer NOT NULL,
    created_at text DEFAULT to_char((now() AT TIME ZONE 'UTC'::text), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'::text) NOT NULL
);


--
-- Name: tool_execution_failures; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tool_execution_failures (
    id integer NOT NULL,
    evidence_id uuid NOT NULL,
    tool text NOT NULL,
    reason text NOT NULL
);


--
-- Name: tool_execution_failures_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.tool_execution_failures ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.tool_execution_failures_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Data for Name: architecture_violations; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: casefile_file_coverage; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: casefiles; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.casefiles VALUES ('e674953f-bb14-4dd1-a4a1-583d05f81754', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'aaa111', 'main', '2026-12-29T06:23:16Z', 'fail', '2026-01-01T00:00:00Z', 2, 0, 0, 0, false, '2026-12-29T06:23:16Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.casefiles VALUES ('9a72020b-85f2-431b-993e-b0a592a9f782', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'bbb222', 'main', '2026-12-29T06:23:18Z', 'fail', '2026-01-01T00:00:00Z', 2, 1, 1, 1, false, '2026-12-29T06:23:18Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.casefiles VALUES ('45320b81-bd4c-4568-85f2-1866893ca8a6', '193a52e8-17b4-46b3-8e16-6ac746af45e1', 'n1', 'main', '2026-12-29T06:23:19Z', 'pass', '2026-01-01T00:00:00Z', 0, 0, 0, 0, false, '2026-12-29T06:23:19Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.casefiles VALUES ('3a5e5b87-171a-4a1d-a557-5794fa20d742', '193a52e8-17b4-46b3-8e16-6ac746af45e1', 'n2', 'main', '2026-12-29T06:23:20Z', 'pass', '2026-01-01T00:00:00Z', 0, 0, 0, 0, false, '2026-12-29T06:23:20Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.casefiles VALUES ('5ee116eb-2f3f-42c6-a986-d51e2923ad47', '4c6495e8-6c43-4739-9b64-0ae1724c904b', 'k1', 'main', '2026-12-29T06:23:21Z', 'pass', '2026-01-01T00:00:00Z', 0, 0, 0, 0, false, '2026-12-29T06:23:21Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');


--
-- Data for Name: coverage_by_language; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: coverage_data; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.coverage_data VALUES ('e26eb62f-223d-4036-86c2-a34e24e136ab', 100, 80);
INSERT INTO public.coverage_data VALUES ('44beaf20-7ab2-4b2a-9a10-ab2edb6dc365', 50, 10);
INSERT INTO public.coverage_data VALUES ('44f04f33-ab71-4b7f-8abb-c89fbcf5854c', 10, 7);
INSERT INTO public.coverage_data VALUES ('d056bb72-e34d-45f4-8e7a-411eb079add9', 100, 50);
INSERT INTO public.coverage_data VALUES ('be2dc653-29b5-486c-98c5-89c2208ea6f7', 100, 50);
INSERT INTO public.coverage_data VALUES ('dd892b55-0a59-453b-b93e-e2e7f0dd7ee6', 100, 50);


--
-- Data for Name: evidences; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.evidences VALUES ('1defb44e-bd03-4476-8124-db97fd0904c2', 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'code_quality', 'lint-a', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('e6ea2b7e-79aa-4ef3-82ac-f2199e7ef42f', 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'code_quality', 'lint-b', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('e26eb62f-223d-4036-86c2-a34e24e136ab', 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'coverage', 'unit', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('44beaf20-7ab2-4b2a-9a10-ab2edb6dc365', 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'coverage', 'integration', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('859088fc-00db-4054-9cf2-2a0c56943a8e', '9a72020b-85f2-431b-993e-b0a592a9f782', 'code_quality', 'lint-a', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('44f04f33-ab71-4b7f-8abb-c89fbcf5854c', '9a72020b-85f2-431b-993e-b0a592a9f782', 'coverage', 'unit', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('d056bb72-e34d-45f4-8e7a-411eb079add9', '45320b81-bd4c-4568-85f2-1866893ca8a6', 'coverage', 'unit', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('be2dc653-29b5-486c-98c5-89c2208ea6f7', '3a5e5b87-171a-4a1d-a557-5794fa20d742', 'coverage', 'unit', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('55183071-2d76-47e5-9cff-7d3e02e5329c', '5ee116eb-2f3f-42c6-a986-d51e2923ad47', 'code_quality', 'lint-a', '2026-01-01T00:00:00Z');
INSERT INTO public.evidences VALUES ('dd892b55-0a59-453b-b93e-e2e7f0dd7ee6', '5ee116eb-2f3f-42c6-a986-d51e2923ad47', 'coverage', 'unit', '2026-01-01T00:00:00Z');


--
-- Data for Name: findings; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.findings OVERRIDING SYSTEM VALUE VALUES (12, '1defb44e-bd03-4476-8124-db97fd0904c2', 'e674953f-bb14-4dd1-a4a1-583d05f81754', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'zed', 'r', 'warning', 'b.go', 3, 'm zed', 'same', 'new', '2026-12-29T06:23:16Z');
INSERT INTO public.findings OVERRIDING SYSTEM VALUE VALUES (13, '1defb44e-bd03-4476-8124-db97fd0904c2', 'e674953f-bb14-4dd1-a4a1-583d05f81754', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'solo', 'r', 'note', 'z.go', 1, 'm solo', 'alone', 'new', '2026-12-29T06:23:16Z');
INSERT INTO public.findings OVERRIDING SYSTEM VALUE VALUES (14, 'e6ea2b7e-79aa-4ef3-82ac-f2199e7ef42f', 'e674953f-bb14-4dd1-a4a1-583d05f81754', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'alpha', 'r', 'error', 'a.go', 9, 'm alpha', 'same', 'new', '2026-12-29T06:23:16Z');
INSERT INTO public.findings OVERRIDING SYSTEM VALUE VALUES (19, '859088fc-00db-4054-9cf2-2a0c56943a8e', '9a72020b-85f2-431b-993e-b0a592a9f782', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'zed', 'r', 'warning', 'b.go', 3, 'm zed', 'same', 'new', '2026-12-29T06:23:18Z');
INSERT INTO public.findings OVERRIDING SYSTEM VALUE VALUES (20, '859088fc-00db-4054-9cf2-2a0c56943a8e', '9a72020b-85f2-431b-993e-b0a592a9f782', '50dc2982-bd66-47f4-9805-8912fa9d6102', 'fresh', 'r', 'error', 'c.go', 7, 'm fresh', 'fresh', 'new', '2026-12-29T06:23:18Z');


--
-- Data for Name: gavelspace_projects; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: gavelspaces; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: goose_db_version; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.goose_db_version VALUES (1, 0, true, '2026-12-29 06:23:16.094987');
INSERT INTO public.goose_db_version VALUES (2, 1, true, '2026-12-29 06:23:16.100967');
INSERT INTO public.goose_db_version VALUES (3, 2, true, '2026-12-29 06:23:16.172552');
INSERT INTO public.goose_db_version VALUES (4, 3, true, '2026-12-29 06:23:16.18283');
INSERT INTO public.goose_db_version VALUES (5, 4, true, '2026-12-29 06:23:16.184078');
INSERT INTO public.goose_db_version VALUES (6, 5, true, '2026-12-29 06:23:16.185309');
INSERT INTO public.goose_db_version VALUES (7, 6, true, '2026-12-29 06:23:16.186474');


--
-- Data for Name: iam_api_tokens; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.iam_api_tokens VALUES ('15be4d7f-157d-4811-9b19-9d5e75c45065', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3', 'aeaf81c4-25a9-4df1-aff9-522564e2abad', 'ci', '4f01b4f559ca8a437b457dee9b1a2f741215ab2a3f739efa54b1656b51255a7d', 'gav_ToaQ15eh', '["ingest"]', '2026-12-29 06:23:16.805527+00', NULL, NULL, false);


--
-- Data for Name: iam_tenants; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.iam_tenants VALUES ('b78d67be-73e5-4601-9a2d-6c06a156c0e3', 'default', 'Default', 'active', '2026-12-29 06:23:16.199281+00');


--
-- Data for Name: iam_users; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.iam_users VALUES ('aeaf81c4-25a9-4df1-aff9-522564e2abad', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3', 'admin@gavel.local', 'Administrator', 'admin', '$argon2id$v=19$m=65536,t=3,p=4$z9iFFCROZJ7aV02bIJAcnA$hOhAdvZmg1hRvhRlBaeJ+M1a1L5bdheHeLMHmrBmyqA', false, true, '2026-12-29 06:23:16.199281+00', '2026-12-29 06:23:16.755843+00');


--
-- Data for Name: new_code_coverage_data; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: pleadings; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.pleadings VALUES ('7ec3c68d-11f6-4079-99b2-a6ecac6cd2a7', '50dc2982-bd66-47f4-9805-8912fa9d6102', 7, 'Add checkout', 'ana', 'open', 'feature', 'main', 'bbb222', '2026-12-29T06:23:21Z', '2026-12-29T06:23:21Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');


--
-- Data for Name: project_baselines; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.project_baselines VALUES ('50dc2982-bd66-47f4-9805-8912fa9d6102', 'main', '["same"]', 'null', 80, NULL);
INSERT INTO public.project_baselines VALUES ('193a52e8-17b4-46b3-8e16-6ac746af45e1', 'main', 'null', 'null', 50, NULL);
INSERT INTO public.project_baselines VALUES ('4c6495e8-6c43-4739-9b64-0ae1724c904b', 'main', 'null', 'null', 50, NULL);


--
-- Data for Name: project_languages; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: project_quality_gate_rules; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: projects; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.projects VALUES ('50dc2982-bd66-47f4-9805-8912fa9d6102', 'shop', 'Shop', '//...', 'main', 'private', NULL, '2026-12-29T06:23:16Z', '2026-12-29T06:23:18Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.projects VALUES ('193a52e8-17b4-46b3-8e16-6ac746af45e1', 'nobody', 'Nobody', '//...', 'main', 'private', NULL, '2026-12-29T06:23:16Z', '2026-12-29T06:23:20Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');
INSERT INTO public.projects VALUES ('4c6495e8-6c43-4739-9b64-0ae1724c904b', 'clean', 'Clean', '//...', 'main', 'private', NULL, '2026-12-29T06:23:16Z', '2026-12-29T06:23:21Z', 'b78d67be-73e5-4601-9a2d-6c06a156c0e3');


--
-- Data for Name: rulings; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (1, 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'code_quality', 0, '3 findings', 0);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (2, 'e674953f-bb14-4dd1-a4a1-583d05f81754', 'coverage', 1, '60.0% covered', 1);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (3, '9a72020b-85f2-431b-993e-b0a592a9f782', 'code_quality', 0, '2 findings', 0);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (4, '9a72020b-85f2-431b-993e-b0a592a9f782', 'coverage', 1, '70.0% covered', 1);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (5, '45320b81-bd4c-4568-85f2-1866893ca8a6', 'coverage', 1, '50.0% covered', 0);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (6, '3a5e5b87-171a-4a1d-a557-5794fa20d742', 'coverage', 1, '50.0% covered', 0);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (7, '5ee116eb-2f3f-42c6-a986-d51e2923ad47', 'code_quality', 1, '0 findings', 0);
INSERT INTO public.rulings OVERRIDING SYSTEM VALUE VALUES (8, '5ee116eb-2f3f-42c6-a986-d51e2923ad47', 'coverage', 1, '50.0% covered', 1);


--
-- Data for Name: source_blobs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: tool_execution_failures; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Name: architecture_violations_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.architecture_violations_id_seq', 1, false);


--
-- Name: coverage_by_language_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.coverage_by_language_id_seq', 1, false);


--
-- Name: findings_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.findings_id_seq', 20, true);


--
-- Name: goose_db_version_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.goose_db_version_id_seq', 7, true);


--
-- Name: project_quality_gate_rules_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.project_quality_gate_rules_id_seq', 1, false);


--
-- Name: rulings_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.rulings_id_seq', 8, true);


--
-- Name: tool_execution_failures_id_seq; Type: SEQUENCE SET; Schema: public; Owner: -
--

SELECT pg_catalog.setval('public.tool_execution_failures_id_seq', 1, false);


--
-- Name: architecture_violations architecture_violations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.architecture_violations
    ADD CONSTRAINT architecture_violations_pkey PRIMARY KEY (id);


--
-- Name: casefile_file_coverage casefile_file_coverage_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefile_file_coverage
    ADD CONSTRAINT casefile_file_coverage_pkey PRIMARY KEY (casefile_id, file_path);


--
-- Name: casefiles casefiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefiles
    ADD CONSTRAINT casefiles_pkey PRIMARY KEY (id);


--
-- Name: casefiles casefiles_project_id_commit_sha_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefiles
    ADD CONSTRAINT casefiles_project_id_commit_sha_key UNIQUE (project_id, commit_sha);


--
-- Name: coverage_by_language coverage_by_language_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coverage_by_language
    ADD CONSTRAINT coverage_by_language_pkey PRIMARY KEY (id);


--
-- Name: coverage_data coverage_data_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coverage_data
    ADD CONSTRAINT coverage_data_pkey PRIMARY KEY (evidence_id);


--
-- Name: evidences evidences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evidences
    ADD CONSTRAINT evidences_pkey PRIMARY KEY (id);


--
-- Name: findings findings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.findings
    ADD CONSTRAINT findings_pkey PRIMARY KEY (id);


--
-- Name: gavelspace_projects gavelspace_projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gavelspace_projects
    ADD CONSTRAINT gavelspace_projects_pkey PRIMARY KEY (tenant_id, gavelspace_name, project_id);


--
-- Name: gavelspaces gavelspaces_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gavelspaces
    ADD CONSTRAINT gavelspaces_pkey PRIMARY KEY (tenant_id, name);


--
-- Name: goose_db_version goose_db_version_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.goose_db_version
    ADD CONSTRAINT goose_db_version_pkey PRIMARY KEY (id);


--
-- Name: iam_api_tokens iam_api_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_api_tokens
    ADD CONSTRAINT iam_api_tokens_pkey PRIMARY KEY (id);


--
-- Name: iam_api_tokens iam_api_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_api_tokens
    ADD CONSTRAINT iam_api_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: iam_sessions iam_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_sessions
    ADD CONSTRAINT iam_sessions_pkey PRIMARY KEY (id);


--
-- Name: iam_sessions iam_sessions_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_sessions
    ADD CONSTRAINT iam_sessions_token_hash_key UNIQUE (token_hash);


--
-- Name: iam_tenants iam_tenants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_tenants
    ADD CONSTRAINT iam_tenants_pkey PRIMARY KEY (id);


--
-- Name: iam_tenants iam_tenants_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_tenants
    ADD CONSTRAINT iam_tenants_slug_key UNIQUE (slug);


--
-- Name: iam_users iam_users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_users
    ADD CONSTRAINT iam_users_pkey PRIMARY KEY (id);


--
-- Name: iam_users iam_users_tenant_id_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_users
    ADD CONSTRAINT iam_users_tenant_id_email_key UNIQUE (tenant_id, email);


--
-- Name: new_code_coverage_data new_code_coverage_data_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.new_code_coverage_data
    ADD CONSTRAINT new_code_coverage_data_pkey PRIMARY KEY (evidence_id);


--
-- Name: pleadings pleadings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pleadings
    ADD CONSTRAINT pleadings_pkey PRIMARY KEY (id);


--
-- Name: pleadings pleadings_project_id_number_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pleadings
    ADD CONSTRAINT pleadings_project_id_number_key UNIQUE (project_id, number);


--
-- Name: project_baselines project_baselines_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_baselines
    ADD CONSTRAINT project_baselines_pkey PRIMARY KEY (project_id, branch);


--
-- Name: project_languages project_languages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_languages
    ADD CONSTRAINT project_languages_pkey PRIMARY KEY (project_id, language);


--
-- Name: project_quality_gate_rules project_quality_gate_rules_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_quality_gate_rules
    ADD CONSTRAINT project_quality_gate_rules_pkey PRIMARY KEY (id);


--
-- Name: projects projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projects
    ADD CONSTRAINT projects_pkey PRIMARY KEY (id);


--
-- Name: projects projects_tenant_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projects
    ADD CONSTRAINT projects_tenant_key_key UNIQUE (tenant_id, key);


--
-- Name: rulings rulings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.rulings
    ADD CONSTRAINT rulings_pkey PRIMARY KEY (id);


--
-- Name: source_blobs source_blobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.source_blobs
    ADD CONSTRAINT source_blobs_pkey PRIMARY KEY (project_id, commit_sha, file_path);


--
-- Name: tool_execution_failures tool_execution_failures_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tool_execution_failures
    ADD CONSTRAINT tool_execution_failures_pkey PRIMARY KEY (id);


--
-- Name: idx_casefiles_branch; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_casefiles_branch ON public.casefiles USING btree (project_id, branch);


--
-- Name: idx_casefiles_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_casefiles_project ON public.casefiles USING btree (project_id);


--
-- Name: idx_casefiles_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_casefiles_tenant ON public.casefiles USING btree (tenant_id);


--
-- Name: idx_cfc_casefile; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_cfc_casefile ON public.casefile_file_coverage USING btree (casefile_id);


--
-- Name: idx_evidences_casefile; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_evidences_casefile ON public.evidences USING btree (casefile_id);


--
-- Name: idx_findings_casefile; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_findings_casefile ON public.findings USING btree (casefile_id);


--
-- Name: idx_findings_evidence; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_findings_evidence ON public.findings USING btree (evidence_id);


--
-- Name: idx_findings_fingerprint; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_findings_fingerprint ON public.findings USING btree (fingerprint);


--
-- Name: idx_findings_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_findings_project ON public.findings USING btree (project_id);


--
-- Name: idx_gavelspaces_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gavelspaces_tenant ON public.gavelspaces USING btree (tenant_id);


--
-- Name: idx_iam_api_tokens_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_iam_api_tokens_tenant ON public.iam_api_tokens USING btree (tenant_id);


--
-- Name: idx_iam_api_tokens_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_iam_api_tokens_user ON public.iam_api_tokens USING btree (user_id);


--
-- Name: idx_iam_sessions_expires; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_iam_sessions_expires ON public.iam_sessions USING btree (expires_at);


--
-- Name: idx_iam_sessions_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_iam_sessions_user ON public.iam_sessions USING btree (user_id);


--
-- Name: idx_iam_users_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_iam_users_tenant ON public.iam_users USING btree (tenant_id);


--
-- Name: idx_pleadings_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_pleadings_project ON public.pleadings USING btree (project_id);


--
-- Name: idx_pleadings_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_pleadings_tenant ON public.pleadings USING btree (tenant_id);


--
-- Name: idx_projects_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projects_tenant ON public.projects USING btree (tenant_id);


--
-- Name: idx_qg_rules_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_qg_rules_project ON public.project_quality_gate_rules USING btree (project_id);


--
-- Name: idx_rulings_casefile; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_rulings_casefile ON public.rulings USING btree (casefile_id);


--
-- Name: idx_source_blobs_commit; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_source_blobs_commit ON public.source_blobs USING btree (project_id, commit_sha);


--
-- Name: architecture_violations architecture_violations_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.architecture_violations
    ADD CONSTRAINT architecture_violations_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- Name: casefile_file_coverage casefile_file_coverage_casefile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefile_file_coverage
    ADD CONSTRAINT casefile_file_coverage_casefile_id_fkey FOREIGN KEY (casefile_id) REFERENCES public.casefiles(id) ON DELETE CASCADE;


--
-- Name: casefiles casefiles_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefiles
    ADD CONSTRAINT casefiles_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);


--
-- Name: casefiles casefiles_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.casefiles
    ADD CONSTRAINT casefiles_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: coverage_by_language coverage_by_language_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coverage_by_language
    ADD CONSTRAINT coverage_by_language_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- Name: coverage_data coverage_data_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coverage_data
    ADD CONSTRAINT coverage_data_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- Name: evidences evidences_casefile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evidences
    ADD CONSTRAINT evidences_casefile_id_fkey FOREIGN KEY (casefile_id) REFERENCES public.casefiles(id) ON DELETE CASCADE;


--
-- Name: findings findings_casefile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.findings
    ADD CONSTRAINT findings_casefile_id_fkey FOREIGN KEY (casefile_id) REFERENCES public.casefiles(id) ON DELETE CASCADE;


--
-- Name: findings findings_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.findings
    ADD CONSTRAINT findings_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- Name: findings findings_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.findings
    ADD CONSTRAINT findings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);


--
-- Name: gavelspace_projects gavelspace_projects_gavelspace_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gavelspace_projects
    ADD CONSTRAINT gavelspace_projects_gavelspace_fkey FOREIGN KEY (tenant_id, gavelspace_name) REFERENCES public.gavelspaces(tenant_id, name) ON DELETE CASCADE;


--
-- Name: gavelspace_projects gavelspace_projects_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gavelspace_projects
    ADD CONSTRAINT gavelspace_projects_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: gavelspaces gavelspaces_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gavelspaces
    ADD CONSTRAINT gavelspaces_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: iam_api_tokens iam_api_tokens_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_api_tokens
    ADD CONSTRAINT iam_api_tokens_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: iam_api_tokens iam_api_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_api_tokens
    ADD CONSTRAINT iam_api_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.iam_users(id) ON DELETE CASCADE;


--
-- Name: iam_sessions iam_sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_sessions
    ADD CONSTRAINT iam_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.iam_users(id) ON DELETE CASCADE;


--
-- Name: iam_users iam_users_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_users
    ADD CONSTRAINT iam_users_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: new_code_coverage_data new_code_coverage_data_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.new_code_coverage_data
    ADD CONSTRAINT new_code_coverage_data_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- Name: pleadings pleadings_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pleadings
    ADD CONSTRAINT pleadings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: pleadings pleadings_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pleadings
    ADD CONSTRAINT pleadings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: project_baselines project_baselines_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_baselines
    ADD CONSTRAINT project_baselines_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: project_languages project_languages_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_languages
    ADD CONSTRAINT project_languages_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: project_quality_gate_rules project_quality_gate_rules_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_quality_gate_rules
    ADD CONSTRAINT project_quality_gate_rules_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: projects projects_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projects
    ADD CONSTRAINT projects_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.iam_tenants(id) ON DELETE CASCADE;


--
-- Name: rulings rulings_casefile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.rulings
    ADD CONSTRAINT rulings_casefile_id_fkey FOREIGN KEY (casefile_id) REFERENCES public.casefiles(id) ON DELETE CASCADE;


--
-- Name: source_blobs source_blobs_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.source_blobs
    ADD CONSTRAINT source_blobs_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: tool_execution_failures tool_execution_failures_evidence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tool_execution_failures
    ADD CONSTRAINT tool_execution_failures_evidence_id_fkey FOREIGN KEY (evidence_id) REFERENCES public.evidences(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


