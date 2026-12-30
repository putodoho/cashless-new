package handlers

import (
	"time"

	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// lockOrganizer lê o plano do organizador. A linha fica bloqueada até ao fim da transacção:
// mudar o plano espera pelo que já estava a ser feito.
func lockOrganizer(tx *gorm.DB, id uuid.UUID) (o models.Organizer, err error) {
	err = tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&o, "id = ?", id).Error
	return o, err
}

// hasPass diz se o utilizador é de um organizador com livre passe.
func hasPass(tx *gorm.DB, c *gin.Context) (bool, error) {
	u := middleware.User(c)
	if u.OrganizerID == nil || u.Role != models.RoleOrganizer {
		return false, nil
	}
	o, err := lockOrganizer(tx, *u.OrganizerID)
	return o.FreePass && o.Active, err
}

// needPlan exige que o organizador tenha gestão própria. O fim da anuidade não conta aqui:
// só impede eventos novos, para que os que estão a decorrer acabem normalmente.
func needPlan(tx *gorm.DB, org uuid.UUID) error {
	o, err := lockOrganizer(tx, org)
	if err == nil && !(o.SelfManaged && o.Active) {
		err = bad(403, "forbidden", "isto só é possível em gestão própria; fale com a Etickets")
	}
	return err
}

// needOwnPlan deixa passar a Etickets e os organizadores com gestão própria.
func needOwnPlan(tx *gorm.DB, c *gin.Context) error {
	if !isOrganizer(c) {
		return nil
	}
	return needPlan(tx, *middleware.User(c).OrganizerID)
}

// checkPlan recusa um evento novo, ou uma nova data de início, depois do fim da anuidade.
func checkPlan(tx *gorm.DB, c *gin.Context, startsAt time.Time) error {
	if !isOrganizer(c) {
		return nil
	}
	o, err := lockOrganizer(tx, *middleware.User(c).OrganizerID)
	if err == nil && o.SelfManaged && (time.Now().After(*o.PlanUntil) || startsAt.After(*o.PlanUntil)) {
		err = bad(409, "plan_expired", "a anuidade não cobre a data deste evento; renove-a com a Etickets")
	}
	return err
}

// needPass deixa passar a Etickets e os organizadores com livre passe.
func needPass(tx *gorm.DB, c *gin.Context) error {
	if !isOrganizer(c) {
		return nil
	}
	ok, err := hasPass(tx, c)
	if err == nil && !ok {
		err = bad(403, "forbidden", "isto é feito pela Etickets")
	}
	return err
}

// openWithPass activa o evento com as condições acordadas com o organizador.
func openWithPass(tx *gorm.DB, c *gin.Context, eventID uuid.UUID) error {
	if err := tx.Exec(`UPDATE events e SET status = 'active', review_note = '', self_managed = o.self_managed, commission_bp = o.commission_bp,
			refund_window_hours = o.refund_window_hours, fee_during_type = o.fee_during_type, fee_during_value = o.fee_during_value,
			fee_after_type = o.fee_after_type, fee_after_value = o.fee_after_value
		FROM organizers o WHERE o.id = e.organizer_id AND e.id = ?`, eventID).Error; err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM event_payment_methods WHERE event_id = ?", eventID).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO event_payment_methods (event_id, payment_method_id, for_recharge, for_refund)
		SELECT e.id, m.payment_method_id, m.for_recharge, m.for_refund FROM organizer_payment_methods m
		JOIN events e ON e.organizer_id = m.organizer_id WHERE e.id = ?`, eventID).Error; err != nil {
		return err
	}
	return services.Audit(tx, middleware.User(c).ID, "event.active", eventID.String(), gin.H{"free_pass": true})
}

// SetPass define o plano do organizador: normal, livre passe ou gestão própria.
// Os eventos já abertos não mudam.
func (h *Handler) SetPass(c *gin.Context) {
	var in struct {
		FreePass          *bool                           `json:"free_pass" binding:"required"`
		CommissionBP      *int64                          `json:"commission_bp" binding:"omitempty,min=0,max=10000"`
		RefundWindowHours *int                            `json:"refund_window_hours" binding:"omitempty,min=0,max=8760"`
		FeeDuringType     *string                         `json:"fee_during_type" binding:"omitempty,oneof=percent fixed"`
		FeeDuringValue    *int64                          `json:"fee_during_value" binding:"omitempty,min=0"`
		FeeAfterType      *string                         `json:"fee_after_type" binding:"omitempty,oneof=percent fixed"`
		FeeAfterValue     *int64                          `json:"fee_after_value" binding:"omitempty,min=0"`
		Methods           []models.OrganizerPaymentMethod `json:"payment_methods"`
		SelfManaged       bool                            `json:"self_managed"`
		PlanUntil         *time.Time                      `json:"plan_until"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	if in.SelfManaged && (!*in.FreePass || in.PlanUntil == nil) {
		respondError(c, bad(400, "missing", "a gestão própria inclui o livre passe e exige a data de fim da anuidade"))
		return
	}
	f := map[string]any{"free_pass": *in.FreePass, "self_managed": in.SelfManaged, "plan_until": nil}
	if in.SelfManaged {
		f["plan_until"] = *in.PlanUntil
	}
	if *in.FreePass {
		recharge, refund := false, false
		for _, m := range in.Methods {
			recharge, refund = recharge || m.ForRecharge, refund || m.ForRefund
		}
		if in.CommissionBP == nil || in.RefundWindowHours == nil || in.FeeDuringType == nil || in.FeeDuringValue == nil || in.FeeAfterType == nil || in.FeeAfterValue == nil {
			respondError(c, bad(400, "missing", "defina a comissão, as taxas e o prazo de devolução"))
			return
		}
		if !recharge || !refund {
			respondError(c, bad(400, "missing", "escolha pelo menos um método para recargas e um para devoluções"))
			return
		}
		set(f, "commission_bp", in.CommissionBP)
		set(f, "refund_window_hours", in.RefundWindowHours)
		set(f, "fee_during_type", in.FeeDuringType)
		set(f, "fee_during_value", in.FeeDuringValue)
		set(f, "fee_after_type", in.FeeAfterType)
		set(f, "fee_after_value", in.FeeAfterValue)
	}
	var o models.Organizer
	err := h.change(c, "organizer.free_pass", id.String, in, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id = ?", id).Error; err != nil {
			return err
		}
		if o.SelfManaged && !in.SelfManaged {
			var running int64
			if err := tx.Model(&models.Event{}).Where(`organizer_id = ? AND self_managed AND (status = 'active' OR
				(status = 'closed' AND closed_at + refund_window_hours * interval '1 hour' > now()))`, id).Count(&running).Error; err != nil {
				return err
			}
			if running > 0 {
				return bad(409, "events_running", "há eventos em gestão própria abertos ou com devoluções a decorrer; espere que terminem")
			}
		}
		if err := tx.Model(&models.Organizer{}).Where("id = ?", id).Updates(f).Error; err != nil {
			return err
		}
		if *in.FreePass {
			if err := tx.Exec("DELETE FROM organizer_payment_methods WHERE organizer_id = ?", id).Error; err != nil {
				return err
			}
			for _, m := range in.Methods {
				m.OrganizerID = id
				if err := tx.Create(&m).Error; err != nil {
					return err
				}
			}
		}
		o = models.Organizer{}
		return tx.Preload("PaymentMethods").First(&o, "id = ?", id).Error
	})
	send(c, 200, o, err)
}

// Me devolve o utilizador e o plano do seu organizador, para o painel mostrar só o que
// pode fazer. Cada operação volta a verificar.
func (h *Handler) Me(c *gin.Context) {
	u := middleware.User(c)
	out := struct {
		models.User
		FreePass    bool       `json:"free_pass"`
		SelfManaged bool       `json:"self_managed"`
		PlanUntil   *time.Time `json:"plan_until"`
		SeesMoney   bool       `json:"sees_money"`
	}{User: u, SeesMoney: u.OrganizerID == nil}
	var err error
	if u.OrganizerID != nil {
		var o models.Organizer
		if err = h.DB.First(&o, "id = ?", *u.OrganizerID).Error; err == nil {
			out.FreePass = o.FreePass && o.Active && u.Role == models.RoleOrganizer
			out.SelfManaged, out.PlanUntil = o.SelfManaged && o.Active, o.PlanUntil
			out.SeesMoney, err = hasOwnMoney(h.DB, o)
		}
	}
	send(c, 200, out, err)
}

// hasOwnMoney diz se o organizador tem, ou já teve, eventos com recargas suas.
func hasOwnMoney(db *gorm.DB, o models.Organizer) (bool, error) {
	if o.SelfManaged {
		return true, nil
	}
	var n int64
	err := db.Model(&models.Event{}).Where("organizer_id = ? AND self_managed", o.ID).Limit(1).Count(&n).Error
	return n > 0, err
}
