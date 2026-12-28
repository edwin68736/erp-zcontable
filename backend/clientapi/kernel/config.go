package kernel

import "time"

const (
	// Issuer y Audience de los tokens del cliente. El token del personal no los lleva, así que nunca valida aquí.
	Issuer   = "zcontable-client"
	Audience = "zcontable-client"
	// APIPrefix todas las rutas del cliente cuelgan de aquí.
	APIPrefix = "/api/client/v1"
	// CompanyHeader cabecera con la empresa activa.
	CompanyHeader = "X-Company-Id"
)

// Config parámetros del módulo.
type Config struct {
	// JWTSecret CLIENT_JWT_SECRET (distinto de JWT_SECRET del personal).
	JWTSecret  string
	AccessTTL  time.Duration // 15 min
	RefreshTTL time.Duration // 60 días, ventana deslizante
	// TempPasswordTTL vigencia de la clave temporal que entrega el personal (72 h).
	TempPasswordTTL time.Duration
	// LockAfterFailures intentos fallidos seguidos que bloquean la cuenta; LockDuration cuánto dura el bloqueo.
	LockAfterFailures int
	LockDuration      time.Duration
	// RateMax / RateWindow límite de intentos fallidos por IP y por usuario en /auth/* (5 cada 15 min).
	RateMax    int
	RateWindow time.Duration
	// PrivatePath carpeta de archivos PRIVADOS del módulo (PDF de liquidaciones, fotos del equipo, QR de cuentas). Nunca se
	// sirve como estático: solo la entregan endpoints autenticados. Vacío = sin almacenamiento (los PDF se generan al vuelo).
	PrivatePath string
	// StoragePath carpeta pública del ERP (STORAGE_PATH): de ahí se LEEN el logo del estudio y los QR de firm_config.
	StoragePath string
}

// DefaultConfig valores acordados en el diseño (§5).
func DefaultConfig(secret string) Config {
	return Config{
		JWTSecret:         secret,
		AccessTTL:         15 * time.Minute,
		RefreshTTL:        60 * 24 * time.Hour,
		TempPasswordTTL:   72 * time.Hour,
		LockAfterFailures: 10,
		LockDuration:      30 * time.Minute,
		RateMax:           5,
		RateWindow:        15 * time.Minute,
	}
}
