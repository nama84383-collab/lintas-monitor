CREATE TABLE IF NOT EXISTS public.lp_traffic (
 router text NOT NULL, at timestamptz NOT NULL, ports jsonb NOT NULL,
 PRIMARY KEY(router, at)
);
CREATE INDEX IF NOT EXISTS lp_traffic_time ON public.lp_traffic(at);
GRANT SELECT,INSERT,DELETE ON public.lp_traffic TO lp_radpanel;
