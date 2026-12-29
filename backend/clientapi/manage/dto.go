// Package manage: rutas del PERSONAL (no del cliente) para administrar lo que la app muestra y que no sale del ERP: horario y
// WhatsApp del estudio, interruptores de funciones, perfil público del equipo (con foto), cuentas de pago estructuradas (con QR
// opcional) y comunicados a las empresas. Cuelgan de /api/client-access/*, protegidas por el JWT del personal y el ÚNICO
// permiso estudio.client_access.manage (lo aplica routes.go sobre todo el grupo; este paquete no importa el middleware del ERP).
// Solo escriben en las tablas client_*. Cada cambio queda en la bitácora (client_access_log) con quién lo hizo.
package manage

import "time"

// SettingsDTO configuración de la app (una sola fila).
type SettingsDTO struct {
	OfficeHoursText   string    `json:"office_hours_text"`
	WhatsappNumber    string    `json:"whatsapp_number"`
	AssistantEnabled  bool      `json:"assistant_enabled"`
	IndicatorsEnabled bool      `json:"indicators_enabled"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// SettingsRequest cuerpo de PUT /settings: solo cambia lo que se envía.
type SettingsRequest struct {
	OfficeHoursText   *string `json:"office_hours_text"`
	WhatsappNumber    *string `json:"whatsapp_number"`
	AssistantEnabled  *bool   `json:"assistant_enabled"`
	IndicatorsEnabled *bool   `json:"indicators_enabled"`
}

// ProfileDTO perfil público de una persona del personal.
type ProfileDTO struct {
	UserID      uint      `json:"user_id"`
	UserName    string    `json:"user_name,omitempty"` // nombre interno del usuario del ERP (solo lo ve el personal)
	DisplayName string    `json:"display_name"`
	RoleLabel   string    `json:"role_label"`
	WorkPhone   string    `json:"work_phone"`
	WorkEmail   string    `json:"work_email"`
	HasPhoto    bool      `json:"has_photo"`
	Visible     bool      `json:"visible"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ProfileRequest cuerpo de PUT /team-profiles/:userId.
type ProfileRequest struct {
	DisplayName string `json:"display_name"`
	RoleLabel   string `json:"role_label"`
	WorkPhone   string `json:"work_phone"`
	WorkEmail   string `json:"work_email"`
	Visible     bool   `json:"visible"`
}

// AccountDTO cuenta de pago del estudio.
type AccountDTO struct {
	ID            uint      `json:"id"`
	DocumentType  string    `json:"document_type"` // rh | factura
	Bank          string    `json:"bank"`
	Holder        string    `json:"holder"`
	AccountType   string    `json:"account_type"`
	AccountNumber string    `json:"account_number"`
	CCI           string    `json:"cci"`
	SortOrder     int       `json:"sort_order"`
	Active        bool      `json:"active"`
	HasQR         bool      `json:"has_qr"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// AccountRequest cuerpo de POST y PUT /payment-accounts.
type AccountRequest struct {
	DocumentType  string `json:"document_type"`
	Bank          string `json:"bank"`
	Holder        string `json:"holder"`
	AccountType   string `json:"account_type"`
	AccountNumber string `json:"account_number"`
	CCI           string `json:"cci"`
	SortOrder     int    `json:"sort_order"`
	Active        *bool  `json:"active"` // por defecto, activa
}

// AnnouncementRequest cuerpo de POST /announcements.
type AnnouncementRequest struct {
	CompanyIDs []uint `json:"company_ids"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

// AnnouncementResult cuántos avisos se crearon y cuántos se omitieron por repetidos (mismo texto, misma empresa, mismo día).
type AnnouncementResult struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
	// AnnouncementID el comunicado creado (con él se retira); ausente si no se creó ningún aviso.
	AnnouncementID *uint `json:"announcement_id,omitempty"`
}

// AnnouncementDTO un comunicado publicado, para el historial del personal.
type AnnouncementDTO struct {
	ID           uint      `json:"id"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	CreatedAt    time.Time `json:"created_at"`
	CompanyCount int       `json:"company_count"`
	// PublishedBy nombre del usuario del ERP que lo publicó; vacío en los comunicados anteriores al historial.
	PublishedBy string `json:"published_by"`
}

// EligibleStaffDTO persona del personal que puede figurar como contadora o asistente. Sin correo, teléfono ni datos sensibles.
type EligibleStaffDTO struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // nombres de sus roles, separados por coma
}
