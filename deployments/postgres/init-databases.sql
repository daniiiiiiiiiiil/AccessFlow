-- One PostgreSQL instance, one logical database per owning service.
-- The image executes this only on a fresh volume; existing deployments must
-- create the databases once (see docs/DEPLOYMENT.md).
CREATE DATABASE accessflow_request OWNER access;
CREATE DATABASE accessflow_integration OWNER access;
CREATE DATABASE accessflow_notification OWNER access;
