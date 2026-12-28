// Package team: GET /team (contadora y asistente asignados, con perfil público y consentimiento, más el horario).
package team

// MemberDTO una persona del equipo. Sin DNI, usuario ni datos personales del ERP: solo el perfil público propio.
type MemberDTO struct {
	DisplayName string `json:"display_name"`
	RoleLabel   string `json:"role_label"`
	WorkPhone   string `json:"work_phone,omitempty"`
	WorkEmail   string `json:"work_email,omitempty"`
	// PhotoURL ruta relativa autenticada de la foto (solo si la persona dio su permiso y tiene foto); vacía si no hay.
	PhotoURL string `json:"photo_url,omitempty"`
}

// TeamDTO respuesta de GET /team.
type TeamDTO struct {
	Accountant     *MemberDTO `json:"accountant"`
	Assistant      *MemberDTO `json:"assistant"`
	OfficeHours    string     `json:"office_hours,omitempty"`
	WhatsappNumber string     `json:"whatsapp_number,omitempty"`
}
