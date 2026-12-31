package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Seguimiento asistido de SUNARP (D23, nivel 1): el estudio consulta el título a mano en SIGUELO (Síguelo Plus) y aquí se
// registra cada consulta (quién, cuándo, resultado). El sistema recuerda a diario los títulos presentados que aún no están
// inscritos y, si se desea, pasa la etapa «Aprobado RRPP» al estado consultado. NO hay consulta automática: el portal exige
// un captcha en cada consulta y no ofrece API pública (ver el estudio de factibilidad en el documento de diseño).

const (
	incSunarpTitleStage     = "titulo"
	incSunarpStatusStage    = "aprobado_rrpp"
	IncorporationSigueloURL = "https://sigueloplus.sunarp.gob.pe/"
)

type IncorporationSunarpResult struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Stage string `json:"stage"` // valor al que pasa la etapa «Aprobado RRPP» ("" = no la cambia)
}

var incSunarpResults = []IncorporationSunarpResult{
	{"presentado", "Presentado / en calificación", ""},
	{"observado", "Observado", "OBSERVADO"},
	{"liquidado", "Liquidado", "LIQUIDADO"},
	{"reingresado", "Reingresado", "REINGRESADO"},
	{"inscrito", "Inscrito", "OK"},
	{"sin_cambio", "Sin cambios", ""},
}

func incSunarpResult(key string) *IncorporationSunarpResult {
	for i := range incSunarpResults {
		if incSunarpResults[i].Key == key {
			return &incSunarpResults[i]
		}
	}
	return nil
}

type IncorporationSunarpQueryDTO struct {
	ID          uint   `json:"id"`
	TitleNumber string `json:"title_number"`
	Result      string `json:"result"`
	ResultLabel string `json:"result_label"`
	Note        string `json:"note"`
	QueriedBy   string `json:"queried_by"`
	QueriedAt   string `json:"queried_at"`
}

type IncorporationSunarpDTO struct {
	Enabled      bool                          `json:"enabled"` // el plan del expediente tiene etapa de número de título
	TitleNumber  string                        `json:"title_number"`
	Status       string                        `json:"status"` // valor actual de «Aprobado RRPP»
	Observations int                           `json:"observations"`
	Reentries    int                           `json:"reentries"`
	Queries      []IncorporationSunarpQueryDTO `json:"queries"`
	Results      []IncorporationSunarpResult   `json:"results"`
	SigueloURL   string                        `json:"siguelo_url"`
}

func (s *IncorporationService) stageValues(tx *gorm.DB, f *models.IncorporationFile, keys ...string) (map[string]string, map[string]models.IncorporationStageDef, error) {
	var defs []models.IncorporationStageDef
	if err := tx.Where("plan_id = ? AND `key` IN ?", f.PlanID, keys).Find(&defs).Error; err != nil {
		return nil, nil, err
	}
	byKey := map[string]models.IncorporationStageDef{}
	ids := []uint{}
	for _, d := range defs {
		byKey[d.Key] = d
		ids = append(ids, d.ID)
	}
	vals := map[string]string{}
	if len(ids) > 0 {
		var sts []models.IncorporationFileStage
		if err := tx.Where("file_id = ? AND stage_def_id IN ?", f.ID, ids).Find(&sts).Error; err != nil {
			return nil, nil, err
		}
		for _, st := range sts {
			for k, d := range byKey {
				if d.ID == st.StageDefID {
					vals[k] = st.Value
				}
			}
		}
	}
	return vals, byKey, nil
}

func (s *IncorporationService) GetSunarp(fileID uint) (*IncorporationSunarpDTO, error) {
	f, err := s.loadFile(database.DB, fileID)
	if err != nil {
		return nil, err
	}
	vals, defs, err := s.stageValues(database.DB, f, incSunarpTitleStage, incSunarpStatusStage)
	if err != nil {
		return nil, err
	}
	d := &IncorporationSunarpDTO{Results: incSunarpResults, SigueloURL: IncorporationSigueloURL, Queries: []IncorporationSunarpQueryDTO{}}
	_, d.Enabled = defs[incSunarpTitleStage]
	d.TitleNumber, d.Status = vals[incSunarpTitleStage], vals[incSunarpStatusStage]
	var qs []models.IncorporationSunarpQuery
	if err := database.DB.Where("file_id = ?", fileID).Order("queried_at DESC, id DESC").Limit(100).Find(&qs).Error; err != nil {
		return nil, err
	}
	uids := map[uint]bool{}
	for _, q := range qs {
		uids[q.QueriedBy] = true
	}
	names := userNames(database.DB, uids)
	for _, q := range qs {
		label := q.Result
		if r := incSunarpResult(q.Result); r != nil {
			label = r.Label
		}
		switch q.Result {
		case "observado":
			d.Observations++
		case "reingresado":
			d.Reentries++
		}
		d.Queries = append(d.Queries, IncorporationSunarpQueryDTO{ID: q.ID, TitleNumber: q.TitleNumber, Result: q.Result, ResultLabel: label, Note: q.Note, QueriedBy: names[q.QueriedBy], QueriedAt: q.QueriedAt.Format(time.RFC3339)})
	}
	return d, nil
}

type IncorporationSunarpInput struct {
	Result      string `json:"result"`
	Note        string `json:"note"`
	UpdateStage bool   `json:"update_stage"` // pasar «Aprobado RRPP» al estado consultado
}

// AddSunarpQuery registra una consulta hecha en SIGUELO y, si se pide, actualiza la etapa «Aprobado RRPP».
func (s *IncorporationService) AddSunarpQuery(fileID uint, in IncorporationSunarpInput, userID uint) error {
	res := incSunarpResult(in.Result)
	if res == nil {
		return errors.New("Elija el resultado de la consulta")
	}
	note, err := incTrim(in.Note, 255, "La nota")
	if err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, fileID, false)
		if err != nil {
			return err
		}
		vals, defs, err := s.stageValues(tx, f, incSunarpTitleStage, incSunarpStatusStage)
		if err != nil {
			return err
		}
		title := strings.TrimSpace(vals[incSunarpTitleStage])
		if title == "" {
			return errors.New("Primero registre el n.º de título del expediente")
		}
		q := models.IncorporationSunarpQuery{FileID: f.ID, TitleNumber: title, Result: res.Key, Note: note, QueriedBy: userID, QueriedAt: time.Now()}
		if err := tx.Create(&q).Error; err != nil {
			return err
		}
		if err := incAudit(tx, f.ID, userID, "sunarp", "", fmt.Sprintf("Título %s: %s", title, res.Label)); err != nil {
			return err
		}
		d, hasStage := defs[incSunarpStatusStage]
		if !in.UpdateStage || res.Stage == "" || !hasStage || vals[incSunarpStatusStage] == res.Stage {
			return nil
		}
		var cur models.IncorporationFileStage
		if tx.Where("file_id = ? AND stage_def_id = ?", f.ID, d.ID).First(&cur).Error != nil {
			cur = models.IncorporationFileStage{FileID: f.ID, StageDefID: d.ID}
		}
		if err := incAudit(tx, f.ID, userID, "stage:"+incSunarpStatusStage, cur.Value, res.Stage); err != nil {
			return err
		}
		cur.Value, cur.UpdatedBy = res.Stage, &userID
		if err := tx.Save(&cur).Error; err != nil {
			return err
		}
		return tx.Model(f).Update("row_version", gorm.Expr("row_version + 1")).Error
	})
}

// ─────────────────────────────── Títulos por consultar ───────────────────────────────

type IncorporationSunarpPendingParams struct {
	Q         string
	OnlyToday bool // solo los que no se consultaron hoy
	Page      int
	PerPage   int
}

type IncorporationSunarpPendingRow struct {
	FileID       uint    `json:"file_id"`
	Code         string  `json:"code"`
	BusinessName string  `json:"business_name"`
	TitleNumber  string  `json:"title_number"`
	Status       string  `json:"status"`
	LastAt       *string `json:"last_at,omitempty"`
	LastResult   string  `json:"last_result,omitempty"`
	LastBy       string  `json:"last_by,omitempty"`
	QueriedToday bool    `json:"queried_today"`
	Observations int     `json:"observations"`
	Reentries    int     `json:"reentries"`
}

type IncorporationSunarpPendingResult struct {
	Rows       []IncorporationSunarpPendingRow `json:"data"`
	Total      int64                           `json:"total"`
	ToQueryNow int64                           `json:"to_query_now"` // los que aún no se consultaron hoy (con el filtro de búsqueda)
	Page       int                             `json:"page"`
	PerPage    int                             `json:"per_page"`
	TotalPages int                             `json:"total_pages"`
}

func incLimaDayStart() time.Time {
	n := time.Now().In(incLimaLoc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, incLimaLoc)
}

// SunarpPending expedientes en curso con título presentado que aún no figuran como inscritos, los menos consultados primero.
func (s *IncorporationService) SunarpPending(p IncorporationSunarpPendingParams) (*IncorporationSunarpPendingResult, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > 100 {
		p.PerPage = 50
	}
	lastQ := "(SELECT MAX(q.queried_at) FROM incorporation_sunarp_queries q WHERE q.file_id = f.id)"
	base := func() *gorm.DB {
		q := database.DB.Table("incorporation_files AS f").
			Joins("JOIN incorporation_stage_defs dt ON dt.plan_id = f.plan_id AND dt.`key` = ?", incSunarpTitleStage).
			Joins("JOIN incorporation_file_stages st ON st.file_id = f.id AND st.stage_def_id = dt.id AND st.value <> ''").
			Joins("LEFT JOIN incorporation_stage_defs da ON da.plan_id = f.plan_id AND da.`key` = ?", incSunarpStatusStage).
			Joins("LEFT JOIN incorporation_file_stages sa ON sa.file_id = f.id AND sa.stage_def_id = da.id").
			Where("f.deleted_at IS NULL AND f.status = ? AND COALESCE(sa.value, '') <> 'OK'", models.IncorporationStatusEnCurso)
		if t := strings.TrimSpace(p.Q); t != "" {
			like := "%" + escapeLike(t) + "%"
			q = q.Where("f.business_name LIKE ? OR st.value LIKE ? OR f.ruc LIKE ?", like, like, like)
		}
		return q
	}
	dayStart := incLimaDayStart()
	var total, toQuery int64
	if err := base().Count(&total).Error; err != nil {
		return nil, err
	}
	if err := base().Where(lastQ+" IS NULL OR "+lastQ+" < ?", dayStart).Count(&toQuery).Error; err != nil {
		return nil, err
	}
	list := base()
	count := total
	if p.OnlyToday {
		list = list.Where(lastQ+" IS NULL OR "+lastQ+" < ?", dayStart)
		count = toQuery
	}
	type rawRow struct {
		ID           uint
		PlanID       uint
		Number       int
		BusinessName string
		Title        string
		Rrpp         string
	}
	var raws []rawRow
	if err := list.Select("f.id AS id, f.plan_id AS plan_id, f.number AS number, f.business_name AS business_name, st.value AS title, COALESCE(sa.value, '') AS rrpp").
		Order("(" + lastQ + " IS NULL) DESC, " + lastQ + " ASC, f.id ASC").
		Offset((p.Page - 1) * p.PerPage).Limit(p.PerPage).Scan(&raws).Error; err != nil {
		return nil, err
	}
	var plans []models.IncorporationPlan
	_ = database.DB.Find(&plans).Error
	codes := map[uint]string{}
	for _, pl := range plans {
		codes[pl.ID] = pl.Code
	}
	ids := make([]uint, 0, len(raws))
	for _, r := range raws {
		ids = append(ids, r.ID)
	}
	queries := map[uint][]models.IncorporationSunarpQuery{}
	uids := map[uint]bool{}
	if len(ids) > 0 {
		var qs []models.IncorporationSunarpQuery
		if err := database.DB.Where("file_id IN ?", ids).Order("queried_at DESC, id DESC").Find(&qs).Error; err != nil {
			return nil, err
		}
		for _, q := range qs {
			queries[q.FileID] = append(queries[q.FileID], q)
			uids[q.QueriedBy] = true
		}
	}
	names := userNames(database.DB, uids)
	out := &IncorporationSunarpPendingResult{Rows: []IncorporationSunarpPendingRow{}, Total: count, ToQueryNow: toQuery, Page: p.Page, PerPage: p.PerPage}
	for _, r := range raws {
		row := IncorporationSunarpPendingRow{FileID: r.ID, Code: fmt.Sprintf("%s-%d", codes[r.PlanID], r.Number), BusinessName: r.BusinessName, TitleNumber: r.Title, Status: r.Rrpp}
		qs := queries[r.ID]
		for i, q := range qs {
			if i == 0 {
				at := q.QueriedAt.Format(time.RFC3339)
				row.LastAt, row.LastBy, row.QueriedToday = &at, names[q.QueriedBy], !q.QueriedAt.Before(dayStart)
				row.LastResult = q.Result
				if res := incSunarpResult(q.Result); res != nil {
					row.LastResult = res.Label
				}
			}
			switch q.Result {
			case "observado":
				row.Observations++
			case "reingresado":
				row.Reentries++
			}
		}
		out.Rows = append(out.Rows, row)
	}
	out.TotalPages = int((count + int64(p.PerPage) - 1) / int64(p.PerPage))
	if out.TotalPages < 1 {
		out.TotalPages = 1
	}
	return out, nil
}
