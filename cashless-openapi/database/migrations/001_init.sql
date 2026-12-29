-- Valores monetários são sempre inteiros em centavos (1 MZN = 100).

CREATE TABLE organizers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL UNIQUE,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id uuid REFERENCES organizers(id),
    username text NOT NULL,
    name text NOT NULL DEFAULT '',
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin','supervisor','recharge_operator','seller','organizer')),
    active boolean NOT NULL DEFAULT true,
    token_version int NOT NULL DEFAULT 1,
    pin_hash text,
    pin_attempts int NOT NULL DEFAULT 0,
    pin_locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((role = 'organizer') = (organizer_id IS NOT NULL))
);
CREATE UNIQUE INDEX users_username_key ON users (lower(username));

CREATE TABLE events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    name text NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','closed')),
    closed_at timestamptz,
    max_recharge_cents bigint NOT NULL CHECK (max_recharge_cents > 0),
    refund_window_hours int NOT NULL CHECK (refund_window_hours >= 0),
    fee_during_type text NOT NULL CHECK (fee_during_type IN ('percent','fixed')),
    fee_during_value bigint NOT NULL CHECK (fee_during_value >= 0),
    fee_after_type text NOT NULL CHECK (fee_after_type IN ('percent','fixed')),
    fee_after_value bigint NOT NULL CHECK (fee_after_value >= 0),
    pin_threshold_cents bigint NOT NULL CHECK (pin_threshold_cents >= 0),
    no_pin_daily_limit_cents bigint NOT NULL CHECK (no_pin_daily_limit_cents >= 0),
    cancel_approval_cents bigint NOT NULL CHECK (cancel_approval_cents >= 0),
    cancel_approval_minutes int NOT NULL CHECK (cancel_approval_minutes >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CHECK ((status = 'closed') = (closed_at IS NOT NULL)),
    -- percentagens em pontos base: 1000 = 10%
    CHECK (fee_during_type <> 'percent' OR fee_during_value <= 10000),
    CHECK (fee_after_type <> 'percent' OR fee_after_value <= 10000),
    UNIQUE (id, organizer_id)
);

CREATE TABLE products (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    category text NOT NULL DEFAULT '',
    image_url text NOT NULL DEFAULT '',
    price_cents bigint NOT NULL CHECK (price_cents > 0 AND price_cents <= 1000000000),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, organizer_id)
);

-- As chaves compostas impedem misturar dados de organizadores diferentes.
CREATE TABLE bars (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    event_id uuid,
    name text NOT NULL,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, organizer_id),
    FOREIGN KEY (event_id, organizer_id) REFERENCES events (id, organizer_id)
);

CREATE TABLE bar_products (
    bar_id uuid NOT NULL,
    product_id uuid NOT NULL,
    organizer_id uuid NOT NULL,
    price_cents bigint CHECK (price_cents > 0 AND price_cents <= 1000000000), -- NULL = preço do catálogo
    active boolean NOT NULL DEFAULT true,
    PRIMARY KEY (bar_id, product_id),
    FOREIGN KEY (bar_id, organizer_id) REFERENCES bars (id, organizer_id),
    FOREIGN KEY (product_id, organizer_id) REFERENCES products (id, organizer_id)
);

CREATE TABLE bar_users (
    bar_id uuid NOT NULL REFERENCES bars(id),
    user_id uuid NOT NULL REFERENCES users(id),
    PRIMARY KEY (bar_id, user_id)
);

CREATE TABLE terminals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    type text NOT NULL CHECK (type IN ('sales','recharge')),
    bar_id uuid REFERENCES bars(id),
    event_id uuid REFERENCES events(id),
    active boolean NOT NULL DEFAULT true,
    key_hash text UNIQUE,
    activation_hash text UNIQUE,
    activation_expires_at timestamptz,
    last_seen_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- terminal de venda recebe o evento através do bar
    CHECK ((type = 'sales' AND event_id IS NULL) OR (type = 'recharge' AND bar_id IS NULL))
);

CREATE TABLE cards (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    card_number text NOT NULL UNIQUE,
    qr_code text NOT NULL UNIQUE,
    nfc_uid text UNIQUE,
    technology text NOT NULL DEFAULT 'mifare_classic_1k',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked')),
    pin_hash text,
    pin_attempts int NOT NULL DEFAULT 0,
    pin_locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE wallets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    card_id uuid NOT NULL REFERENCES cards(id),
    event_id uuid NOT NULL REFERENCES events(id),
    balance_cents bigint NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (card_id, event_id),
    UNIQUE (id, event_id)
);

CREATE TABLE payment_methods (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL UNIQUE,
    requires_reference boolean NOT NULL DEFAULT false,
    active boolean NOT NULL DEFAULT true
);

CREATE TABLE event_payment_methods (
    event_id uuid NOT NULL REFERENCES events(id),
    payment_method_id uuid NOT NULL REFERENCES payment_methods(id),
    for_recharge boolean NOT NULL DEFAULT false,
    for_refund boolean NOT NULL DEFAULT false,
    PRIMARY KEY (event_id, payment_method_id)
);

CREATE TABLE transactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    type text NOT NULL CHECK (type IN ('recharge','purchase','refund','reversal')),
    wallet_id uuid NOT NULL,
    event_id uuid NOT NULL,
    bar_id uuid REFERENCES bars(id),
    terminal_id uuid NOT NULL REFERENCES terminals(id),
    operator_id uuid NOT NULL REFERENCES users(id),
    approved_by uuid REFERENCES users(id),
    amount_cents bigint NOT NULL CHECK (amount_cents > 0),
    delta_cents bigint NOT NULL,
    balance_after_cents bigint NOT NULL CHECK (balance_after_cents >= 0),
    fee_cents bigint NOT NULL DEFAULT 0 CHECK (fee_cents >= 0 AND fee_cents <= amount_cents),
    payment_method_id uuid REFERENCES payment_methods(id),
    reference text NOT NULL DEFAULT '',
    identified_by text NOT NULL CHECK (identified_by IN ('nfc','qr','number','transaction')),
    pin_verified boolean NOT NULL DEFAULT false,
    reason text NOT NULL DEFAULT '',
    reverses_id uuid UNIQUE REFERENCES transactions(id),
    idempotency_key uuid NOT NULL,
    request_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (terminal_id, idempotency_key),
    FOREIGN KEY (wallet_id, event_id) REFERENCES wallets (id, event_id),
    CHECK (abs(delta_cents) = amount_cents),
    CHECK (type <> 'recharge' OR delta_cents > 0),
    CHECK (type NOT IN ('purchase','refund') OR delta_cents < 0),
    CHECK ((type = 'reversal') = (reverses_id IS NOT NULL)),
    CHECK (type <> 'purchase' OR bar_id IS NOT NULL)
);
CREATE INDEX transactions_wallet_idx ON transactions (wallet_id, created_at DESC);
CREATE INDEX transactions_event_idx ON transactions (event_id, created_at DESC);

CREATE TABLE transaction_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id uuid NOT NULL REFERENCES transactions(id),
    product_id uuid NOT NULL REFERENCES products(id),
    product_name text NOT NULL,
    quantity int NOT NULL CHECK (quantity > 0),
    unit_price_cents bigint NOT NULL CHECK (unit_price_cents > 0),
    total_cents bigint NOT NULL,
    CHECK (total_cents = quantity * unit_price_cents)
);
CREATE INDEX transaction_items_tx_idx ON transaction_items (transaction_id);

CREATE TABLE audit_logs (
    id bigserial PRIMARY KEY,
    user_id uuid REFERENCES users(id),
    action text NOT NULL,
    entity_id text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- O histórico financeiro e a auditoria só aceitam novas linhas.
CREATE FUNCTION forbid_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'registos de % não podem ser alterados nem apagados', TG_TABLE_NAME;
END $$;
CREATE TRIGGER transactions_immutable BEFORE UPDATE OR DELETE ON transactions FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER transaction_items_immutable BEFORE UPDATE OR DELETE ON transaction_items FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER audit_logs_immutable BEFORE UPDATE OR DELETE ON audit_logs FOR EACH ROW EXECUTE FUNCTION forbid_change();
