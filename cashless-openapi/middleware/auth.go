package middleware

import (
	"errors"
	"strings"
	"sync"
	"time"

	"cashless-system/config"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Claims struct {
	Version int `json:"ver"`
	jwt.RegisteredClaims
}

func GenerateToken(u models.User, cfg *config.Config) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{u.TokenVersion, jwt.RegisteredClaims{
		Subject: u.ID.String(), IssuedAt: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(cfg.JWTExpiration)),
	}}).SignedString([]byte(cfg.JWTSecret))
}

func abort(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg, "code": code})
}

// Auth lê o utilizador da base de dados em cada pedido: desactivar alguém ou
// mudar-lhe o perfil tem efeito imediato.
func Auth(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		var claims Claims
		if ok {
			_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
				return []byte(cfg.JWTSecret), nil
			}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
			ok = err == nil
		}
		id, err := uuid.Parse(claims.Subject)
		if !ok || err != nil {
			abort(c, 401, "unauthenticated", "sessão inválida ou expirada")
			return
		}
		var u models.User
		err = db.First(&u, "id = ? AND active AND token_version = ?", id, claims.Version).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			abort(c, 401, "unauthenticated", "sessão inválida ou expirada")
			return
		}
		if err != nil {
			abort(c, 500, "internal", "erro interno")
			return
		}
		c.Set("user", u)
	}
}

// Terminal valida a chave do aparelho enviada em X-Terminal-Key.
func Terminal(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-Terminal-Key")
		var t models.Terminal
		err := gorm.ErrRecordNotFound
		if key != "" {
			err = db.First(&t, "key_hash = ? AND active", services.SHA256(key)).Error
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			abort(c, 401, "terminal_invalid", "terminal não activado ou revogado")
			return
		}
		if err != nil {
			abort(c, 500, "internal", "erro interno")
			return
		}
		if t.LastSeenAt == nil || time.Since(*t.LastSeenAt) > time.Minute {
			db.Exec("UPDATE terminals SET last_seen_at = now() WHERE id = ?", t.ID)
		}
		c.Set("terminal", t)
	}
}

func User(c *gin.Context) models.User { return c.MustGet("user").(models.User) }

func Roles(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, r := range roles {
			if User(c).Role == r {
				return
			}
		}
		abort(c, 403, "forbidden", "acesso negado")
	}
}

// Limiter trava tentativas repetidas (login e activação de terminais).
type Limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
	Max  int
	Per  time.Duration
}

func NewLimiter(max int, per time.Duration) *Limiter {
	return &Limiter{hits: map[string][]time.Time{}, Max: max, Per: per}
}

// Take regista uma tentativa e diz se ainda é permitida.
func (l *Limiter) Take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-l.Per)
	if len(l.hits) > 10000 {
		for k, v := range l.hits {
			if v[len(v)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
	}
	var keep []time.Time
	for _, t := range l.hits[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.Max {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, time.Now())
	return true
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
