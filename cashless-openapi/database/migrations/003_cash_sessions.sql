-- Caixa: cada operador de recargas abre com um troco, trabalha e fecha com o dinheiro contado.

-- Existe sempre exactamente um método que é dinheiro vivo: é nele que entra o troco inicial.
ALTER TABLE payment_methods ADD COLUMN is_cash boolean NOT NULL DEFAULT false;
UPDATE payment_methods SET is_cash = true WHERE id = (SELECT id FROM payment_methods WHERE lower(trim(name)) = 'dinheiro' ORDER BY active DESC, id LIMIT 1);
INSERT INTO payment_methods (name, is_cash) SELECT 'Dinheiro', true WHERE NOT EXISTS (SELECT 1 FROM payment_methods WHERE is_cash);
CREATE UNIQUE INDEX payment_methods_one_cash ON payment_methods (is_cash) WHERE is_cash;

CREATE TABLE cash_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    terminal_id uuid NOT NULL REFERENCES terminals(id),
    operator_id uuid NOT NULL REFERENCES users(id),
    event_id uuid NOT NULL REFERENCES events(id),
    opening_cents bigint NOT NULL CHECK (opening_cents >= 0),
    idempotency_key uuid NOT NULL,
    opened_at timestamptz NOT NULL DEFAULT now(),
    closed_at timestamptz,
    closed_by uuid REFERENCES users(id),
    close_note text NOT NULL DEFAULT '',
    review_note text NOT NULL DEFAULT '',
    reviewed_by uuid REFERENCES users(id),
    reviewed_at timestamptz,
    CHECK ((closed_at IS NULL) = (closed_by IS NULL)),
    UNIQUE (terminal_id, idempotency_key),
    UNIQUE (id, terminal_id, operator_id, event_id)
);
-- Uma caixa aberta por terminal e por operador.
CREATE UNIQUE INDEX cash_sessions_open_terminal ON cash_sessions (terminal_id) WHERE closed_at IS NULL;
CREATE UNIQUE INDEX cash_sessions_open_operator ON cash_sessions (operator_id) WHERE closed_at IS NULL;
CREATE INDEX cash_sessions_event ON cash_sessions (event_id, opened_at DESC);

CREATE TABLE cash_counts (
    cash_session_id uuid NOT NULL REFERENCES cash_sessions(id),
    payment_method_id uuid NOT NULL REFERENCES payment_methods(id),
    expected_cents bigint NOT NULL,
    counted_cents bigint NOT NULL,
    PRIMARY KEY (cash_session_id, payment_method_id)
);
CREATE TRIGGER cash_counts_immutable BEFORE UPDATE OR DELETE ON cash_counts FOR EACH ROW EXECUTE FUNCTION forbid_change();

-- Uma caixa só muda uma vez, ao fechar. Depois só aceita a observação da revisão.
CREATE FUNCTION protect_cash_session() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'as caixas não podem ser apagadas';
    END IF;
    IF (NEW.id, NEW.terminal_id, NEW.operator_id, NEW.event_id, NEW.opening_cents, NEW.idempotency_key, NEW.opened_at)
        IS DISTINCT FROM (OLD.id, OLD.terminal_id, OLD.operator_id, OLD.event_id, OLD.opening_cents, OLD.idempotency_key, OLD.opened_at)
       OR (OLD.closed_at IS NOT NULL AND (NEW.closed_at, NEW.closed_by, NEW.close_note)
        IS DISTINCT FROM (OLD.closed_at, OLD.closed_by, OLD.close_note)) THEN
        RAISE EXCEPTION 'os dados da caixa não podem ser alterados';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER cash_sessions_protected BEFORE UPDATE OR DELETE ON cash_sessions FOR EACH ROW EXECUTE FUNCTION protect_cash_session();

ALTER TABLE transactions
    ADD COLUMN cash_session_id uuid,
    -- O movimento pertence à caixa do mesmo terminal, operador e evento.
    ADD CONSTRAINT transactions_cash_session_fkey FOREIGN KEY (cash_session_id, terminal_id, operator_id, event_id)
        REFERENCES cash_sessions (id, terminal_id, operator_id, event_id),
    -- NOT VALID: vale para todos os movimentos novos; os anteriores às caixas ficam como estão.
    ADD CONSTRAINT transactions_cash_required CHECK (type NOT IN ('recharge','refund') OR cash_session_id IS NOT NULL) NOT VALID;
CREATE INDEX transactions_cash_session ON transactions (cash_session_id) WHERE cash_session_id IS NOT NULL;
