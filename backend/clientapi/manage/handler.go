package manage

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg" // decodificadores que acepta ValidateImage
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas de administración (personal).
type Handler struct {
	r   Reader
	d   *kernel.Deps
	now func() time.Time
}

// Register monta las rutas sobre un router YA protegido por el JWT del personal y el permiso client_access.manage (lo hace
// routes.go con el grupo /api/client-access).
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d, now: d.Now}
	r.Get("/settings", h.GetSettings)
	r.Put("/settings", h.PutSettings)

	r.Get("/team-profiles", h.ListProfiles)
	r.Put("/team-profiles/:userId", h.PutProfile)
	r.Delete("/team-profiles/:userId", h.DeleteProfile)
	r.Get("/team-profiles/:userId/photo", h.GetPhoto)
	r.Put("/team-profiles/:userId/photo", h.PutPhoto)
	r.Delete("/team-profiles/:userId/photo", h.DeletePhoto)

	r.Get("/payment-accounts", h.ListAccounts)
	r.Post("/payment-accounts", h.CreateAccount)
	r.Put("/payment-accounts/:id", h.UpdateAccount)
	r.Delete("/payment-accounts/:id", h.DeleteAccount)
	r.Put("/payment-accounts/:id/qr", h.PutQR)
	r.Delete("/payment-accounts/:id/qr", h.DeleteQR)

	r.Post("/announcements", h.Announce)
}

// ---------- utilidades ----------

// actor el usuario del personal que hace la acción (lo deja el JWT del ERP en el contexto; no se importa su middleware).
func actor(c fiber.Ctx) *uint {
	switch v := c.Locals("user_id").(type) {
	case uint:
		return &v
	case int:
		if v > 0 {
			u := uint(v)
			return &u
		}
	}
	return nil
}

func (h *Handler) audit(c fiber.Ctx, action, resource, resourceID string) {
	if err := h.r.Log(store.ClientAccessLog{ActorUserID: actor(c), Action: action, Resource: resource, ResourceID: resourceID,
		IP: kernel.RemoteIP(c), CreatedAt: h.now()}); err != nil {
		log.Printf("clientapi: bitácora del personal: %v", err) // la respuesta ya la decide el handler
	}
}

func parseUint(s string) (uint, bool) {
	n, err := strconv.ParseUint(s, 10, 64)
	return uint(n), err == nil && n > 0
}

// cleanText recorta y rechaza caracteres de control; max cuenta caracteres, no bytes.
func cleanText(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

func body(c fiber.Ctx, dst any) bool {
	return len(c.Body()) > 0 && json.Unmarshal(c.Body(), dst) == nil
}

// ---------- configuración ----------

func settingsDTO(s store.ClientAppSettings) SettingsDTO {
	return SettingsDTO{OfficeHoursText: s.OfficeHoursText, WhatsappNumber: s.WhatsappNumber, AssistantEnabled: s.AssistantEnabled,
		IndicatorsEnabled: s.IndicatorsEnabled, UpdatedAt: s.UpdatedAt}
}

// validWhatsapp acepta dígitos, +, espacios, guiones y paréntesis, con 8 a 15 dígitos; vacío borra el número.
func validWhatsapp(s string) bool {
	if s == "" {
		return true
	}
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return false
		}
	}
	return digits >= 8 && digits <= 15
}

// GetSettings horario, WhatsApp e interruptores.
func (h *Handler) GetSettings(c fiber.Ctx) error {
	s, err := h.r.Settings()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, settingsDTO(s))
}

// PutSettings cambia solo lo que se envía.
func (h *Handler) PutSettings(c fiber.Ctx) error {
	var req SettingsRequest
	if !body(c, &req) || (req.OfficeHoursText == nil && req.WhatsappNumber == nil && req.AssistantEnabled == nil && req.IndicatorsEnabled == nil) {
		return kernel.BadRequest(c, "invalid_body", "Indique qué desea cambiar.")
	}
	s, err := h.r.Settings()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if req.OfficeHoursText != nil {
		v, ok := cleanText(*req.OfficeHoursText, 255)
		if !ok {
			return kernel.BadRequest(c, "invalid_office_hours", "El horario es demasiado largo o tiene caracteres no válidos.")
		}
		s.OfficeHoursText = v
	}
	if req.WhatsappNumber != nil {
		v := strings.TrimSpace(*req.WhatsappNumber)
		if len(v) > 30 || !validWhatsapp(v) {
			return kernel.BadRequest(c, "invalid_whatsapp", "El número de WhatsApp no es válido.")
		}
		s.WhatsappNumber = v
	}
	if req.AssistantEnabled != nil {
		s.AssistantEnabled = *req.AssistantEnabled
	}
	if req.IndicatorsEnabled != nil {
		s.IndicatorsEnabled = *req.IndicatorsEnabled
	}
	s.UpdatedAt = h.now()
	if err := h.r.SaveSettings(s); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, "staff.settings_updated", "settings", "")
	return kernel.OK(c, settingsDTO(s))
}

// ---------- perfiles del equipo ----------

func profileDTO(p store.ClientTeamProfile, userName string) ProfileDTO {
	return ProfileDTO{UserID: p.UserID, UserName: userName, DisplayName: p.DisplayName, RoleLabel: p.RoleLabel, WorkPhone: p.WorkPhone,
		WorkEmail: p.WorkEmail, HasPhoto: p.PhotoPath != "", Visible: p.Visible, UpdatedAt: p.UpdatedAt}
}

// ListProfiles todos los perfiles, visibles o no.
func (h *Handler) ListProfiles(c fiber.Ctx) error {
	rows, err := h.r.Profiles()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]ProfileDTO, 0, len(rows))
	for _, p := range rows {
		out = append(out, profileDTO(p.ClientTeamProfile, p.UserName))
	}
	return kernel.OK(c, out)
}

// PutProfile crea o actualiza el perfil público de un usuario del ERP. «visible» es el consentimiento de la persona.
func (h *Handler) PutProfile(c fiber.Ctx) error {
	uid, ok := parseUint(c.Params("userId"))
	if !ok {
		return kernel.NotFound(c)
	}
	var req ProfileRequest
	if !body(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	name, ok1 := cleanText(req.DisplayName, 150)
	role, ok2 := cleanText(req.RoleLabel, 100)
	phone, ok3 := cleanText(req.WorkPhone, 50)
	email, ok4 := cleanText(req.WorkEmail, 255)
	if name == "" || !ok1 {
		return kernel.BadRequest(c, "invalid_name", "Escriba el nombre público (hasta 150 caracteres).")
	}
	if !ok2 || !ok3 {
		return kernel.BadRequest(c, "invalid_field", "El cargo o el teléfono de trabajo no son válidos.")
	}
	if !ok4 || (email != "" && !validEmail(email)) {
		return kernel.BadRequest(c, "invalid_email", "El correo de trabajo no es válido.")
	}
	exists, err := h.r.UserExists(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !exists {
		return kernel.NotFound(c)
	}
	p, err := h.r.Profile(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if p == nil {
		p = &store.ClientTeamProfile{UserID: uid}
	}
	p.DisplayName, p.RoleLabel, p.WorkPhone, p.WorkEmail, p.Visible = name, role, phone, email, req.Visible
	p.UpdatedByUserID, p.UpdatedAt = actor(c), h.now()
	if err := h.r.SaveProfile(p); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, "staff.team_profile_saved", "team_profile", strconv.FormatUint(uint64(uid), 10))
	return kernel.OK(c, profileDTO(*p, ""))
}

func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && strings.Contains(s, ".")
}

// DeleteProfile quita el perfil y su foto: la persona deja de verse en la app.
func (h *Handler) DeleteProfile(c fiber.Ctx) error {
	uid, ok := parseUint(c.Params("userId"))
	if !ok {
		return kernel.NotFound(c)
	}
	p, err := h.r.Profile(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if p == nil {
		return kernel.NotFound(c)
	}
	if err := h.r.DeleteProfile(uid); err != nil {
		return kernel.ServerError(c, err)
	}
	if p.PhotoPath != "" {
		_ = h.d.Files.Remove(p.PhotoPath)
	}
	h.audit(c, "staff.team_profile_deleted", "team_profile", strconv.FormatUint(uint64(uid), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// ---------- fotos y QR (subida validada) ----------

// MaxImageBytes tamaño máximo de una foto o de un QR (2 MB).
const MaxImageBytes = 2 << 20

// ImageProblem por qué se rechazó una imagen subida.
type ImageProblem struct{ Code, Message string }

// ValidateImage comprueba una imagen subida: no vacía, hasta 2 MB, de tipo REAL jpeg o png (se mira el contenido, no el nombre
// ni el Content-Type que declara el cliente) y que se pueda decodificar con dimensiones razonables. Devuelve la extensión.
func ValidateImage(data []byte) (ext string, problem *ImageProblem) {
	if len(data) == 0 {
		return "", &ImageProblem{"invalid_image", "El archivo está vacío."}
	}
	if len(data) > MaxImageBytes {
		return "", &ImageProblem{"file_too_large", "La imagen no puede pesar más de 2 MB."}
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		return "", &ImageProblem{"invalid_image_type", "Solo se aceptan imágenes JPG o PNG."}
	}
	// Las dimensiones se miran ANTES de decodificar: un archivo chico puede declarar una imagen enorme.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 32 || cfg.Height < 32 || cfg.Width > 4000 || cfg.Height > 4000 {
		return "", &ImageProblem{"invalid_image", "La imagen no es válida o sus dimensiones no son aceptables (de 32 a 4000 píxeles por lado)."}
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", &ImageProblem{"invalid_image", "La imagen está dañada o no se puede leer."}
	}
	return ext, nil
}

// readUpload lee el campo «file» del formulario, con tope de tamaño aplicado mientras se lee.
func readUpload(c fiber.Ctx) ([]byte, *ImageProblem) {
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return nil, &ImageProblem{"file_required", "Adjunte la imagen en el campo «file»."}
	}
	if fh.Size > MaxImageBytes {
		return nil, &ImageProblem{"file_too_large", "La imagen no puede pesar más de 2 MB."}
	}
	f, err := fh.Open()
	if err != nil {
		return nil, &ImageProblem{"invalid_image", "No se pudo leer la imagen."}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxImageBytes+1))
	if err != nil {
		return nil, &ImageProblem{"invalid_image", "No se pudo leer la imagen."}
	}
	return data, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

// GetPhoto vista previa de la foto para el personal.
func (h *Handler) GetPhoto(c fiber.Ctx) error {
	uid, ok := parseUint(c.Params("userId"))
	if !ok {
		return kernel.NotFound(c)
	}
	p, err := h.r.Profile(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if p == nil || p.PhotoPath == "" {
		return kernel.NotFound(c)
	}
	data, err := h.d.Files.Read(p.PhotoPath)
	if err != nil {
		return kernel.NotFound(c)
	}
	c.Set(fiber.HeaderContentType, http.DetectContentType(data))
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}

// PutPhoto sube o reemplaza la foto (JPG o PNG, hasta 2 MB). El perfil debe existir.
func (h *Handler) PutPhoto(c fiber.Ctx) error {
	uid, ok := parseUint(c.Params("userId"))
	if !ok {
		return kernel.NotFound(c)
	}
	p, err := h.r.Profile(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if p == nil {
		return kernel.Fail(c, fiber.StatusConflict, "profile_required", "Primero cree el perfil público de la persona.")
	}
	if !h.d.Files.Enabled() {
		return kernel.Fail(c, fiber.StatusServiceUnavailable, "storage_unavailable", "El almacenamiento privado no está configurado en el servidor.")
	}
	data, prob := readUpload(c)
	if prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	ext, prob := ValidateImage(data)
	if prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	rel := fmt.Sprintf("team/%d-%s%s", uid, randHex(6), ext)
	if err := h.d.Files.Save(rel, data); err != nil {
		return kernel.ServerError(c, err)
	}
	old := p.PhotoPath
	if err := h.r.SetPhoto(uid, rel, actor(c), h.now()); err != nil {
		_ = h.d.Files.Remove(rel)
		return kernel.ServerError(c, err)
	}
	if old != "" {
		_ = h.d.Files.Remove(old)
	}
	h.audit(c, "staff.team_photo_set", "team_profile", strconv.FormatUint(uint64(uid), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// DeletePhoto quita la foto.
func (h *Handler) DeletePhoto(c fiber.Ctx) error {
	uid, ok := parseUint(c.Params("userId"))
	if !ok {
		return kernel.NotFound(c)
	}
	p, err := h.r.Profile(uid)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if p == nil {
		return kernel.NotFound(c)
	}
	if err := h.r.SetPhoto(uid, "", actor(c), h.now()); err != nil {
		return kernel.ServerError(c, err)
	}
	if p.PhotoPath != "" {
		_ = h.d.Files.Remove(p.PhotoPath)
	}
	h.audit(c, "staff.team_photo_removed", "team_profile", strconv.FormatUint(uint64(uid), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// ---------- cuentas de pago ----------

func accountDTO(a store.ClientPaymentAccount) AccountDTO {
	return AccountDTO{ID: a.ID, DocumentType: a.DocumentType, Bank: a.Bank, Holder: a.Holder, AccountType: a.AccountType,
		AccountNumber: a.AccountNumber, CCI: a.CCI, SortOrder: a.SortOrder, Active: a.Active, HasQR: a.QRPath != "", UpdatedAt: a.UpdatedAt}
}

// applyAccount valida el cuerpo y lo vuelca en la cuenta.
func applyAccount(a *store.ClientPaymentAccount, req AccountRequest, now time.Time) *ImageProblem {
	dt := strings.ToLower(strings.TrimSpace(req.DocumentType))
	if dt != "rh" && dt != "factura" {
		return &ImageProblem{"invalid_document_type", "El juego de datos debe ser «rh» o «factura»."}
	}
	bank, ok1 := cleanText(req.Bank, 100)
	holder, ok2 := cleanText(req.Holder, 150)
	atype, ok3 := cleanText(req.AccountType, 40)
	number, ok4 := cleanText(req.AccountNumber, 40)
	cci, ok5 := cleanText(req.CCI, 40)
	if bank == "" || !ok1 {
		return &ImageProblem{"invalid_bank", "Escriba el banco (hasta 100 caracteres)."}
	}
	if !ok2 || !ok3 || !ok4 || !ok5 {
		return &ImageProblem{"invalid_field", "Algún dato de la cuenta es demasiado largo o tiene caracteres no válidos."}
	}
	if number == "" && cci == "" {
		return &ImageProblem{"invalid_account", "Indique el número de cuenta o el CCI."}
	}
	for _, v := range []string{number, cci} {
		for _, r := range v {
			if !(r >= '0' && r <= '9') && r != '-' && r != ' ' {
				return &ImageProblem{"invalid_account", "El número de cuenta y el CCI solo llevan números, espacios o guiones."}
			}
		}
	}
	if req.SortOrder < 0 || req.SortOrder > 1000 {
		return &ImageProblem{"invalid_sort_order", "El orden debe estar entre 0 y 1000."}
	}
	a.DocumentType, a.Bank, a.Holder, a.AccountType, a.AccountNumber, a.CCI = dt, bank, holder, atype, number, cci
	a.SortOrder = req.SortOrder
	a.Active = req.Active == nil || *req.Active
	a.UpdatedAt = now
	return nil
}

// ListAccounts cuentas (activas o no); ?document_type=rh|factura filtra.
func (h *Handler) ListAccounts(c fiber.Ctx) error {
	dt := strings.ToLower(strings.TrimSpace(c.Query("document_type")))
	if dt != "" && dt != "rh" && dt != "factura" {
		return kernel.BadRequest(c, "invalid_document_type", "El juego de datos debe ser «rh» o «factura».")
	}
	rows, err := h.r.Accounts(dt)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]AccountDTO, 0, len(rows))
	for _, a := range rows {
		out = append(out, accountDTO(a))
	}
	return kernel.OK(c, out)
}

// CreateAccount crea una cuenta de pago.
func (h *Handler) CreateAccount(c fiber.Ctx) error {
	var req AccountRequest
	if !body(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	var a store.ClientPaymentAccount
	if prob := applyAccount(&a, req, h.now()); prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	if err := h.r.SaveAccount(&a); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, "staff.payment_account_created", "payment_account", strconv.FormatUint(uint64(a.ID), 10))
	return kernel.Created(c, accountDTO(a))
}

func (h *Handler) findAccount(c fiber.Ctx) (*store.ClientPaymentAccount, error, bool) {
	id, ok := parseUint(c.Params("id"))
	if !ok {
		return nil, kernel.NotFound(c), false
	}
	a, err := h.r.Account(id)
	if err != nil {
		return nil, kernel.ServerError(c, err), false
	}
	if a == nil {
		return nil, kernel.NotFound(c), false
	}
	return a, nil, true
}

// UpdateAccount reemplaza los datos de una cuenta (conserva su QR).
func (h *Handler) UpdateAccount(c fiber.Ctx) error {
	a, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	var req AccountRequest
	if !body(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	if prob := applyAccount(a, req, h.now()); prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	if err := h.r.SaveAccount(a); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, "staff.payment_account_updated", "payment_account", strconv.FormatUint(uint64(a.ID), 10))
	return kernel.OK(c, accountDTO(*a))
}

// DeleteAccount elimina la cuenta y su QR.
func (h *Handler) DeleteAccount(c fiber.Ctx) error {
	a, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	if err := h.r.DeleteAccount(a.ID); err != nil {
		return kernel.ServerError(c, err)
	}
	if a.QRPath != "" {
		_ = h.d.Files.Remove(a.QRPath)
	}
	h.audit(c, "staff.payment_account_deleted", "payment_account", strconv.FormatUint(uint64(a.ID), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// PutQR sube o reemplaza el QR de la cuenta (JPG o PNG, hasta 2 MB).
func (h *Handler) PutQR(c fiber.Ctx) error {
	a, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	if !h.d.Files.Enabled() {
		return kernel.Fail(c, fiber.StatusServiceUnavailable, "storage_unavailable", "El almacenamiento privado no está configurado en el servidor.")
	}
	data, prob := readUpload(c)
	if prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	ext, prob := ValidateImage(data)
	if prob != nil {
		return kernel.BadRequest(c, prob.Code, prob.Message)
	}
	rel := fmt.Sprintf("payment-accounts/%d-%s%s", a.ID, randHex(6), ext)
	if err := h.d.Files.Save(rel, data); err != nil {
		return kernel.ServerError(c, err)
	}
	old := a.QRPath
	if err := h.r.SetQR(a.ID, rel, h.now()); err != nil {
		_ = h.d.Files.Remove(rel)
		return kernel.ServerError(c, err)
	}
	if old != "" {
		_ = h.d.Files.Remove(old)
	}
	h.audit(c, "staff.payment_account_qr_set", "payment_account", strconv.FormatUint(uint64(a.ID), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// DeleteQR quita el QR de la cuenta.
func (h *Handler) DeleteQR(c fiber.Ctx) error {
	a, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	if err := h.r.SetQR(a.ID, "", h.now()); err != nil {
		return kernel.ServerError(c, err)
	}
	if a.QRPath != "" {
		_ = h.d.Files.Remove(a.QRPath)
	}
	h.audit(c, "staff.payment_account_qr_removed", "payment_account", strconv.FormatUint(uint64(a.ID), 10))
	return kernel.OK(c, fiber.Map{"ok": true})
}

// ---------- comunicados ----------

// Announce publica un comunicado en la bandeja de una o varias empresas. Mismo texto, misma empresa y mismo día no se repite.
func (h *Handler) Announce(c fiber.Ctx) error {
	var req AnnouncementRequest
	if !body(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	title, ok1 := cleanText(req.Title, 200)
	text, ok2 := cleanText(req.Body, 1000)
	if title == "" || !ok1 {
		return kernel.BadRequest(c, "invalid_title", "Escriba el título del comunicado (hasta 200 caracteres).")
	}
	if !ok2 {
		return kernel.BadRequest(c, "invalid_body_text", "El texto del comunicado es demasiado largo (máximo 1000 caracteres).")
	}
	seen := map[uint]bool{}
	var ids []uint
	for _, id := range req.CompanyIDs {
		if id != 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > 500 {
		return kernel.BadRequest(c, "company_required", "Indique de 1 a 500 empresas.")
	}
	n, err := h.r.StudioCompanies(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if n != len(ids) {
		return kernel.BadRequest(c, "company_invalid", "Alguna empresa no existe o no es cliente del estudio.")
	}
	sum := sha256.Sum256([]byte(title + "\n" + text))
	digest := hex.EncodeToString(sum[:8])
	day := rules.DateOnly(h.now())
	var res AnnouncementResult
	for _, id := range ids {
		key := fmt.Sprintf("com:%s:%d:%s", digest, id, day)
		note := store.ClientNotification{CompanyID: id, Kind: store.NotifComunicado, Title: title, Body: text, DedupeKey: &key, CreatedAt: h.now()}
		created, err := store.Notify(h.d.DB, &note)
		if err != nil {
			return kernel.ServerError(c, err)
		}
		if created {
			res.Created++
		} else {
			res.Skipped++
		}
	}
	h.audit(c, "staff.announcement_published", "announcement", strconv.Itoa(res.Created))
	return kernel.Created(c, res)
}
