\set ON_ERROR_STOP on
\set ECHO none
\set QUIET on

BEGIN;
SET LOCAL lock_timeout = '5s';

DO $$
BEGIN
    IF current_user <> 'dujiao' OR current_database() <> 'dujiao_next' THEN
        RAISE EXCEPTION 'Expected maintenance role dujiao and database dujiao_next';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'dujiao_runtime') THEN
        RAISE EXCEPTION 'Runtime role does not exist';
    END IF;
END
$$;

ALTER ROLE dujiao_runtime NOLOGIN;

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
          AND c.relowner = 'dujiao_runtime'::regrole
          AND NOT EXISTS (
              SELECT 1 FROM pg_depend d
              WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
                AND d.refclassid = 'pg_extension'::regclass AND d.deptype = 'e'
          )
        ORDER BY c.relname
    LOOP
        EXECUTE format('ALTER TABLE public.%I OWNER TO dujiao', object.relname);
    END LOOP;

    FOR object IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind = 'S'
          AND c.relowner = 'dujiao_runtime'::regrole
          AND NOT EXISTS (
              SELECT 1 FROM pg_depend d
              WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
                AND ((d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i'))
                     OR (d.refclassid = 'pg_extension'::regclass AND d.deptype = 'e'))
          )
        ORDER BY c.relname
    LOOP
        EXECUTE format('ALTER SEQUENCE public.%I OWNER TO dujiao', object.relname);
    END LOOP;
END
$$;

REVOKE USAGE, CREATE ON SCHEMA public FROM dujiao_runtime;
REVOKE CONNECT ON DATABASE dujiao_next FROM dujiao_runtime;
DROP ROLE dujiao_runtime;

COMMIT;
