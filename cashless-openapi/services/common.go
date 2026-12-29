package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"cashless-system/models"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Error é um erro de negócio que pode ser mostrado ao cliente.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(status int, code, format string, a ...any) *Error {
	return &Error{status, code, fmt.Sprintf(format, a...)}
}

func SHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// RandomFrom gera texto aleatório seguro com os caracteres indicados.
func RandomFrom(alphabet string, n int) string {
	out := make([]byte, n)
	for i := range out {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		out[i] = alphabet[k.Int64()]
	}
	return string(out)
}

var pinFormat = regexp.MustCompile(`^[0-9]{4,6}$`)

func HashPIN(pin string) (string, error) {
	if !pinFormat.MatchString(pin) {
		return "", fail(400, "invalid_pin_format", "o PIN deve ter 4 a 6 dígitos")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	return string(h), err
}

const maxPINAttempts = 5

// verifyPIN conta a tentativa antes de comparar, para que pedidos simultâneos
// não ultrapassem o limite. Corre fora da transação financeira de propósito:
// uma tentativa falhada tem de ficar registada.
func verifyPIN(db *gorm.DB, table string, id uuid.UUID, pin string) error {
	var hashes []*string
	err := db.Raw(`UPDATE `+table+` SET
			pin_attempts = CASE WHEN pin_locked_until IS NOT NULL THEN 1 ELSE pin_attempts + 1 END,
			pin_locked_until = CASE WHEN pin_locked_until IS NULL AND pin_attempts + 1 >= ?
				THEN now() + interval '15 minutes' END
		WHERE id = ? AND (pin_locked_until IS NULL OR pin_locked_until < now())
		RETURNING pin_hash`, maxPINAttempts, id).Scan(&hashes).Error
	if err != nil {
		return err
	}
	if len(hashes) == 0 {
		return fail(429, "pin_locked", "PIN bloqueado por excesso de tentativas; tente dentro de 15 minutos")
	}
	if hashes[0] == nil {
		if err := resetPIN(db, table, id); err != nil {
			return err
		}
		return fail(403, "pin_not_set", "não existe PIN definido")
	}
	if bcrypt.CompareHashAndPassword([]byte(*hashes[0]), []byte(pin)) != nil {
		return fail(403, "pin_wrong", "PIN incorrecto")
	}
	return resetPIN(db, table, id)
}

func resetPIN(db *gorm.DB, table string, id uuid.UUID) error {
	return db.Exec(`UPDATE `+table+` SET pin_attempts = 0, pin_locked_until = NULL WHERE id = ?`, id).Error
}

var uidFormat = regexp.MustCompile(`^([0-9A-F]{8}|[0-9A-F]{14}|[0-9A-F]{20})$`)

// NormalizeUID aceita o UID em hexadecimal, pela ordem em que o Android o entrega.
func NormalizeUID(s string) (string, error) {
	s = strings.ToUpper(strings.NewReplacer(":", "", " ", "", "-", "").Replace(s))
	if !uidFormat.MatchString(s) {
		return "", fail(400, "invalid_uid", "UID NFC inválido: envie 4, 7 ou 10 bytes em hexadecimal")
	}
	if len(s) == 8 && strings.HasPrefix(s, "08") {
		return "", fail(400, "random_uid", "este chip usa um UID aleatório que muda a cada leitura")
	}
	return s, nil
}

// checkDigit calcula o dígito de controlo (Luhn), que detecta um dígito errado
// e quase todas as trocas de dígitos vizinhos.
func checkDigit(digits string) byte {
	sum := 0
	for i := range len(digits) {
		d := int(digits[len(digits)-1-i] - '0')
		if i%2 == 0 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return byte('0' + (10-sum%10)%10)
}

// NewCardNumber gera 11 dígitos aleatórios e um de controlo.
func NewCardNumber() string {
	n := RandomFrom("123456789", 1) + RandomFrom("0123456789", 10)
	return n + string(checkDigit(n))
}

// NewQRCode é aleatório e independente do número: quem vê um não descobre o outro.
func NewQRCode() string { return "QR" + RandomHex(16) }

type CardRef struct {
	By    string `json:"by" form:"by" binding:"required,oneof=nfc qr number"`
	Value string `json:"value" form:"value" binding:"required,max=200"`
}

func FindCard(db *gorm.DB, ref CardRef) (*models.Card, error) {
	col, val := "card_number", strings.TrimSpace(ref.Value)
	switch ref.By {
	case "nfc":
		uid, err := NormalizeUID(val)
		if err != nil {
			return nil, err
		}
		col, val = "nfc_uid", uid
	case "qr":
		col = "qr_code"
	case "number":
		val = strings.ReplaceAll(val, " ", "")
	}
	var cards []models.Card
	if err := db.Where(col+" = ?", val).Limit(1).Find(&cards).Error; err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return nil, fail(404, "card_not_found", "cartão não encontrado")
	}
	return &cards[0], nil
}

func Audit(tx *gorm.DB, userID uuid.UUID, action, entityID string, details any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return tx.Create(&models.AuditLog{UserID: &userID, Action: action, EntityID: entityID,
		Details: string(b), CreatedAt: time.Now()}).Error
}
