-- O organizador passa a gerir os seus eventos, bares, produtos e vendedores.

ALTER TABLE users DROP CONSTRAINT users_role_check, DROP CONSTRAINT users_check;
ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN ('admin','supervisor','recharge_operator','seller','organizer','organizer_viewer')),
    -- Vendedores podem ser de um organizador ou da Etickets; os outros perfis da Etickets nunca têm organizador.
    ADD CONSTRAINT users_organizer_check CHECK (CASE
        WHEN role IN ('organizer','organizer_viewer') THEN organizer_id IS NOT NULL
        WHEN role = 'seller' THEN true
        ELSE organizer_id IS NULL END);

ALTER TABLE events DROP CONSTRAINT events_status_check;
ALTER TABLE events
    ADD CONSTRAINT events_status_check CHECK (status IN ('draft','submitted','active','closed')),
    ADD COLUMN review_note text NOT NULL DEFAULT '',
    -- comissão da Etickets sobre as vendas, em pontos base: 500 = 5%
    ADD COLUMN commission_bp int NOT NULL DEFAULT 0 CHECK (commission_bp BETWEEN 0 AND 10000);

ALTER TABLE bars ADD COLUMN terminals_wanted int NOT NULL DEFAULT 0 CHECK (terminals_wanted BETWEEN 0 AND 100);
