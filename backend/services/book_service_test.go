package services

import (
	"os"
	"strings"
	"testing"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"
)

const testPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func setupBooksTest(t *testing.T) (*BookService, models.Company, models.Company) {
	t.Helper()
	db := setupCompanyRucTestDB(t)
	if err := db.AutoMigrate(&models.BookType{}, &models.Book{}, &models.BookLoan{}, &models.BookLoanItem{}); err != nil {
		t.Fatal(err)
	}
	config.AppConfig = &config.Config{StoragePath: t.TempDir()}
	if err := SeedBookTypes(db); err != nil {
		t.Fatal(err)
	}
	mk := func(code, ruc, name string) models.Company {
		co := models.Company{RUC: ruc, BusinessName: name, InternalCode: code, ClientType: models.CompanyClientTypeEstudio, Status: "activo"}
		if err := db.Create(&co).Error; err != nil {
			t.Fatal(err)
		}
		return co
	}
	return NewBookService(), mk("B001", "20610043098", "Alfa SAC"), mk("B002", "20555555551", "Beta SRL")
}

func typeID(t *testing.T, s *BookService, code string) uint {
	t.Helper()
	ts, _ := s.ListTypes(false)
	for _, x := range ts {
		if x.Code == code {
			return x.ID
		}
	}
	t.Fatalf("no existe el tipo %s", code)
	return 0
}

func TestBookTypes_CatalogoYValidacion(t *testing.T) {
	s, _, _ := setupBooksTest(t)
	ts, _ := s.ListTypes(true)
	if len(ts) != len(DefaultBookTypes) {
		t.Fatalf("el catálogo inicial debía traer %d tipos, trae %d", len(DefaultBookTypes), len(ts))
	}
	// Sembrar otra vez no duplica.
	if err := SeedBookTypes(database.DB); err != nil {
		t.Fatal(err)
	}
	if ts2, _ := s.ListTypes(true); len(ts2) != len(ts) {
		t.Errorf("volver a sembrar duplicó el catálogo")
	}
	for _, bad := range []string{"", "A", "ABCDE", "L-A", "L A"} {
		if _, err := s.CreateType(BookTypeInput{Code: bad, Name: "X"}); err == nil {
			t.Errorf("el código %q debía rechazarse", bad)
		}
	}
	if _, err := s.CreateType(BookTypeInput{Code: "la", Name: "Repetido"}); err == nil {
		t.Error("un código repetido (sin importar mayúsculas) debía rechazarse")
	}
	nt, err := s.CreateType(BookTypeInput{Code: "pl", Name: "Libro de planillas"})
	if err != nil || nt.Code != "PL" || !nt.Active {
		t.Fatalf("crear: %+v %v", nt, err)
	}
	off := false
	up, err := s.UpdateType(nt.ID, BookTypeInput{Code: "ZZ", Name: "Planillas", Active: &off})
	if err != nil || up.Code != "PL" || up.Active || up.Name != "Planillas" {
		t.Errorf("el código no debe cambiar al editar: %+v %v", up, err)
	}
	if _, err := s.CreateBook(BookInput{CompanyID: 1, BookTypeID: nt.ID}, 1); err == nil {
		t.Error("no se debe crear un libro de un tipo inactivo")
	}
}

func TestCreateBook_CodigoDeBarrasYCorrelativo(t *testing.T) {
	s, a, b := setupBooksTest(t)
	la := typeID(t, s, "LA")
	b1, err := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la, Volume: "Tomo I", Period: "2025", TotalFolios: 100, Notary: "Notaría X"}, 1)
	if err != nil || b1.Barcode != "LA-20610043098-01" || b1.Status != models.BookStatusCustodia {
		t.Fatalf("primer libro: %+v %v", b1, err)
	}
	b2, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la, Volume: "Tomo II"}, 1)
	if b2.Barcode != "LA-20610043098-02" {
		t.Errorf("segundo tomo del mismo tipo: %s", b2.Barcode)
	}
	// Otra empresa o tipo reinicia el correlativo.
	if o, _ := s.CreateBook(BookInput{CompanyID: b.ID, BookTypeID: la}, 1); o.Barcode != "LA-20555555551-01" {
		t.Errorf("otra empresa: %s", o.Barcode)
	}
	if o, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: typeID(t, s, "LD")}, 1); o.Barcode != "LD-20610043098-01" {
		t.Errorf("otro tipo: %s", o.Barcode)
	}
	// Un libro eliminado no libera su correlativo.
	if err := database.DB.Delete(&models.Book{}, b2.ID).Error; err != nil {
		t.Fatal(err)
	}
	if o, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la}, 1); o.Barcode != "LA-20610043098-03" {
		t.Errorf("el correlativo se reutilizó: %s", o.Barcode)
	}
	// Validaciones.
	if _, err := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la, TotalFolios: 50, LastFolio: 60}, 1); err == nil {
		t.Error("el último folio no puede pasar del total")
	}
	if _, err := s.CreateBook(BookInput{CompanyID: 9999, BookTypeID: la}, 1); err == nil {
		t.Error("empresa inexistente debía rechazarse")
	}
	// Búsqueda por el contenido del código de barras (el lector puede mandarlo en minúsculas o con espacios).
	got, err := s.GetBookByCode("  la-20610043098-01 ")
	if err != nil || got.ID != b1.ID {
		t.Errorf("por código: %+v %v", got, err)
	}
	if _, err := s.GetBookByCode("NOEXISTE"); err == nil {
		t.Error("un código inexistente debía fallar")
	}
}

func newLoan(t *testing.T, s *BookService, company uint, books []uint, due string) (*LoanDTO, error) {
	t.Helper()
	return s.CreateLoan(LoanInput{
		CompanyID: company, BookIDs: books, PersonName: "  Juan  Pérez ", PersonDocument: "12345678",
		PersonRelation: "Gerente", Purpose: "Auditoría", DueDate: due, Signature: testPNG,
	}, 1)
}

func tomorrow() string { return time.Now().UTC().Add(-5*time.Hour + 48*time.Hour).Format("2006-01-02") }

func TestBookLoan_EntregaYDevolucion(t *testing.T) {
	s, a, b := setupBooksTest(t)
	la := typeID(t, s, "LA")
	b1, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la, TotalFolios: 100, LastFolio: 40}, 1)
	b2, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: typeID(t, s, "LD"), TotalFolios: 100}, 1)
	other, _ := s.CreateBook(BookInput{CompanyID: b.ID, BookTypeID: la}, 1)

	// Validaciones de la entrega.
	if _, err := newLoan(t, s, a.ID, nil, tomorrow()); err == nil {
		t.Error("sin libros debía fallar")
	}
	if _, err := newLoan(t, s, a.ID, []uint{b1.ID}, ""); err == nil {
		t.Error("la fecha de devolución es obligatoria")
	}
	if _, err := newLoan(t, s, a.ID, []uint{b1.ID}, "2020-01-01"); err == nil {
		t.Error("la fecha de devolución no puede ser pasada")
	}
	if _, err := newLoan(t, s, a.ID, []uint{b1.ID, other.ID}, tomorrow()); err == nil {
		t.Error("libros de otra empresa en la misma entrega debía fallar")
	}
	if _, err := s.CreateLoan(LoanInput{CompanyID: a.ID, BookIDs: []uint{b1.ID}, PersonName: "X", DueDate: tomorrow()}, 1); err == nil {
		t.Error("la firma es obligatoria")
	}
	if _, err := s.CreateLoan(LoanInput{CompanyID: a.ID, BookIDs: []uint{b1.ID}, PersonName: "X", DueDate: tomorrow(), Signature: "data:image/png;base64,AAAA"}, 1); err == nil {
		t.Error("una firma que no es PNG debía rechazarse")
	}
	if _, err := s.CreateLoan(LoanInput{CompanyID: a.ID, BookIDs: []uint{b1.ID}, PersonName: " ", DueDate: tomorrow(), Signature: testPNG}, 1); err == nil {
		t.Error("el nombre es obligatorio")
	}

	loan, err := newLoan(t, s, a.ID, []uint{b1.ID, b2.ID}, tomorrow())
	if err != nil {
		t.Fatal(err)
	}
	if loan.Code != "EL-000001" || loan.PersonName != "Juan Pérez" || loan.PersonRelation != "gerente" || loan.ItemsTotal != 2 || loan.ItemsPending != 2 {
		t.Fatalf("entrega: %+v", loan)
	}
	if !strings.HasPrefix(loan.SignatureURL, "/storage/books/signatures/firma_") {
		t.Errorf("firma: %s", loan.SignatureURL)
	}
	if loan.Items[0].FolioOut != 40 {
		t.Errorf("el folio de salida debía ser el último usado (40): %d", loan.Items[0].FolioOut)
	}
	// Los libros quedan entregados y no se pueden entregar otra vez.
	got, _ := s.GetBook(b1.ID)
	if got.Status != models.BookStatusEntregado || got.Holder == nil || got.Holder.PersonName != "Juan Pérez" {
		t.Errorf("estado tras entregar: %+v", got)
	}
	if _, err := newLoan(t, s, a.ID, []uint{b1.ID}, tomorrow()); err == nil {
		t.Error("un libro entregado no se entrega dos veces")
	}
	if _, err := s.SetBookStatus(b1.ID, "archive", ""); err == nil {
		t.Error("un libro entregado no se archiva")
	}

	// Devolución parcial con validaciones de folio.
	itemOf := func(bookID uint) uint {
		l, _ := s.GetLoan(loan.ID)
		for _, it := range l.Items {
			if it.BookID == bookID {
				return it.ID
			}
		}
		return 0
	}
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b1.ID), FolioIn: 30}}, 1); err == nil {
		t.Error("el folio de regreso no puede ser menor al de salida")
	}
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b1.ID), FolioIn: 101}}, 1); err == nil {
		t.Error("el folio de regreso no puede pasar del total")
	}
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b1.ID), FolioIn: 100, Condition: "danado"}}, 1); err == nil {
		t.Error("un libro dañado exige explicar el estado")
	}
	res, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b1.ID), FolioIn: 100}}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if res.Loan.ItemsPending != 1 || len(res.SuggestArchive) != 1 || res.SuggestArchive[0] != b1.Barcode {
		t.Errorf("devolución parcial / sugerencia de archivo: %+v %v", res.Loan, res.SuggestArchive)
	}
	got, _ = s.GetBook(b1.ID)
	if got.Status != models.BookStatusCustodia || got.LastFolio != 100 || got.Holder != nil || len(got.History) != 1 {
		t.Errorf("libro devuelto: %+v", got)
	}
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b1.ID), FolioIn: 100}}, 1); err == nil {
		t.Error("devolver dos veces el mismo libro debía fallar")
	}
	// No se anula una entrega con libros ya devueltos.
	if _, err := s.VoidLoan(loan.ID, "error", 1); err == nil {
		t.Error("no se anula una entrega con devoluciones")
	}
	// El segundo libro vuelve dañado → queda observado.
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: itemOf(b2.ID), FolioIn: 5, Condition: "danado", Notes: "mojado"}}, 1); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetBook(b2.ID); got.Status != models.BookStatusObservado || got.StatusNote != "mojado" {
		t.Errorf("libro dañado: %+v", got)
	}
	// Archivar el libro lleno.
	if got, err = s.SetBookStatus(b1.ID, "archive", "hojas llenas"); err != nil || got.Status != models.BookStatusArchivado || got.ArchivedAt == "" {
		t.Errorf("archivar: %+v %v", got, err)
	}
	if got, err = s.SetBookStatus(b1.ID, "unarchive", ""); err == nil {
		t.Error("sacar del archivo exige motivo")
	}
}

func TestBookLoan_AnularLiberaLosLibros(t *testing.T) {
	s, a, _ := setupBooksTest(t)
	b1, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: typeID(t, s, "LA")}, 1)
	loan, err := newLoan(t, s, a.ID, []uint{b1.ID}, tomorrow())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VoidLoan(loan.ID, " ", 1); err == nil {
		t.Error("anular exige motivo")
	}
	v, err := s.VoidLoan(loan.ID, "registrada por error", 1)
	if err != nil || !v.Voided {
		t.Fatalf("anular: %+v %v", v, err)
	}
	if got, _ := s.GetBook(b1.ID); got.Status != models.BookStatusCustodia {
		t.Errorf("el libro debía volver a custodia: %s", got.Status)
	}
	if _, err := s.VoidLoan(loan.ID, "otra vez", 1); err == nil {
		t.Error("no se anula dos veces")
	}
	if _, err := s.ReturnItems(loan.ID, []ReturnItemInput{{ItemID: 1, FolioIn: 0}}, 1); err == nil {
		t.Error("no se devuelve una entrega anulada")
	}
	// Ya se puede volver a entregar.
	if _, err := newLoan(t, s, a.ID, []uint{b1.ID}, tomorrow()); err != nil {
		t.Errorf("tras anular, el libro debía poder entregarse: %v", err)
	}
}

func TestListBooksYLoans_FiltrosPaginacionYVencidos(t *testing.T) {
	s, a, b := setupBooksTest(t)
	la, ld := typeID(t, s, "LA"), typeID(t, s, "LD")
	var ids []uint
	for i := 0; i < 5; i++ {
		bk, _ := s.CreateBook(BookInput{CompanyID: a.ID, BookTypeID: la, Period: "2025"}, 1)
		ids = append(ids, bk.ID)
	}
	bb, _ := s.CreateBook(BookInput{CompanyID: b.ID, BookTypeID: ld}, 1)

	// Dos libros entregados: uno con fecha vencida (se fuerza en la base, la entrega no admite fechas pasadas).
	loan, err := newLoan(t, s, a.ID, []uint{ids[0], ids[1]}, tomorrow())
	if err != nil {
		t.Fatal(err)
	}
	if err := database.DB.Model(&models.BookLoan{}).Where("id = ?", loan.ID).Update("due_date", time.Now().AddDate(0, 0, -10)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetBookStatus(ids[4], "observe", "perdido"); err != nil {
		t.Fatal(err)
	}
	_ = bb

	all, err := s.ListBooks(BookListParams{PerPage: 4})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 6 || all.TotalPages != 2 || len(all.Rows) != 4 {
		t.Errorf("paginación: total=%d pages=%d filas=%d", all.Total, all.TotalPages, len(all.Rows))
	}
	if all.Counts != (BookCounts{All: 6, Custodia: 3, Entregado: 2, Observado: 1, Overdue: 2}) {
		t.Errorf("conteos: %+v", all.Counts)
	}
	if far, _ := s.ListBooks(BookListParams{PerPage: 4, Page: 99}); far.Page != 2 || len(far.Rows) != 2 {
		t.Errorf("página fuera de rango: %d %d", far.Page, len(far.Rows))
	}
	if od, _ := s.ListBooks(BookListParams{Status: "overdue", PerPage: 50}); od.Total != 2 || od.Rows[0].Holder == nil || !od.Rows[0].Holder.Overdue {
		t.Errorf("vencidos: %+v", od)
	}
	if byCo, _ := s.ListBooks(BookListParams{CompanyID: b.ID}); byCo.Total != 1 {
		t.Errorf("por empresa: %d", byCo.Total)
	}
	if byQ, _ := s.ListBooks(BookListParams{Q: "ld-20555555551"}); byQ.Total != 1 {
		t.Errorf("por código: %d", byQ.Total)
	}
	if st, _ := s.ListBooks(BookListParams{Status: "custodia", PerPage: 50}); st.Total != 3 {
		t.Errorf("en custodia: %d", st.Total)
	}
	// Los que se pueden entregar: solo los de la empresa que están en custodia.
	if cu, _ := s.BooksInCustody(a.ID); len(cu) != 2 {
		t.Errorf("en custodia de la empresa: %d", len(cu))
	}

	ls, err := s.ListLoans(LoanListParams{Status: "overdue"})
	if err != nil || ls.Total != 1 || !ls.Rows[0].Overdue || ls.Counts.Pending != 1 || ls.Counts.Overdue != 1 || ls.Counts.Closed != 0 {
		t.Errorf("entregas vencidas: %+v %v", ls, err)
	}
	if q, _ := s.ListLoans(LoanListParams{Q: "pérez"}); q.Total != 1 {
		t.Errorf("búsqueda por persona: %d", q.Total)
	}
	if q, _ := s.ListLoans(LoanListParams{Status: "closed"}); q.Total != 0 {
		t.Errorf("cerradas: %d", q.Total)
	}
}

func TestBookFirma_SeGuardaEnDisco(t *testing.T) {
	// El archivo solo existe si el servicio puede guardar la firma bajo el almacenamiento configurado.
	dir := t.TempDir()
	config.AppConfig = &config.Config{StoragePath: dir}
	png, err := decodeSignature(testPNG)
	if err != nil {
		t.Fatal(err)
	}
	url, err := saveBookSignature(png)
	if err != nil || !strings.HasPrefix(url, "/storage/books/signatures/") {
		t.Fatalf("guardar firma: %s %v", url, err)
	}
	if _, err := os.Stat(dir + strings.TrimPrefix(url, "/storage")); err != nil {
		t.Errorf("la firma no quedó en disco: %v", err)
	}
}
