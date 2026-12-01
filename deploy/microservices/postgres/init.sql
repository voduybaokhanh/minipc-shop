-- Runs once on first Postgres start, as the owner role "minipc".
-- One database + one login role per service. Each role owns only its own database and
-- PUBLIC cannot connect, so a cross-service query fails at the database.
-- Passwords are set by 10-roles.sh from PG_APP_PASSWORD.

\set ON_ERROR_STOP on

CREATE ROLE catalog      LOGIN;
CREATE ROLE inventory    LOGIN;
CREATE ROLE "order"      LOGIN;
CREATE ROLE payment      LOGIN;
CREATE ROLE notification LOGIN;

CREATE DATABASE catalog      OWNER catalog;
CREATE DATABASE inventory    OWNER inventory;
CREATE DATABASE "order"      OWNER "order";
CREATE DATABASE payment      OWNER payment;
CREATE DATABASE notification OWNER notification;

REVOKE CONNECT ON DATABASE catalog, inventory, "order", payment, notification FROM PUBLIC;
