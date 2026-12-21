-- Apply once in the FreeRADIUS 3 PostgreSQL database, after installing its standard schema.
CREATE TABLE IF NOT EXISTS lp_signup (
 username text PRIMARY KEY,
 customer_id text UNIQUE NOT NULL,
 plan_name text NOT NULL,
 ip text NOT NULL DEFAULT ''
);
