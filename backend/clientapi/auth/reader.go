package auth

import (
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"gorm.io/gorm"
)

// Reader acceso a datos de este paquete (interfaz pequeña; la implementación GORM y los dobles de prueba son
// intercambiables). Pese al nombre del archivo, aquí también se escribe: es el único paquete que abre y cierra sesiones.
type Reader interface {
	AccountByUsername(username string) (*store.ClientAccount, error) // nil, nil si no existe
	AccountByID(id uint) (*store.ClientAccount, error)
	RecordFailure(id uint, now time.Time, lockAfter int, lockFor time.Duration) error
	RecordSuccess(id uint, now time.Time) error
	CreateSession(s *store.ClientSession, dev DeviceInfo, now time.Time) error
	SessionByRefresh(hash string) (*store.ClientSession, error)     // nil, nil si no existe
	SessionByPrevRefresh(hash string) (*store.ClientSession, error) // nil, nil si no existe
	Rotate(s *store.ClientSession, oldHash, newHash string, expires, now time.Time) (bool, error)
	RevokeSession(id, reason string, now time.Time) error
	RevokeFamily(family, reason string, now time.Time) error
	RevokeOtherSessions(accountID uint, keepSessionID, reason string, now time.Time) error
	SetPassword(accountID uint, hash string, now time.Time) error
	AcceptTerms(accountID uint, now time.Time) error
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

// one devuelve la primera fila o nil si no existe (sin generar ErrRecordNotFound).
func one[T any](q *gorm.DB, v *T) (*T, error) {
	found, err := kernel.Take(q, v)
	if err != nil || !found {
		return nil, err
	}
	return v, nil
}

func (r *gormReader) AccountByUsername(username string) (*store.ClientAccount, error) {
	var a store.ClientAccount
	return one(r.db.Where("username = ?", username), &a)
}

func (r *gormReader) AccountByID(id uint) (*store.ClientAccount, error) {
	var a store.ClientAccount
	return one(r.db.Where("id = ?", id), &a)
}

// RecordFailure suma un intento fallido; al llegar a lockAfter bloquea la cuenta lockFor y reinicia el contador.
func (r *gormReader) RecordFailure(id uint, now time.Time, lockAfter int, lockFor time.Duration) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var a store.ClientAccount
		if found, err := kernel.Take(tx.Select("id", "failed_attempts").Where("id = ?", id), &a); err != nil || !found {
			return err
		}
		upd := map[string]any{"failed_attempts": a.FailedAttempts + 1}
		if a.FailedAttempts+1 >= lockAfter {
			upd["failed_attempts"] = 0
			upd["locked_until"] = now.Add(lockFor)
		}
		return tx.Model(&store.ClientAccount{}).Where("id = ?", id).Updates(upd).Error
	})
}

func (r *gormReader) RecordSuccess(id uint, now time.Time) error {
	return r.db.Model(&store.ClientAccount{}).Where("id = ?", id).Updates(map[string]any{
		"failed_attempts": 0, "locked_until": nil, "last_login_at": now,
	}).Error
}

// CreateSession guarda la sesión y registra (o actualiza) el dispositivo.
func (r *gormReader) CreateSession(s *store.ClientSession, dev DeviceInfo, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if dev.UID != "" {
			var d store.ClientDevice
			found, err := kernel.Take(tx.Where("client_account_id = ? AND device_uid = ?", s.ClientAccountID, dev.UID), &d)
			switch {
			case err == nil && !found:
				d = store.ClientDevice{
					ClientAccountID: s.ClientAccountID, DeviceUID: dev.UID, Platform: dev.Platform, AppVersion: dev.AppVersion,
					OSVersion: dev.OSVersion, Label: dev.Label, FirstSeenAt: now, LastSeenAt: now,
				}
				if err := tx.Create(&d).Error; err != nil {
					return err
				}
			case err != nil:
				return err
			default:
				if err := tx.Model(&d).Updates(map[string]any{
					"platform": dev.Platform, "app_version": dev.AppVersion, "os_version": dev.OSVersion,
					"label": dev.Label, "last_seen_at": now,
					// Un inicio de sesión válido desde el mismo teléfono lo vuelve a habilitar: revocar cierra sus sesiones,
					// no lo bloquea (para cortar el acceso, desactivar la cuenta o restablecer su contraseña).
					"revoked_at": nil,
				}).Error; err != nil {
					return err
				}
			}
			s.DeviceID = &d.ID
		}
		return tx.Create(s).Error
	})
}

func (r *gormReader) SessionByRefresh(hash string) (*store.ClientSession, error) {
	var s store.ClientSession
	return one(r.db.Where("refresh_hash = ?", hash), &s)
}

func (r *gormReader) SessionByPrevRefresh(hash string) (*store.ClientSession, error) {
	var s store.ClientSession
	return one(r.db.Where("prev_refresh_hash = ?", hash), &s)
}

// Rotate cambia el refresh de la sesión (el anterior queda como PrevRefreshHash) y extiende su vencimiento. Devuelve false
// si otro request ya lo rotó (la condición sobre oldHash protege de usos simultáneos).
func (r *gormReader) Rotate(s *store.ClientSession, oldHash, newHash string, expires, now time.Time) (bool, error) {
	res := r.db.Model(&store.ClientSession{}).
		Where("id = ? AND refresh_hash = ? AND revoked_at IS NULL", s.ID, oldHash).
		Updates(map[string]any{
			"refresh_hash": newHash, "prev_refresh_hash": oldHash, "expires_at": expires, "last_used_at": now,
		})
	return res.RowsAffected == 1, res.Error
}

func (r *gormReader) RevokeSession(id, reason string, now time.Time) error {
	return r.db.Model(&store.ClientSession{}).Where("id = ? AND revoked_at IS NULL", id).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": reason}).Error
}

func (r *gormReader) RevokeFamily(family, reason string, now time.Time) error {
	return r.db.Model(&store.ClientSession{}).Where("refresh_family = ? AND revoked_at IS NULL", family).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": reason}).Error
}

func (r *gormReader) RevokeOtherSessions(accountID uint, keepSessionID, reason string, now time.Time) error {
	return r.db.Model(&store.ClientSession{}).
		Where("client_account_id = ? AND id <> ? AND revoked_at IS NULL", accountID, keepSessionID).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": reason}).Error
}

func (r *gormReader) SetPassword(accountID uint, hash string, now time.Time) error {
	return r.db.Model(&store.ClientAccount{}).Where("id = ?", accountID).Updates(map[string]any{
		"password_hash": hash, "must_change_password": false, "temp_password_expires_at": nil,
		"password_changed_at": now, "failed_attempts": 0, "locked_until": nil,
	}).Error
}

func (r *gormReader) AcceptTerms(accountID uint, now time.Time) error {
	return r.db.Model(&store.ClientAccount{}).Where("id = ?", accountID).
		Updates(map[string]any{"terms_accepted_at": now, "privacy_accepted_at": now}).Error
}
