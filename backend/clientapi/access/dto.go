// Package access: rutas del PERSONAL (no del cliente) para gestionar los accesos de los clientes a la app. Cuelgan de
// /api/client-access/*, protegidas por el JWT del personal y el ÚNICO permiso estudio.client_access.manage (lo aplica routes.go;
// este paquete no importa el middleware del ERP). Solo escriben en las tablas client_*.
//
// La clave temporal se devuelve UNA sola vez, al crear el acceso o al restablecerlo; en la base solo queda su hash.
package access

import "time"

// CreateRequest cuerpo de POST /accounts.
type CreateRequest struct {
	Username   string `json:"username"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	CompanyIDs []uint `json:"company_ids"`
}

// LinkRequest cuerpo de POST /accounts/:id/companies.
type LinkRequest struct {
	CompanyID uint `json:"company_id"`
}

// ActiveRequest cuerpo de POST /accounts/:id/active.
type ActiveRequest struct {
	Active bool `json:"active"`
}

// CompanyDTO empresa vinculada.
type CompanyDTO struct {
	ID           uint   `json:"id"`
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
	Active       bool   `json:"active"`
}

// AccountDTO una cuenta para el personal. Nunca incluye el hash de la contraseña.
type AccountDTO struct {
	ID                    uint         `json:"id"`
	Username              string       `json:"username"`
	Name                  string       `json:"name"`
	Phone                 string       `json:"phone,omitempty"`
	Active                bool         `json:"active"`
	Locked                bool         `json:"locked"`
	MustChangePassword    bool         `json:"must_change_password"`
	TempPasswordExpiresAt *time.Time   `json:"temp_password_expires_at,omitempty"`
	TermsAccepted         bool         `json:"terms_accepted"`
	LastLoginAt           *time.Time   `json:"last_login_at,omitempty"`
	ActiveSessions        int          `json:"active_sessions"`
	Companies             []CompanyDTO `json:"companies,omitempty"`
	CreatedAt             time.Time    `json:"created_at"`
}

// CredentialsDTO respuesta de crear o restablecer: la clave temporal se muestra UNA vez.
type CredentialsDTO struct {
	Account               AccountDTO `json:"account"`
	TemporaryPassword     string     `json:"temporary_password"`
	TempPasswordExpiresAt time.Time  `json:"temp_password_expires_at"`
	Notice                string     `json:"notice"`
}

// SearchDTO cuenta en el buscador para vincularla a otra empresa. Solo lo necesario para reconocer a la persona: sin hash,
// teléfono, sesiones ni bitácora. Companies son empresas del estudio (id, RUC y razón social).
type SearchDTO struct {
	ID        uint         `json:"id"`
	Username  string       `json:"username"`
	Name      string       `json:"name"`
	Active    bool         `json:"active"`
	Companies []CompanyDTO `json:"companies"`
	// LinkedToCompany solo viene si la búsqueda indicó company_id: ya tiene acceso ACTIVO a esa empresa.
	LinkedToCompany *bool `json:"linked_to_company,omitempty"`
}

// DeviceDTO un teléfono que ingresó con la cuenta. No incluye el identificador interno del dispositivo, ni IP ni agente.
type DeviceDTO struct {
	ID             uint       `json:"id"`
	Platform       string     `json:"platform"`
	AppVersion     string     `json:"app_version"`
	OSVersion      string     `json:"os_version"`
	Label          string     `json:"label"`
	FirstSeenAt    time.Time  `json:"first_seen_at"`
	LastSeenAt     time.Time  `json:"last_seen_at"`
	Revoked        bool       `json:"revoked"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	ActiveSessions int        `json:"active_sessions"`
}
