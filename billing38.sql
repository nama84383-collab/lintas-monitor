CREATE TABLE IF NOT EXISTS public.lp_state(
 name text PRIMARY KEY, payload jsonb NOT NULL, updated timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.lp_images(
 id text PRIMARY KEY, data bytea NOT NULL
);
GRANT SELECT, INSERT, UPDATE ON public.lp_state TO lp_radpanel;
GRANT SELECT, INSERT ON public.lp_images TO lp_radpanel;
GRANT UPDATE(plan_name) ON public.lp_signup TO lp_radpanel;
