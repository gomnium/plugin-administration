ALTER TABLE public.gomnium_uptime_checks ADD COLUMN last_probe jsonb;
CREATE TABLE public.gomnium_uptime_acknowledgements (
    check_id uuid NOT NULL REFERENCES public.gomnium_uptime_checks(id) ON DELETE CASCADE,
    user_id uuid NOT NULL,
    incident text NOT NULL,
    PRIMARY KEY (check_id,user_id)
);
