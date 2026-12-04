CREATE TABLE public.gomnium_translation_provider (
    id integer PRIMARY KEY CHECK (id = 1),
    provider text NOT NULL,
    endpoint text NOT NULL,
    username text NOT NULL,
    password text NOT NULL,
    api_key text NOT NULL
);
