// Package devices: POST /devices registra los datos del dispositivo de la sesión (sin token de push: no hay FCM, D-5).
package devices

// Request cuerpo de POST /devices.
type Request struct {
	UID        string `json:"uid"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version"`
	OSVersion  string `json:"os_version"`
	Label      string `json:"label"`
}

// Response confirmación.
type Response struct {
	OK bool `json:"ok"`
}
