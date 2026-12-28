package kernel

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// BcryptCost costo de bcrypt. Es variable solo para que las pruebas lo bajen; en producción es el valor por defecto.
var BcryptCost = bcrypt.DefaultCost

// Política de contraseña propia del módulo (no se reutiliza la del personal): mínimo 10 caracteres, letras y números,
// máximo 72 bytes (límite de bcrypt), distinta del usuario y de una lista de contraseñas comunes.
const (
	PasswordMinLen   = 10
	PasswordMaxBytes = 72
)

// HashPassword bcrypt de la contraseña.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), BcryptCost)
	return string(b), err
}

// CheckPassword compara la contraseña con su hash.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// DummyCheck compara contra un hash de relleno. Se usa cuando el usuario no existe (o la cuenta no puede entrar) para
// que la respuesta tarde lo mismo que cuando sí existe y no delate qué usuarios hay.
func DummyCheck(pw string) {
	dummyOnce.Do(func() {
		dummyHash, _ = HashPassword("relleno-" + NewID())
	})
	_ = CheckPassword(dummyHash, pw)
}

var commonPasswords = map[string]bool{
	"1234567890": true, "12345678910": true, "0123456789": true, "contrasena1": true, "contrasena123": true,
	"contraseña1": true, "contraseña123": true, "password123": true, "password1234": true, "passw0rd123": true,
	"qwerty12345": true, "qwertyuiop1": true, "abc1234567": true, "abcd123456": true, "zcontable1": true,
	"zcontable123": true, "zcontables123": true, "estudio123": true, "bienvenido1": true, "bienvenido123": true,
	"peru1234567": true, "lima1234567": true, "arequipa123": true, "123456789a": true, "a123456789": true,
	"1q2w3e4r5t": true, "iloveyou123": true,
}

// ErrPasswordPolicy error con un mensaje en español listo para mostrar al cliente.
type ErrPasswordPolicy struct{ Message string }

func (e ErrPasswordPolicy) Error() string { return e.Message }

// ValidateNewPassword aplica la política. username es el usuario de la cuenta (la contraseña no puede ser igual ni
// contenerlo cuando tiene 4 o más caracteres).
func ValidateNewPassword(pw, username string) error {
	if utf8.RuneCountInString(pw) < PasswordMinLen {
		return ErrPasswordPolicy{"La contraseña debe tener al menos 10 caracteres."}
	}
	if len(pw) > PasswordMaxBytes {
		return ErrPasswordPolicy{"La contraseña es demasiado larga (máximo 72 caracteres)."}
	}
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return ErrPasswordPolicy{"La contraseña debe combinar letras y números."}
	}
	low := strings.ToLower(strings.TrimSpace(pw))
	u := strings.ToLower(strings.TrimSpace(username))
	if u != "" && (low == u || (len(u) >= 4 && strings.Contains(low, u))) {
		return ErrPasswordPolicy{"La contraseña no puede ser igual a su usuario."}
	}
	if commonPasswords[low] {
		return ErrPasswordPolicy{"Esa contraseña es muy común. Elija otra."}
	}
	return nil
}

// IsPasswordPolicyError distingue un incumplimiento de la política de otros errores.
func IsPasswordPolicyError(err error) (string, bool) {
	var pe ErrPasswordPolicy
	if errors.As(err, &pe) {
		return pe.Message, true
	}
	return "", false
}

// tempAlphabet sin caracteres ambiguos (0/O, 1/l/I), porque la clave se envía por WhatsApp y se teclea a mano.
const (
	tempLetters = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	tempDigits  = "23456789"
)

// GenerateTempPassword genera una clave temporal de 12 caracteres con letras y números (criptográficamente aleatoria).
func GenerateTempPassword() (string, error) {
	const n = 12
	all := tempLetters + tempDigits
	out := make([]byte, 0, n)
	pick := func(set string) error {
		i, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return err
		}
		out = append(out, set[i.Int64()])
		return nil
	}
	// Al menos 2 letras y 2 números; el resto de todo el alfabeto.
	for i := 0; i < 2; i++ {
		if err := pick(tempLetters); err != nil {
			return "", err
		}
		if err := pick(tempDigits); err != nil {
			return "", err
		}
	}
	for len(out) < n {
		if err := pick(all); err != nil {
			return "", err
		}
	}
	// Mezcla Fisher-Yates.
	for i := len(out) - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		out[i], out[j.Int64()] = out[j.Int64()], out[i]
	}
	return string(out), nil
}
