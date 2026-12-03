\set ON_ERROR_STOP on
\set ECHO none
\set QUIET on

\if :{?runtime_password}
\else
DO $$ BEGIN RAISE EXCEPTION 'runtime_password is required'; END $$;
\endif

BEGIN;
SET LOCAL lock_timeout = '5s';

DO $$
BEGIN
    IF current_user <> 'dujiao' OR current_database() <> 'dujiao_next' THEN
        RAISE EXCEPTION 'Expected maintenance role dujiao and database dujiao_next';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'dujiao_runtime') THEN
        RAISE EXCEPTION 'Runtime role already exists';
    END IF;
END
$$;

SET LOCAL log_statement = 'none';
SET LOCAL log_min_error_statement = 'panic';
CREATE ROLE dujiao_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS PASSWORD :'runtime_password';
GRANT CONNECT ON DATABASE dujiao_next TO dujiao_runtime;
GRANT USAGE, CREATE ON SCHEMA public TO dujiao_runtime;

DO $$
DECLARE
    object record;
BEGIN
    FOR object IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p')
          AND c.relowner = 'dujiao'::regrole
          AND NOT EXISTS (
              SELECT 1 FROM pg_depend d
              WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
                AND d.refclassid = 'pg_extension'::regclass AND d.deptype = 'e'
          )
        ORDER BY c.relname
    LOOP
        EXECUTE format('ALTER TABLE public.%I OWNER TO dujiao_runtime', object.relname);
    END LOOP;

    FOR object IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind = 'S'
          AND c.relowner = 'dujiao'::regrole
          AND NOT EXISTS (
              SELECT 1 FROM pg_depend d
              WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
                AND ((d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i'))
                     OR (d.refclassid = 'pg_extension'::regclass AND d.deptype = 'e'))
          )
        ORDER BY c.relname
    LOOP
        EXECUTE format('ALTER SEQUENCE public.%I OWNER TO dujiao_runtime', object.relname);
    END LOOP;
END
$$;

COMMIT;
\unset runtime_password
