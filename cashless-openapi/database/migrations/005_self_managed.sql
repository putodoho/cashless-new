-- Gestão própria: um organizador que paga uma anuidade faz ele mesmo as recargas e devoluções,
-- com a sua equipa, e fica com o dinheiro. Junta-se ao livre passe.

ALTER TABLE organizers
    ADD COLUMN self_managed boolean NOT NULL DEFAULT false,
    ADD COLUMN plan_until timestamptz,
    ADD CONSTRAINT organizers_self_managed_check CHECK (NOT self_managed OR (free_pass AND plan_until IS NOT NULL));

-- Cada evento guarda o plano com que abriu: mudar o plano do organizador não muda quem
-- responde pelo dinheiro de um evento já aberto.
ALTER TABLE events ADD COLUMN self_managed boolean NOT NULL DEFAULT false;

CREATE FUNCTION protect_event_plan() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status IN ('active','closed') AND NEW.self_managed <> OLD.self_managed THEN
        RAISE EXCEPTION 'o plano de um evento já aberto não pode mudar';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER events_plan_protected BEFORE UPDATE ON events FOR EACH ROW EXECUTE FUNCTION protect_event_plan();

-- Operadores de recarga e supervisores passam a poder ser de um organizador.
ALTER TABLE users DROP CONSTRAINT users_organizer_check;
ALTER TABLE users ADD CONSTRAINT users_organizer_check CHECK (CASE
    WHEN role IN ('organizer','organizer_viewer') THEN organizer_id IS NOT NULL
    WHEN role = 'admin' THEN organizer_id IS NULL
    ELSE true END);
