package notifications

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Reader lecturas y la única escritura de este paquete (marcar como leídas).
type Reader interface {
	List(companyID, accountID uint, unreadOnly bool, page, perPage int) ([]row, int, error)
	MarkRead(companyID, accountID uint, ids []uint, all bool, now time.Time) (int, error)
	Unread(companyID, accountID uint) (int, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type row struct {
	ID        uint
	Kind      string
	Title     string
	Body      string
	RefType   string
	RefID     string
	CreatedAt time.Time
	ReadAt    *time.Time
}

const unreadCond = "NOT EXISTS (SELECT 1 FROM client_notification_reads r WHERE r.notification_id = n.id AND r.client_account_id = ?)"

func (r *gormReader) List(companyID, accountID uint, unreadOnly bool, page, perPage int) ([]row, int, error) {
	base := r.db.Table("client_notifications AS n").Where("n.company_id = ?", companyID)
	if unreadOnly {
		base = base.Where(unreadCond, accountID)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []row
	err := base.Session(&gorm.Session{}).
		Select("n.id AS id, n.kind AS kind, n.title AS title, n.body AS body, n.ref_type AS ref_type, n.ref_id AS ref_id, n.created_at AS created_at, rd.read_at AS read_at").
		Joins("LEFT JOIN client_notification_reads AS rd ON rd.notification_id = n.id AND rd.client_account_id = ?", accountID).
		Order("n.created_at DESC, n.id DESC").Limit(perPage).Offset((page - 1) * perPage).Scan(&rows).Error
	return rows, int(total), err
}

func (r *gormReader) Unread(companyID, accountID uint) (int, error) {
	var n int64
	err := r.db.Table("client_notifications AS n").Where("n.company_id = ?", companyID).Where(unreadCond, accountID).Count(&n).Error
	return int(n), err
}

// MarkRead marca como leídos solo avisos de la empresa activa (los ids de otra empresa se ignoran).
func (r *gormReader) MarkRead(companyID, accountID uint, ids []uint, all bool, now time.Time) (int, error) {
	q := r.db.Table("client_notifications AS n").Select("n.id").Where("n.company_id = ?", companyID).Where(unreadCond, accountID)
	if !all {
		if len(ids) == 0 {
			return 0, nil
		}
		q = q.Where("n.id IN ?", ids)
	}
	var found []uint
	if err := q.Scan(&found).Error; err != nil {
		return 0, err
	}
	if len(found) == 0 {
		return 0, nil
	}
	type readRow struct {
		NotificationID  uint
		ClientAccountID uint
		ReadAt          time.Time
	}
	rows := make([]readRow, 0, len(found))
	for _, id := range found {
		rows = append(rows, readRow{NotificationID: id, ClientAccountID: accountID, ReadAt: now})
	}
	err := r.db.Table("client_notification_reads").Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	return len(found), err
}
