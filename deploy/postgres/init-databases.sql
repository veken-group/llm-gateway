-- Executed by the postgres:17.4-alpine entrypoint on first initialization.
-- The default database "closeai" is created by POSTGRES_DB=closeai.
-- Create a dedicated, logically isolated database for Bifrost OSS config_store
-- and logs_store so control-plane data and gateway tables never mix.

SELECT 'CREATE DATABASE bifrost WITH ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'bifrost')\gexec

COMMENT ON DATABASE closeai IS 'CloseAI control plane source of truth';
