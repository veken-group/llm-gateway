-- Executed by the postgres:17.4-alpine entrypoint on first initialization.
-- The default database is created by POSTGRES_DB (default: llm_gateway).
-- Create a dedicated, logically isolated database for Bifrost OSS config_store
-- and logs_store so control-plane data and gateway tables never mix.

SELECT 'CREATE DATABASE bifrost WITH ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'bifrost')\gexec

SELECT format('COMMENT ON DATABASE %I IS %L', current_database(), 'llm-gateway control plane source of truth')\gexec
