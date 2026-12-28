package manage

import (
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"gorm.io/gorm"
)

// Reader acceso a datos de la administración.
type Reader interface {
	Settings() (store.ClientAppSettings, error)
	SaveSettings(s store.ClientAppSettings) error
	UserExists(id uint) (bool, error)
	Profiles() ([]profileRow, error)
	Profile(userID uint) (*store.ClientTeamProfile, error)
	SaveProfile(p *store.ClientTeamProfile) error
	DeleteProfile(userID uint) error
	SetPhoto(userID uint, path string, actor *uint, now time.Time) error
	Accounts(documentType string) ([]store.ClientPaymentAccount, error)
	Account(id uint) (*store.ClientPaymentAccount, error)
	SaveAccount(a *store.ClientPaymentAccount) error
	DeleteAccount(id uint) error
	SetQR(id uint, path string, now time.Time) error
	StudioCompanies(ids []uint) (int, error)
	PublishAnnouncement(a *store.ClientAnnouncement, companyIDs []uint, keyFor func(companyID uint) string, now time.Time) (AnnouncementResult, error)
	Announcements(page, perPage int) ([]announcementRow, int, error)
	RetireAnnouncement(id uint, actor *uint, now time.Time) (removed int, found bool, err error)
	EligibleStaff() ([]EligibleStaffDTO, error)
	Log(row store.ClientAccessLog) error
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

func (r *gormReader) Settings() (store.ClientAppSettings, error) {
	var s store.ClientAppSettings
	found, err := kernel.Take(r.db.Order("id ASC"), &s)
	if err == nil && !found {
		s = store.ClientAppSettings{OfficeHoursText: store.DefaultOfficeHours}
	}
	return s, err
}

func (r *gormReader) SaveSettings(s store.ClientAppSettings) error {
	if s.ID == 0 {
		return r.db.Create(&s).Error
	}
	return r.db.Save(&s).Error
}

func (r *gormReader) UserExists(id uint) (bool, error) {
	var n int64
	err := r.db.Table("users").Where("id = ? AND deleted_at IS NULL", id).Count(&n).Error
	return n > 0, err
}

type profileRow struct {
	store.ClientTeamProfile
	UserName string
}

func (r *gormReader) Profiles() ([]profileRow, error) {
	var rows []profileRow
	err := r.db.Table("client_team_profiles AS p").
		Select("p.*, u.name AS user_name").
		Joins("LEFT JOIN users AS u ON u.id = p.user_id").
		Order("p.display_name ASC, p.id ASC").Scan(&rows).Error
	return rows, err
}

func (r *gormReader) Profile(userID uint) (*store.ClientTeamProfile, error) {
	var p store.ClientTeamProfile
	found, err := kernel.Take(r.db.Where("user_id = ?", userID), &p)
	if err != nil || !found {
		return nil, err
	}
	return &p, nil
}

func (r *gormReader) SaveProfile(p *store.ClientTeamProfile) error {
	if p.ID == 0 {
		return r.db.Create(p).Error
	}
	return r.db.Save(p).Error
}

func (r *gormReader) DeleteProfile(userID uint) error {
	return r.db.Where("user_id = ?", userID).Delete(&store.ClientTeamProfile{}).Error
}

func (r *gormReader) SetPhoto(userID uint, path string, actor *uint, now time.Time) error {
	return r.db.Model(&store.ClientTeamProfile{}).Where("user_id = ?", userID).
		Updates(map[string]any{"photo_path": path, "updated_by_user_id": actor, "updated_at": now}).Error
}

func (r *gormReader) Accounts(documentType string) ([]store.ClientPaymentAccount, error) {
	q := r.db.Order("document_type ASC, sort_order ASC, id ASC")
	if documentType != "" {
		q = q.Where("document_type = ?", documentType)
	}
	var rows []store.ClientPaymentAccount
	err := q.Find(&rows).Error
	return rows, err
}

func (r *gormReader) Account(id uint) (*store.ClientPaymentAccount, error) {
	var a store.ClientPaymentAccount
	found, err := kernel.Take(r.db.Where("id = ?", id), &a)
	if err != nil || !found {
		return nil, err
	}
	return &a, nil
}

func (r *gormReader) SaveAccount(a *store.ClientPaymentAccount) error {
	if a.ID == 0 {
		return r.db.Create(a).Error
	}
	return r.db.Save(a).Error
}

func (r *gormReader) DeleteAccount(id uint) error {
	return r.db.Where("id = ?", id).Delete(&store.ClientPaymentAccount{}).Error
}

func (r *gormReader) SetQR(id uint, path string, now time.Time) error {
	return r.db.Model(&store.ClientPaymentAccount{}).Where("id = ?", id).
		Updates(map[string]any{"qr_path": path, "updated_at": now}).Error
}

// StudioCompanies cuántas de las empresas dadas existen, no están eliminadas y son clientes del estudio.
func (r *gormReader) StudioCompanies(ids []uint) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int64
	err := r.db.Table("companies").Where("id IN ? AND deleted_at IS NULL AND client_type = ?", ids, "estudio").Count(&n).Error
	return int(n), err
}

func (r *gormReader) Log(row store.ClientAccessLog) error { return r.db.Create(&row).Error }

// PublishAnnouncement crea el comunicado y un aviso por empresa en UNA transacción. Los avisos repetidos (misma clave de no
// duplicados) se omiten; si no se creó ninguno nuevo, no queda un comunicado vacío (a.ID vuelve a 0).
func (r *gormReader) PublishAnnouncement(a *store.ClientAnnouncement, companyIDs []uint, keyFor func(uint) string, now time.Time) (AnnouncementResult, error) {
	var res AnnouncementResult
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res = AnnouncementResult{}
		if err := tx.Create(a).Error; err != nil {
			return err
		}
		for _, id := range companyIDs {
			key := keyFor(id)
			n := store.ClientNotification{CompanyID: id, Kind: store.NotifComunicado, Title: a.Title, Body: a.Body, DedupeKey: &key,
				AnnouncementID: &a.ID, CreatedAt: now}
			created, err := store.Notify(tx, &n)
			if err != nil {
				return err
			}
			if created {
				res.Created++
			} else {
				res.Skipped++
			}
		}
		if res.Created == 0 {
			if err := tx.Delete(&store.ClientAnnouncement{}, a.ID).Error; err != nil {
				return err
			}
			a.ID = 0
		}
		return nil
	})
	return res, err
}

type announcementRow struct {
	ID           uint
	Title        string
	Body         string
	CreatedAt    time.Time
	CompanyCount int
	PublishedBy  string
}

// Announcements comunicados no retirados que aún tienen avisos, del más reciente al más antiguo.
func (r *gormReader) Announcements(page, perPage int) ([]announcementRow, int, error) {
	base := r.db.Table("client_announcements AS a").Where("a.retired_at IS NULL").
		Where("EXISTS (SELECT 1 FROM client_notifications n WHERE n.announcement_id = a.id)")
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []announcementRow
	err := base.Session(&gorm.Session{}).
		Select("a.id AS id, a.title AS title, a.body AS body, a.created_at AS created_at, COALESCE(u.name, '') AS published_by, " +
			"(SELECT COUNT(DISTINCT n.company_id) FROM client_notifications n WHERE n.announcement_id = a.id) AS company_count").
		Joins("LEFT JOIN users AS u ON u.id = a.created_by_user_id").
		Order("a.created_at DESC, a.id DESC").Limit(perPage).Offset((page - 1) * perPage).Scan(&rows).Error
	return rows, int(total), err
}

// RetireAnnouncement marca el comunicado como retirado y borra sus avisos (y las marcas de lectura) de las bandejas, todo en una
// transacción. found=false si no existe o ya estaba retirado (el UPDATE condicionado hace de cerrojo ante dos retiros a la vez).
func (r *gormReader) RetireAnnouncement(id uint, actor *uint, now time.Time) (int, bool, error) {
	var removed int
	var found bool
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&store.ClientAnnouncement{}).Where("id = ? AND retired_at IS NULL", id).
			Updates(map[string]any{"retired_at": now, "retired_by_user_id": actor})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		found = true
		if err := tx.Exec("DELETE FROM client_notification_reads WHERE notification_id IN (SELECT id FROM client_notifications WHERE announcement_id = ?)", id).Error; err != nil {
			return err
		}
		del := tx.Where("announcement_id = ?", id).Delete(&store.ClientNotification{})
		removed = int(del.RowsAffected)
		return del.Error
	})
	return removed, found, err
}

// Permisos que habilitan a una persona para figurar en el equipo de una empresa (mismos que valida la ficha de la empresa:
// alcance de todo el estudio, o asignarse como contador / asistente). Se repiten aquí como texto porque este módulo no importa
// el paquete rbac del ERP; la prueba de independencia lo vigila.
var eligiblePermissions = []string{"access.studio", "companies.assign_accountant", "companies.assign_assistant"}

// EligibleStaff usuarios activos con alguno de esos permisos (vía user_roles → role_permissions) con los nombres de sus roles.
func (r *gormReader) EligibleStaff() ([]EligibleStaffDTO, error) {
	var users []struct {
		ID   uint
		Name string
	}
	err := r.db.Table("users AS u").Select("u.id AS id, u.name AS name").
		Where("u.deleted_at IS NULL AND u.active = ?", true).
		Where(`EXISTS (SELECT 1 FROM user_roles ur
			JOIN role_permissions rp ON rp.role_id = ur.role_id
			JOIN permissions p ON p.id = rp.permission_id
			WHERE ur.user_id = u.id AND p.code IN ?)`, eligiblePermissions).
		Order("u.name ASC, u.id ASC").Limit(500).Scan(&users).Error
	if err != nil {
		return nil, err
	}
	out := make([]EligibleStaffDTO, 0, len(users))
	if len(users) == 0 {
		return out, nil
	}
	ids := make([]uint, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	var roles []struct {
		UserID uint
		Name   string
	}
	if err := r.db.Table("user_roles AS ur").Select("ur.user_id AS user_id, ro.name AS name").
		Joins("JOIN roles AS ro ON ro.id = ur.role_id").Where("ur.user_id IN ?", ids).Order("ro.name ASC").Scan(&roles).Error; err != nil {
		return nil, err
	}
	byUser := map[uint][]string{}
	for _, ro := range roles {
		byUser[ro.UserID] = append(byUser[ro.UserID], ro.Name)
	}
	for _, u := range users {
		out = append(out, EligibleStaffDTO{ID: u.ID, Name: u.Name, Role: strings.Join(byUser[u.ID], ", ")})
	}
	return out, nil
}
