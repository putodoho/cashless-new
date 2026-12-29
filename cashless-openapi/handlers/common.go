package handlers

import (
	"errors"
	"log"
	"strconv"

	"cashless-system/config"
	"cashless-system/middleware"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Handler struct {
	DB      *gorm.DB
	Cfg     *config.Config
	Money   services.Money
	Limiter *middleware.Limiter
}

func bad(status int, code, msg string) error {
	return &services.Error{Status: status, Code: code, Message: msg}
}

func respondError(c *gin.Context, err error) {
	var e *services.Error
	switch {
	case errors.As(err, &e):
		c.JSON(e.Status, gin.H{"error": e.Message, "code": e.Code})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "registo não encontrado", "code": "not_found"})
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(409, gin.H{"error": "já existe um registo com estes dados", "code": "duplicate"})
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		c.JSON(400, gin.H{"error": "registo relacionado inexistente ou de outro organizador", "code": "invalid_relation"})
	case errors.Is(err, gorm.ErrCheckConstraintViolated):
		c.JSON(400, gin.H{"error": "valores inválidos", "code": "invalid_values"})
	default:
		log.Printf("ERRO %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(500, gin.H{"error": "erro interno", "code": "internal"})
	}
}

// send responde com v ou com o erro.
func send(c *gin.Context, status int, v any, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(status, v)
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(400, gin.H{"error": "dados inválidos: " + err.Error(), "code": "invalid_body"})
		return false
	}
	return true
}

func paramID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		c.JSON(400, gin.H{"error": "ID inválido", "code": "invalid_id"})
		return uuid.Nil, false
	}
	return id, true
}

// own limita a consulta aos dados do organizador do utilizador. Qualquer utilizador
// ligado a um organizador fica limitado, seja qual for o perfil. A Etickets vê tudo.
func own(c *gin.Context, q *gorm.DB, column string) *gorm.DB {
	if org := middleware.User(c).OrganizerID; org != nil {
		return q.Where(column+" = ?", *org)
	}
	return q
}

// scope é own mais o filtro ?organizer_id=, que só tem efeito para a Etickets.
func scope(c *gin.Context, q *gorm.DB, column string) (*gorm.DB, error) {
	if middleware.User(c).OrganizerID != nil {
		return own(c, q, column), nil
	}
	return filter(c, q, "organizer_id", column)
}

// ownerOf devolve o organizador do registo a criar. Um organizador nunca escolhe este valor.
func ownerOf(c *gin.Context, asked *uuid.UUID) (uuid.UUID, error) {
	if org := middleware.User(c).OrganizerID; org != nil {
		return *org, nil
	}
	if asked == nil {
		return uuid.Nil, bad(400, "missing", "organizer_id é obrigatório")
	}
	return *asked, nil
}

func isOrganizer(c *gin.Context) bool { return middleware.User(c).OrganizerID != nil }

func filter(c *gin.Context, q *gorm.DB, param, column string) (*gorm.DB, error) {
	s := c.Query(param)
	if s == "" {
		return q, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, bad(400, "invalid_id", param+" inválido")
	}
	return q.Where(column+" = ?", id), nil
}

func page(c *gin.Context) (limit, offset int) {
	limit, _ = strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	p, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if p < 1 || p > 1000000 {
		p = 1
	}
	return limit, (p - 1) * limit
}

// change executa uma alteração administrativa e a sua auditoria em conjunto.
func (h *Handler) change(c *gin.Context, action string, entity func() string, details any, fn func(tx *gorm.DB) error) error {
	return h.DB.Transaction(func(tx *gorm.DB) error {
		if err := fn(tx); err != nil {
			return err
		}
		return services.Audit(tx, middleware.User(c).ID, action, entity(), details)
	})
}

// update altera uma linha existente e devolve-a actualizada. Um organizador só chega às
// suas linhas; check corre na mesma transacção, com a linha já bloqueada.
func update[T any](h *Handler, c *gin.Context, action string, fields map[string]any, check ...func(tx *gorm.DB, row T) error) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	if len(fields) == 0 {
		respondError(c, bad(400, "empty", "nada para alterar"))
		return
	}
	var row T
	err := h.change(c, action, id.String, fields, func(tx *gorm.DB) error {
		if err := own(c, tx, "organizer_id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error; err != nil {
			return err
		}
		for _, f := range check {
			if err := f(tx, row); err != nil {
				return err
			}
		}
		if err := tx.Model(new(T)).Where("id = ?", id).Updates(fields).Error; err != nil {
			return err
		}
		row = *new(T)
		return tx.First(&row, "id = ?", id).Error
	})
	send(c, 200, row, err)
}

func set[T any](m map[string]any, key string, v *T) {
	if v != nil {
		m[key] = *v
	}
}
