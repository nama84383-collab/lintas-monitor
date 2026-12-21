-- Apply once in the FreeRADIUS 3 PostgreSQL database, after installing its standard schema.
CREATE TABLE IF NOT EXISTS lp_signup (
 username text PRIMARY KEY,
 customer_id text UNIQUE NOT NULL,
 plan_name text NOT NULL,
 ip text NOT NULL DEFAULT ''
);

-- Track only isolates owned by billing. A zero pending ID means no pending Disconnect.
CREATE TABLE IF NOT EXISTS lp_access (
 customer_id text PRIMARY KEY REFERENCES lp_signup(customer_id),
 isolated boolean NOT NULL,
 pending bigint NOT NULL DEFAULT 0,
 changed timestamptz NOT NULL DEFAULT now()
);
