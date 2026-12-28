package devices

import (
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"gorm.io/gorm"
)

// Reader escritura acotada de este paquete: registra el dispositivo y lo enlaza a la sesión actual.
type Reader interface {
	Upsert(accountID uint, sessionID string, req Request, now time.Time) error
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

func (r *gormReader) Upsert(accountID uint, sessionID string, req Request, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var d store.ClientDevice
		found, err := kernel.Take(tx.Where("client_account_id = ? AND device_uid = ?", accountID, req.UID), &d)
		switch {
		case err == nil && !found:
			d = store.ClientDevice{ClientAccountID: accountID, DeviceUID: req.UID, Platform: req.Platform,
				AppVersion: req.AppVersion, OSVersion: req.OSVersion, Label: req.Label, FirstSeenAt: now, LastSeenAt: now}
			if err := tx.Create(&d).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if err := tx.Model(&d).Updates(map[string]any{"platform": req.Platform, "app_version": req.AppVersion,
				"os_version": req.OSVersion, "label": req.Label, "last_seen_at": now}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&store.ClientSession{}).Where("id = ? AND client_account_id = ?", sessionID, accountID).
			Update("device_id", d.ID).Error
	})
}
