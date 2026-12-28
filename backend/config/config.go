package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost                   string
	DBPort                   string
	DBUser                   string
	DBPassword               string
	DBName                   string
	JWTSecret                string
	// ClientJWTSecret firma los tokens de la app de clientes (módulo clientapi); distinto de JWTSecret a propósito.
	ClientJWTSecret          string
	ServerPort               string
	StoragePath string
	// ClientPrivatePath carpeta de archivos PRIVADOS de la app de clientes (PDF de liquidaciones, fotos del equipo, QR de
	// cuentas): nunca se sirve como estática. Vacío = «<STORAGE_PATH>-private».
	ClientPrivatePath string
}

var AppConfig *Config

func Load() error {
	if err := godotenv.Load(); err != nil {
		// .env opcional en producción
	}

	AppConfig = &Config{
		DBHost:                   getEnv("DB_HOST", "127.0.0.1"),
		DBPort:                   getEnv("DB_PORT", "3306"),
		DBUser:                   getEnv("DB_USER", "root"),
		DBPassword:               getEnv("DB_PASSWORD", ""),
		DBName:                   getEnv("DB_NAME", "erp_zcontable"),
		JWTSecret:                getEnv("JWT_SECRET", "your-super-secret-key-change-in-production"),
		ClientJWTSecret:          getEnv("CLIENT_JWT_SECRET", ""),
		ServerPort:               getEnv("PORT", "3000"),
		StoragePath: getEnv("STORAGE_PATH", "./storage"),
		ClientPrivatePath: getEnv("CLIENT_PRIVATE_PATH", ""),
	}
	return nil
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return defaultVal
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
