// Package me: GET /me (la cuenta, sus empresas vinculadas y los interruptores globales) y sus sesiones.
package me

import "time"

// AccountDTO la cuenta que inició sesión. Sin hash, sin intentos fallidos, sin datos internos.
type AccountDTO struct {
	ID                 uint   `json:"id"`
	Username           string `json:"username"`
	Name               string `json:"name"`
	MustChangePassword bool   `json:"must_change_password"`
	TermsAccepted      bool   `json:"terms_accepted"`
}

// CompanyDTO empresa vinculada (para el selector de empresa de la app).
type CompanyDTO struct {
	ID           uint   `json:"id"`
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
	TradeName    string `json:"trade_name,omitempty"`
}

// FeaturesDTO interruptores globales del estudio (no por usuario).
type FeaturesDTO struct {
	AssistantEnabled  bool `json:"assistant_enabled"`
	IndicatorsEnabled bool `json:"indicators_enabled"`
}

// MeDTO respuesta de GET /me.
type MeDTO struct {
	Account   AccountDTO   `json:"account"`
	Companies []CompanyDTO `json:"companies"`
	Features  FeaturesDTO  `json:"features"`
}

// SessionDTO una sesión (dispositivo) de la cuenta.
type SessionDTO struct {
	ID         string    `json:"id"`
	Device     string    `json:"device"`
	Platform   string    `json:"platform,omitempty"`
	AppVersion string    `json:"app_version,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	Current    bool      `json:"current"`
}
