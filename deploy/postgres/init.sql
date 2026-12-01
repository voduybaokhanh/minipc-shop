-- Runs once on first Postgres start (docker-entrypoint-initdb.d), as the owner role "minipc".
-- One schema + one login role per module. A module's role can only touch its own schema,
-- so cross-schema access fails at the database, not just in code review.
-- Passwords for the *_app roles are set by 10-roles.sh from PG_APP_PASSWORD.

\set ON_ERROR_STOP on

DO $$
DECLARE m text;
BEGIN
  FOREACH m IN ARRAY ARRAY['catalog','inventory','payment','notification','order'] LOOP
    EXECUTE format('CREATE SCHEMA IF NOT EXISTS %I', m);
    EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', m);
    EXECUTE format('CREATE ROLE %I LOGIN', m || '_app');
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', m, m || '_app');
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I', m, m || '_app');
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT USAGE, SELECT ON SEQUENCES TO %I', m, m || '_app');
  END LOOP;
END $$;
