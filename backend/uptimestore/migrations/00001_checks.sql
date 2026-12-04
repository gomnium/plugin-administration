CREATE TABLE public.gomnium_uptime_checks (
    id uuid PRIMARY KEY,
    revision uuid NOT NULL,
    definition jsonb NOT NULL,
    name text GENERATED ALWAYS AS (definition->>'Name') STORED UNIQUE NOT NULL,
    kind text GENERATED ALWAYS AS (definition->>'Kind') STORED NOT NULL
);
CREATE TABLE public.gomnium_uptime_state (
    id integer PRIMARY KEY CHECK (id = 1),
    revision uuid NOT NULL
);
