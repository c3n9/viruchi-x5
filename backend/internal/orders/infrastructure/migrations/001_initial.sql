CREATE TABLE app_settings (
    key text PRIMARY KEY,
    value bytea NOT NULL
);

CREATE TABLE orders (
    id uuid PRIMARY KEY,
    customer_id uuid NOT NULL,
    recipient_id uuid NOT NULL,
    helper_id uuid,
    store_id uuid NOT NULL,
    status text NOT NULL CHECK (status IN ('draft','awaiting_payment','open','claimed','shopping',
        'bought','delivering','arrived','reviewing','accepted','completed','disputed','cancelled')),
    version integer NOT NULL CHECK (version > 0),
    window_end timestamptz NOT NULL,
    payment_id uuid,
    receipt_reference text,
    details jsonb NOT NULL,
    delivery jsonb NOT NULL
);

CREATE INDEX orders_customer_idx ON orders (customer_id, window_end);
CREATE INDEX orders_recipient_idx ON orders (recipient_id, window_end);
CREATE INDEX orders_helper_idx ON orders (helper_id, window_end);
CREATE INDEX orders_feed_idx ON orders (status, window_end);
CREATE UNIQUE INDEX orders_receipt_idx ON orders (lower(receipt_reference)) WHERE receipt_reference IS NOT NULL;

CREATE TABLE order_events (
    order_id uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    version integer NOT NULL CHECK (version > 0),
    action text NOT NULL,
    status text NOT NULL,
    at timestamptz NOT NULL,
    PRIMARY KEY (order_id, version)
);

CREATE TABLE order_evidence (
    order_id uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('receipt', 'delivery')),
    photo bytea NOT NULL CHECK (octet_length(photo) BETWEEN 1 AND 2097152),
    PRIMARY KEY (order_id, kind)
);

CREATE TABLE order_locations (
    order_id uuid PRIMARY KEY REFERENCES orders (id) ON DELETE CASCADE,
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    at timestamptz NOT NULL
);

CREATE TABLE payments (
    id uuid PRIMARY KEY,
    order_id uuid NOT NULL UNIQUE REFERENCES orders (id),
    amount bigint NOT NULL CHECK (amount > 0),
    currency text NOT NULL CHECK (currency = 'RUB'),
    status text NOT NULL CHECK (status IN ('pending','funded','settled','refunded','voided'))
);

ALTER TABLE orders ADD CONSTRAINT orders_payment_fk FOREIGN KEY (payment_id)
    REFERENCES payments (id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE request_log (
    actor_id uuid NOT NULL,
    resource_id uuid NOT NULL,
    action text NOT NULL,
    key text NOT NULL CHECK (length(key) BETWEEN 1 AND 128),
    result jsonb NOT NULL,
    PRIMARY KEY (actor_id, resource_id, action, key)
);

CREATE TABLE shelves (
    owner_id uuid PRIMARY KEY
);

CREATE TABLE shelf_items (
    shelf_id uuid NOT NULL REFERENCES shelves (owner_id),
    id uuid NOT NULL,
    name text NOT NULL,
    category text NOT NULL CHECK (category IN ('food','medicine')),
    status text NOT NULL CHECK (status IN ('unknown','in_stock','running_low','out_of_stock')),
    version integer NOT NULL CHECK (version > 0),
    updated_at timestamptz,
    author_id uuid,
    PRIMARY KEY (shelf_id, id)
);

CREATE UNIQUE INDEX shelf_item_name_idx ON shelf_items (shelf_id, category, lower(name));

CREATE TABLE shelf_shares (
    shelf_id uuid NOT NULL REFERENCES shelves (owner_id),
    member_id uuid NOT NULL CHECK (member_id <> shelf_id),
    food text NOT NULL CHECK (food IN ('','view','edit')),
    medicine text NOT NULL CHECK (medicine IN ('','view','edit')),
    CHECK (food <> '' OR medicine <> ''),
    PRIMARY KEY (shelf_id, member_id)
);

CREATE TABLE shelf_invitations (
    id uuid PRIMARY KEY,
    shelf_id uuid NOT NULL REFERENCES shelves (owner_id),
    member_id uuid NOT NULL CHECK (member_id <> shelf_id),
    food text NOT NULL CHECK (food IN ('','view','edit')),
    medicine text NOT NULL CHECK (medicine IN ('','view','edit')),
    expires_at timestamptz NOT NULL,
    CHECK (food <> '' OR medicine <> ''),
    UNIQUE (shelf_id, member_id)
);

CREATE TABLE notice_reads (
    actor_id uuid NOT NULL,
    notice_id text NOT NULL,
    PRIMARY KEY (actor_id, notice_id)
);
