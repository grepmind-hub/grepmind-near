CREATE TABLE app_home_configuration (
    id uuid PRIMARY KEY CHECK (id = 'a6b4ffbb-3f61-414b-96bf-77229724c68a'),
    revision bigint NOT NULL DEFAULT 0,
    draft jsonb NOT NULL,
    published jsonb,
    previous jsonb
);
