// Package store contiene las tablas nuevas client_* de la app de clientes (ZContable Clientes).
//
// Es compartido por los paquetes de pantalla y por las rutas del personal (clientapi/access). No importa nada del
// ERP (ni models, ni services): solo GORM. Los datos que el cliente ve de otras áreas (documents, payments, ...) se
// leen con filas propias en cada paquete de pantalla; aquí viven únicamente las tablas del propio módulo.
package store

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Models todas las tablas del módulo, en el orden de migración (las usa database.AutoMigrate y las pruebas).
func Models() []any {
	return []any{
		&ClientAccount{},
		&ClientAccountCompany{},
		&ClientSession{},
		&ClientDevice{},
		&ClientAccessLog{},
		&ClientNotification{},
		&ClientNotificationRead{},
		&ClientAnnouncement{},
		&ClientAppSettings{},
		&ClientTeamProfile{},
		&ClientPaymentAccount{},
	}
}

// ClientAccount persona que usa la app (la crea el estudio). Sin correo: el canal de entrega es WhatsApp a mano (D-3).
type ClientAccount struct {
	ID       uint   `gorm:"primaryKey"`
	Username string `gorm:"size:60;not null;uniqueIndex"` // siempre en minúsculas
	Name     string `gorm:"size:255;not null"`
	Phone    string `gorm:"size:50"`
	// PasswordHash bcrypt. Nunca sale en ninguna respuesta ni bitácora.
	PasswordHash string `gorm:"size:100;not null"`
	// MustChangePassword la clave la puso el estudio: debe cambiarla antes de usar la app.
	MustChangePassword    bool `gorm:"not null;default:false"`
	TempPasswordExpiresAt *time.Time
	PasswordChangedAt     *time.Time
	FailedAttempts        int `gorm:"not null;default:0"`
	LockedUntil           *time.Time
	Active                bool `gorm:"not null;default:true"`
	TermsAcceptedAt       *time.Time
	PrivacyAcceptedAt     *time.Time
	LastLoginAt           *time.Time
	CreatedByUserID       *uint
	CreatedAt             time.Time
	UpdatedAt             time.Time
	DeletedAt             gorm.DeletedAt `gorm:"index"`
}

func (ClientAccount) TableName() string { return "client_accounts" }

// ClientAccountCompany vínculo cuenta ↔ empresa. SIN rol ni permisos: lo único que acota lo que ve una cuenta.
type ClientAccountCompany struct {
	ID              uint `gorm:"primaryKey"`
	ClientAccountID uint `gorm:"not null;uniqueIndex:ux_client_acc_co,priority:1"`
	CompanyID       uint `gorm:"not null;uniqueIndex:ux_client_acc_co,priority:2;index"`
	Active          bool `gorm:"not null;default:true"`
	CreatedByUserID *uint
	CreatedAt       time.Time
}

func (ClientAccountCompany) TableName() string { return "client_account_companies" }

// ClientSession una sesión por dispositivo. El refresh es opaco: solo se guarda su hash (SHA-256).
type ClientSession struct {
	ID              string `gorm:"size:36;primaryKey"`
	ClientAccountID uint   `gorm:"not null;index"`
	DeviceID        *uint  `gorm:"index"`
	RefreshHash     string `gorm:"size:64;not null;index"`
	// PrevRefreshHash el refresh anterior (ya usado): si alguien lo presenta de nuevo, el token fue robado o copiado y
	// se revoca toda la familia.
	PrevRefreshHash string `gorm:"size:64;index"`
	RefreshFamily   string `gorm:"size:36;not null;index"`
	ExpiresAt       time.Time
	LastUsedAt      time.Time
	IP              string `gorm:"size:64"`
	UserAgent       string `gorm:"size:255"`
	RevokedAt       *time.Time
	RevokedReason   string `gorm:"size:40"`
	CreatedAt       time.Time
}

func (ClientSession) TableName() string { return "client_sessions" }

// ClientDevice dispositivo conocido de una cuenta (sin token de push: no hay FCM, D-5).
type ClientDevice struct {
	ID              uint   `gorm:"primaryKey"`
	ClientAccountID uint   `gorm:"not null;uniqueIndex:ux_client_dev,priority:1"`
	DeviceUID       string `gorm:"size:100;not null;uniqueIndex:ux_client_dev,priority:2"`
	Platform        string `gorm:"size:20"`
	AppVersion      string `gorm:"size:30"`
	OSVersion       string `gorm:"size:30"`
	Label           string `gorm:"size:100"`
	FirstSeenAt     time.Time
	LastSeenAt      time.Time
	RevokedAt       *time.Time
}

func (ClientDevice) TableName() string { return "client_devices" }

// ClientAccessLog bitácora de lecturas sensibles del cliente y de acciones del personal sobre los accesos.
// Nunca guarda contraseñas, hashes ni datos personales.
type ClientAccessLog struct {
	ID              uint `gorm:"primaryKey"`
	ClientAccountID uint `gorm:"index"`
	CompanyID       *uint
	SessionID       string `gorm:"size:36"`
	// ActorUserID personal del estudio que hizo la acción (solo en acciones de gestión de accesos).
	ActorUserID *uint
	Action      string `gorm:"size:60;not null"`
	Resource    string `gorm:"size:120"`
	ResourceID  string `gorm:"size:60"`
	IP          string `gorm:"size:64"`
	CreatedAt   time.Time
}

func (ClientAccessLog) TableName() string { return "client_access_log" }

// Tipos de notificación (pantalla 14).
const (
	NotifLiquidacion = "liquidacion"
	NotifPago        = "pago"
	NotifVencimiento = "vencimiento"
	NotifDocumento   = "documento"
	NotifComunicado  = "comunicado"
)

// ClientNotification aviso de la bandeja del cliente, por empresa (lo escribe el estudio o un disparador del ERP).
type ClientNotification struct {
	ID        uint   `gorm:"primaryKey"`
	CompanyID uint   `gorm:"not null;index"`
	Kind      string `gorm:"size:30;not null"`
	Title     string `gorm:"size:200;not null"`
	Body      string `gorm:"size:1000"`
	RefType   string `gorm:"size:30"`
	RefID     string `gorm:"size:40"`
	// DedupeKey evita avisos repetidos (p. ej. «liq:123»): índice único; NULL (comunicados manuales) no se compara. Los
	// disparadores usan Notify, que ignora el segundo intento con la misma clave.
	DedupeKey *string `gorm:"size:80;uniqueIndex:ux_client_notif_dedupe"`
	// AnnouncementID comunicado al que pertenece el aviso (kind = comunicado). NULL en los avisos automáticos y en los
	// comunicados anteriores a esta columna, hasta que BackfillAnnouncements los agrupa.
	AnnouncementID *uint `gorm:"index"`
	CreatedAt      time.Time
}

func (ClientNotification) TableName() string { return "client_notifications" }

// Notify escribe un aviso en la bandeja de una empresa. Si n.DedupeKey ya existe no hace nada y devuelve created=false, de modo
// que un disparador puede ejecutarse dos veces (o desde dos instancias) sin duplicar el aviso.
func Notify(db *gorm.DB, n *ClientNotification) (created bool, err error) {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(n)
	return res.RowsAffected > 0, res.Error
}

// ClientNotificationRead marca de lectura por cuenta.
type ClientNotificationRead struct {
	ID              uint      `gorm:"primaryKey"`
	NotificationID  uint      `gorm:"not null;uniqueIndex:ux_client_notif_read,priority:1"`
	ClientAccountID uint      `gorm:"not null;uniqueIndex:ux_client_notif_read,priority:2"`
	ReadAt          time.Time `gorm:"not null"`
}

func (ClientNotificationRead) TableName() string { return "client_notification_reads" }

// ClientAnnouncement un comunicado publicado por el personal: agrupa los avisos (uno por empresa) creados en una misma
// publicación, para poder listarlo y retirarlo. Retirar = borrar sus avisos de las bandejas; la fila queda con RetiredAt
// como constancia (y deja de listarse).
type ClientAnnouncement struct {
	ID              uint   `gorm:"primaryKey"`
	Title           string `gorm:"size:200;not null"`
	Body            string `gorm:"size:1000"`
	CreatedByUserID *uint
	CreatedAt       time.Time `gorm:"index"`
	RetiredAt       *time.Time
	RetiredByUserID *uint
}

func (ClientAnnouncement) TableName() string { return "client_announcements" }

// peruZone Perú no usa horario de verano: UTC-5 fijo (evita depender de la base de zonas horarias para agrupar por día).
var peruZone = time.FixedZone("PET", -5*3600)

// BackfillAnnouncements agrupa en comunicados los avisos de tipo «comunicado» que aún no tienen announcement_id (los publicados
// antes de existir la tabla). Un grupo = mismo título, mismo texto y mismo día (hora de Lima), que es lo que una publicación a
// varias empresas genera. Es idempotente: tras correr, ya no quedan avisos sin comunicado. Devuelve cuántos comunicados creó.
// Los comunicados antiguos quedan sin autor (CreatedByUserID nulo): no hay forma fiable de saberlo.
func BackfillAnnouncements(db *gorm.DB) (int, error) {
	var rows []struct {
		ID        uint
		Title     string
		Body      string
		CreatedAt time.Time
	}
	if err := db.Model(&ClientNotification{}).Select("id, title, body, created_at").
		Where("kind = ? AND announcement_id IS NULL", NotifComunicado).Order("id ASC").Scan(&rows).Error; err != nil {
		return 0, err
	}
	type group struct {
		title, body string
		first       time.Time
		ids         []uint
	}
	var order []string
	groups := map[string]*group{}
	for _, r := range rows {
		key := r.Title + "\x00" + r.Body + "\x00" + r.CreatedAt.In(peruZone).Format("2006-01-02")
		g := groups[key]
		if g == nil {
			g = &group{title: r.Title, body: r.Body, first: r.CreatedAt}
			groups[key] = g
			order = append(order, key)
		}
		if r.CreatedAt.Before(g.first) {
			g.first = r.CreatedAt
		}
		g.ids = append(g.ids, r.ID)
	}
	created := 0
	for _, key := range order {
		g := groups[key]
		err := db.Transaction(func(tx *gorm.DB) error {
			a := ClientAnnouncement{Title: g.title, Body: g.body, CreatedAt: g.first}
			if err := tx.Create(&a).Error; err != nil {
				return err
			}
			for i := 0; i < len(g.ids); i += 500 {
				end := min(i+500, len(g.ids))
				if err := tx.Model(&ClientNotification{}).Where("id IN ? AND announcement_id IS NULL", g.ids[i:end]).
					Update("announcement_id", a.ID).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// ClientAppSettings una sola fila: datos del estudio para la app e interruptores globales (no por usuario).
type ClientAppSettings struct {
	ID              uint   `gorm:"primaryKey"`
	OfficeHoursText string `gorm:"size:255"`
	WhatsappNumber  string `gorm:"size:30"`
	// AssistantEnabled / IndicatorsEnabled apagan una función para TODOS los clientes (no hay permisos por usuario).
	AssistantEnabled  bool `gorm:"not null;default:false"`
	IndicatorsEnabled bool `gorm:"not null;default:false"`
	UpdatedAt         time.Time
}

func (ClientAppSettings) TableName() string { return "client_app_settings" }

// DefaultOfficeHours horario inicial acordado con el estudio (E-12); se edita desde el ERP.
const DefaultOfficeHours = "Lun–vie 9:00–18:00 · Sáb 9:00–13:00"

// ClientTeamProfile perfil público de una persona del personal (pantalla 17), con su consentimiento (Visible).
type ClientTeamProfile struct {
	ID              uint   `gorm:"primaryKey"`
	UserID          uint   `gorm:"not null;uniqueIndex"`
	DisplayName     string `gorm:"size:150;not null"`
	RoleLabel       string `gorm:"size:100"`
	WorkPhone       string `gorm:"size:50"`
	WorkEmail       string `gorm:"size:255"`
	PhotoPath       string `gorm:"size:255"`
	Visible         bool   `gorm:"not null;default:false"`
	UpdatedByUserID *uint
	UpdatedAt       time.Time
}

func (ClientTeamProfile) TableName() string { return "client_team_profiles" }

// EnsureDefaults crea la fila única de client_app_settings con los valores iniciales si aún no existe.
func EnsureDefaults(db *gorm.DB) error {
	var n int64
	if err := db.Model(&ClientAppSettings{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return db.Create(&ClientAppSettings{OfficeHoursText: DefaultOfficeHours, UpdatedAt: time.Now()}).Error
}

// ClientPaymentAccount cuenta bancaria del estudio ya estructurada (D-35): banco, número y CCI por separado, para que la
// app pueda ofrecer «Copiar» por cuenta. Hay un juego por tipo de cobro de la liquidación: «rh» o «factura». Mientras no
// haya cuentas estructuradas para un juego, la pantalla Pagar cae al texto libre de firm_config.
type ClientPaymentAccount struct {
	ID            uint   `gorm:"primaryKey"`
	DocumentType  string `gorm:"size:20;not null;default:'rh';index"` // rh | factura
	Bank          string `gorm:"size:100;not null"`
	Holder        string `gorm:"size:150"`
	AccountType   string `gorm:"size:40"` // p. ej. «Cuenta corriente soles»
	AccountNumber string `gorm:"size:40"`
	CCI           string `gorm:"column:cci;size:40"`
	// QRPath imagen QR opcional de la cuenta (Yape/Plin), en la carpeta privada; vacío si no tiene.
	QRPath    string `gorm:"column:qr_path;size:255"`
	SortOrder int    `gorm:"not null;default:0"`
	Active    bool   `gorm:"not null;default:true"`
	UpdatedAt time.Time
}

func (ClientPaymentAccount) TableName() string { return "client_payment_accounts" }
