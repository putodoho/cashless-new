package handlers

import (
	"errors"
	"strings"

	"cashless-system/config"
	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func hashPassword(p string) (string, error) {
	if len(p) < 8 || len(p) > 72 {
		return "", bad(400, "weak_password", "a password deve ter entre 8 e 72 caracteres")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

// EnsureAdmin cria o primeiro administrador quando ainda não há utilizadores.
func EnsureAdmin(db *gorm.DB, cfg *config.Config) (created bool, err error) {
	var n int64
	if err := db.Model(&models.User{}).Count(&n).Error; err != nil || n > 0 {
		return false, err
	}
	if cfg.AdminUsername == "" || len(cfg.AdminPassword) < 12 {
		return false, bad(500, "no_admin", "não há utilizadores: defina ADMIN_USERNAME e ADMIN_PASSWORD (mínimo 12 caracteres) para criar o primeiro administrador")
	}
	hash, err := hashPassword(cfg.AdminPassword)
	if err != nil {
		return false, err
	}
	return true, db.Create(&models.User{Username: cfg.AdminUsername, Name: "Administrador",
		PasswordHash: hash, Role: models.RoleAdmin, Active: true, TokenVersion: 1}).Error
}

// Usado quando o username não existe, para o tempo de resposta não o revelar.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte(services.RandomHex(16)), bcrypt.DefaultCost)

func (h *Handler) Login(c *gin.Context) {
	var in struct {
		Username string `json:"username" binding:"required,max=100"`
		Password string `json:"password" binding:"required,max=200"`
	}
	if !bind(c, &in) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	key := "login:" + c.ClientIP() + ":" + name
	if !h.Limiter.Take(key) {
		respondError(c, bad(429, "too_many_attempts", "demasiadas tentativas; tente dentro de 15 minutos"))
		return
	}
	var users []models.User
	if err := h.DB.Where("lower(username) = ? AND active", name).Limit(1).Find(&users).Error; err != nil {
		respondError(c, err)
		return
	}
	hash := dummyHash
	if len(users) == 1 {
		hash = []byte(users[0].PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || len(users) == 0 {
		respondError(c, bad(401, "invalid_credentials", "credenciais inválidas"))
		return
	}
	h.Limiter.Reset(key)
	token, err := middleware.GenerateToken(users[0], h.Cfg)
	send(c, 200, gin.H{"token": token, "user": users[0]}, err)
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var in struct {
		Current string `json:"current_password" binding:"required"`
		New     string `json:"new_password" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	u := middleware.User(c)
	key := "pass:" + u.ID.String()
	if !h.Limiter.Take(key) {
		respondError(c, bad(429, "too_many_attempts", "demasiadas tentativas; tente dentro de 15 minutos"))
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Current)) != nil {
		respondError(c, bad(403, "invalid_credentials", "password actual incorrecta"))
		return
	}
	hash, err := hashPassword(in.New)
	if err == nil {
		err = h.change(c, "user.password_changed", u.ID.String, gin.H{}, func(tx *gorm.DB) error {
			return tx.Exec("UPDATE users SET password_hash = ?, token_version = token_version + 1 WHERE id = ?", hash, u.ID).Error
		})
	}
	if err == nil {
		h.Limiter.Reset(key)
	}
	send(c, 200, gin.H{"message": "password alterada; inicie sessão novamente"}, err)
}

func (h *Handler) ListUsers(c *gin.Context) {
	users := []models.User{}
	q := own(c, h.DB.Order("username"), "organizer_id")
	if r := c.Query("role"); r != "" {
		q = q.Where("role = ?", r)
	}
	err := q.Find(&users).Error
	send(c, 200, gin.H{"users": users}, err)
}

// moneyTeam são os perfis que mexem em dinheiro: num organizador, só com gestão própria.
func moneyTeam(role string) bool {
	return role == models.RoleRecharge || role == models.RoleSuper
}

// managedByOrganizer diz que perfis um organizador pode alterar. Os da sua equipa de recargas
// continua a poder desactivar mesmo depois de acabar a gestão própria.
func managedByOrganizer(role string) bool {
	return role == models.RoleSeller || role == models.RoleViewer || moneyTeam(role)
}

func (h *Handler) CreateUser(c *gin.Context) {
	var in struct {
		Username    string     `json:"username" binding:"required,min=3,max=50"`
		Name        string     `json:"name" binding:"max=100"`
		Password    string     `json:"password" binding:"required"`
		Role        string     `json:"role" binding:"required,oneof=admin supervisor recharge_operator seller organizer organizer_viewer"`
		OrganizerID *uuid.UUID `json:"organizer_id"`
		PIN         string     `json:"pin"`
	}
	if !bind(c, &in) {
		return
	}
	if org := middleware.User(c).OrganizerID; org != nil {
		if !managedByOrganizer(in.Role) || (in.PIN != "" && in.Role != models.RoleSuper) {
			respondError(c, bad(403, "forbidden", "não pode criar utilizadores com este perfil"))
			return
		}
		in.OrganizerID = org
	}
	needs := in.Role == models.RoleOrganizer || in.Role == models.RoleViewer
	if (needs && in.OrganizerID == nil) || (in.Role == models.RoleAdmin && in.OrganizerID != nil) {
		respondError(c, bad(400, "organizer_required", "organizer_id é obrigatório para organizadores e não se aplica a administradores"))
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		respondError(c, err)
		return
	}
	u := models.User{Username: strings.TrimSpace(in.Username), Name: in.Name, PasswordHash: hash, Role: in.Role,
		OrganizerID: in.OrganizerID, Active: true, TokenVersion: 1}
	if in.PIN != "" {
		pin, err := services.HashPIN(in.PIN)
		if err != nil {
			respondError(c, err)
			return
		}
		u.PinHash = &pin
	}
	err = h.change(c, "user.created", func() string { return u.ID.String() },
		gin.H{"username": u.Username, "role": u.Role}, func(tx *gorm.DB) error {
			if moneyTeam(u.Role) && u.OrganizerID != nil {
				if err := needPlan(tx, *u.OrganizerID); err != nil {
					return err
				}
			}
			return tx.Create(&u).Error
		})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = bad(409, "username_taken", "esse nome de utilizador já existe; escolha outro")
	}
	send(c, 201, u, err)
}

func (h *Handler) UpdateUser(c *gin.Context) {
	var in struct {
		Name     *string `json:"name" binding:"omitempty,max=100"`
		Active   *bool   `json:"active"`
		Password *string `json:"password"`
		PIN      *string `json:"pin"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	if in.Active != nil && !*in.Active && id == middleware.User(c).ID {
		respondError(c, bad(400, "self_disable", "não pode desactivar a sua própria conta"))
		return
	}
	f, changed := map[string]any{}, []string{}
	set(f, "name", in.Name)
	set(f, "active", in.Active)
	if in.Password != nil {
		hash, err := hashPassword(*in.Password)
		if err != nil {
			respondError(c, err)
			return
		}
		f["password_hash"] = hash
		f["token_version"] = gorm.Expr("token_version + 1")
	}
	if in.PIN != nil {
		hash, err := services.HashPIN(*in.PIN)
		if err != nil {
			respondError(c, err)
			return
		}
		f["pin_hash"], f["pin_attempts"], f["pin_locked_until"] = hash, 0, nil
	}
	if len(f) == 0 {
		respondError(c, bad(400, "empty", "nada para alterar"))
		return
	}
	for k := range f {
		changed = append(changed, k)
	}
	var u models.User
	// Só os nomes dos campos vão para a auditoria, nunca os hashes.
	err := h.change(c, "user.updated", id.String, gin.H{"fields": changed}, func(tx *gorm.DB) error {
		if err := own(c, tx, "organizer_id").First(&u, "id = ?", id).Error; err != nil {
			return err
		}
		if isOrganizer(c) && (!managedByOrganizer(u.Role) || (in.PIN != nil && u.Role != models.RoleSuper)) {
			return bad(403, "forbidden", "não pode alterar este utilizador")
		}
		if err := tx.Model(&models.User{}).Where("id = ?", id).Updates(f).Error; err != nil {
			return err
		}
		u = models.User{}
		return tx.First(&u, "id = ?", id).Error
	})
	send(c, 200, u, err)
}
