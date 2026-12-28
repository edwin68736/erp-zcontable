// Package access: rutas del PERSONAL (no del cliente) para gestionar los accesos de los clientes a la app. Cuelgan de
// /api/client-access/*, protegidas por el JWT del personal y el ÚNICO permiso client_access.manage (lo aplica routes.go;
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
