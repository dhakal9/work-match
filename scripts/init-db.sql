-- Docker entrypoint init script — runs automatically on first container start
-- This simply calls the main schema file
\i /docker-entrypoint-initdb.d/schema.sql
