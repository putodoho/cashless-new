-- Livre passe: um organizador de confiança abre eventos sem aprovação, com condições acordadas
-- antes, e distribui pelos seus bares os terminais que a Etickets lhe entregou.

ALTER TABLE organizers
    ADD COLUMN free_pass boolean NOT NULL DEFAULT false,
    ADD COLUMN commission_bp bigint NOT NULL DEFAULT 0 CHECK (commission_bp BETWEEN 0 AND 10000),
    ADD COLUMN refund_window_hours int NOT NULL DEFAULT 12 CHECK (refund_window_hours BETWEEN 0 AND 8760),
    ADD COLUMN fee_during_type text NOT NULL DEFAULT 'percent' CHECK (fee_during_type IN ('percent','fixed')),
    ADD COLUMN fee_during_value bigint NOT NULL DEFAULT 0 CHECK (fee_during_value >= 0),
    ADD COLUMN fee_after_type text NOT NULL DEFAULT 'percent' CHECK (fee_after_type IN ('percent','fixed')),
    ADD COLUMN fee_after_value bigint NOT NULL DEFAULT 0 CHECK (fee_after_value >= 0),
    ADD CONSTRAINT organizers_fee_percent CHECK ((fee_during_type <> 'percent' OR fee_during_value <= 10000)
        AND (fee_after_type <> 'percent' OR fee_after_value <= 10000));

CREATE TABLE organizer_payment_methods (
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    payment_method_id uuid NOT NULL REFERENCES payment_methods(id),
    for_recharge boolean NOT NULL DEFAULT false,
    for_refund boolean NOT NULL DEFAULT false,
    PRIMARY KEY (organizer_id, payment_method_id)
);

-- O terminal pertence, enquanto lá estiver, a um organizador; o bar e o evento têm de ser do mesmo.
ALTER TABLE terminals ADD COLUMN organizer_id uuid REFERENCES organizers(id);
UPDATE terminals t SET organizer_id = COALESCE(
    (SELECT b.organizer_id FROM bars b WHERE b.id = t.bar_id), (SELECT e.organizer_id FROM events e WHERE e.id = t.event_id));
ALTER TABLE terminals
    ADD CONSTRAINT terminals_organizer_check CHECK (organizer_id IS NOT NULL OR (bar_id IS NULL AND event_id IS NULL)),
    ADD CONSTRAINT terminals_bar_organizer_fkey FOREIGN KEY (bar_id, organizer_id) REFERENCES bars (id, organizer_id),
    ADD CONSTRAINT terminals_event_organizer_fkey FOREIGN KEY (event_id, organizer_id) REFERENCES events (id, organizer_id);
