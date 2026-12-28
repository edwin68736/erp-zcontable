// Package notifications: GET /notifications (bandeja de la empresa activa) y POST /notifications/read. Sin push (D-5):
// la app ve los avisos al abrirse.
package notifications

import "time"

// NotificationDTO un aviso.
type NotificationDTO struct {
	ID        uint      `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body,omitempty"`
	RefType   string    `json:"ref_type,omitempty"`
	RefID     string    `json:"ref_id,omitempty"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

// ReadRequest cuerpo de POST /notifications/read: ids concretos o all=true.
type ReadRequest struct {
	IDs []uint `json:"ids"`
	All bool   `json:"all"`
}

// ReadResponse cuántos avisos quedaron marcados.
type ReadResponse struct {
	Marked int `json:"marked"`
	Unread int `json:"unread"`
}
