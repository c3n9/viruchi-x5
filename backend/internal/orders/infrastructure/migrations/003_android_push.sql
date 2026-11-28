CREATE TABLE push_devices (
    id uuid PRIMARY KEY,
    actor_id uuid NOT NULL,
    token text NOT NULL UNIQUE,
    generation uuid NOT NULL UNIQUE,
    started_at timestamptz NOT NULL DEFAULT now(),
    refreshed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE push_deliveries (
    generation uuid NOT NULL REFERENCES push_devices(generation) ON DELETE CASCADE,
    notice_id text NOT NULL,
    occurred_at timestamptz NOT NULL,
    next_attempt timestamptz NOT NULL,
    attempts integer NOT NULL,
    delivered boolean NOT NULL DEFAULT false,
    PRIMARY KEY (generation, notice_id)
);
