// Package auth: acceso del cliente con usuario y contraseña (login, cambio de contraseña, aceptar términos, refresh y
// cierre de sesión). Sin OTP, sin correo, sin SMS y sin push.
package auth

// DeviceInfo datos del dispositivo que manda la app al iniciar sesión (sin token de push: D-5).
type DeviceInfo struct {
	UID        string `json:"uid"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version"`
	OSVersion  string `json:"os_version"`
	Label      string `json:"label"`
}

// LoginRequest cuerpo de POST /auth/login.
type LoginRequest struct {
	Username string     `json:"username"`
	Password string     `json:"password"`
	Device   DeviceInfo `json:"device"`
}

// RefreshRequest cuerpo de POST /auth/refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// ChangePasswordRequest cuerpo de POST /auth/change-password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// AcceptTermsRequest cuerpo de POST /auth/accept-terms.
type AcceptTermsRequest struct {
	Terms   bool `json:"terms"`
	Privacy bool `json:"privacy"`
}

// TokenResponse respuesta de login y refresh. No incluye el hash ni datos internos de la cuenta.
type TokenResponse struct {
	AccessToken        string `json:"access_token"`
	TokenType          string `json:"token_type"`
	ExpiresIn          int    `json:"expires_in"`
	RefreshToken       string `json:"refresh_token"`
	MustChangePassword bool   `json:"must_change_password"`
	TermsAccepted      bool   `json:"terms_accepted"`
}

// OKResponse confirmación sin datos.
type OKResponse struct {
	OK bool `json:"ok"`
}
