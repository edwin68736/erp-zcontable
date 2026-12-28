package kernel

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AccessClaims claims del access token del cliente: sub (cuenta) y sid (sesión). Sin permisos ni roles.
type AccessClaims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// AccountID cuenta del token.
func (c *AccessClaims) AccountID() (uint, bool) {
	n, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	return uint(n), true
}

// Tokens emite y valida los access tokens (HS256 con CLIENT_JWT_SECRET) y genera refresh opacos.
type Tokens struct {
	secret    []byte
	accessTTL time.Duration
	now       func() time.Time
}

// NewTokens construye el emisor. now permite fijar el reloj en pruebas (nil = reloj real).
func NewTokens(cfg Config, now func() time.Time) *Tokens {
	if now == nil {
		now = time.Now
	}
	return &Tokens{secret: []byte(cfg.JWTSecret), accessTTL: cfg.AccessTTL, now: now}
}

// IssueAccess firma un access token de 15 min. Devuelve también su duración en segundos.
func (t *Tokens) IssueAccess(accountID uint, sessionID string) (string, int, error) {
	now := t.now()
	claims := AccessClaims{
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   strconv.FormatUint(uint64(accountID), 10),
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.accessTTL)),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	return s, int(t.accessTTL.Seconds()), err
}

// ErrInvalidToken el token no es válido para la API del cliente (firma, iss/aud, vencimiento o formato).
var ErrInvalidToken = errors.New("token inválido")

// ParseAccess valida firma, algoritmo, iss/aud y vencimiento. Un token del personal (otro secreto, sin iss/aud) falla.
func (t *Tokens) ParseAccess(raw string) (*AccessClaims, error) {
	claims := &AccessClaims{}
	tok, err := jwt.ParseWithClaims(raw, claims,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil || !tok.Valid || claims.SessionID == "" {
		return nil, ErrInvalidToken
	}
	if _, ok := claims.AccountID(); !ok {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// NewRefreshToken genera un refresh opaco de 32 bytes aleatorios. Devuelve el valor para el cliente y su hash, que es lo
// único que se guarda.
func NewRefreshToken() (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(b)
	return plain, HashRefresh(plain), nil
}

// HashRefresh SHA-256 en hexadecimal del refresh.
func HashRefresh(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// NewID genera un identificador aleatorio de 32 caracteres hexadecimales para sesiones y familias de refresh.
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
