package services

import (
	"fmt"
	"math"
	"strings"
)

var (
	wordUnits    = []string{"", "UNO", "DOS", "TRES", "CUATRO", "CINCO", "SEIS", "SIETE", "OCHO", "NUEVE"}
	wordTens     = []string{"", "DIEZ", "VEINTE", "TREINTA", "CUARENTA", "CINCUENTA", "SESENTA", "SETENTA", "OCHENTA", "NOVENTA"}
	wordTeens    = []string{"DIEZ", "ONCE", "DOCE", "TRECE", "CATORCE", "QUINCE", "DIECISÉIS", "DIECISIETE", "DIECIOCHO", "DIECINUEVE"}
	wordTwenties = []string{"VEINTE", "VEINTIUNO", "VEINTIDÓS", "VEINTITRÉS", "VEINTICUATRO", "VEINTICINCO", "VEINTISÉIS", "VEINTISIETE", "VEINTIOCHO", "VEINTINUEVE"}
	wordHundreds = []string{"", "CIENTO", "DOSCIENTOS", "TRESCIENTOS", "CUATROCIENTOS", "QUINIENTOS", "SEISCIENTOS", "SETECIENTOS", "OCHOCIENTOS", "NOVECIENTOS"}
)

func wordsUnder100(n int) string {
	switch {
	case n < 10:
		return wordUnits[n]
	case n < 20:
		return wordTeens[n-10]
	case n < 30:
		return wordTwenties[n-20]
	}
	if n%10 == 0 {
		return wordTens[n/10]
	}
	return wordTens[n/10] + " Y " + wordUnits[n%10]
}

func wordsUnder1000(n int) string {
	if n == 100 {
		return "CIEN"
	}
	if n < 100 {
		return wordsUnder100(n)
	}
	rest := n % 100
	if rest == 0 {
		return wordHundreds[n/100]
	}
	return wordHundreds[n/100] + " " + wordsUnder100(rest)
}

// apocope: delante de «mil» y «millones» «uno» pasa a «un» (VEINTIÚN MIL, TREINTA Y UN MIL).
func apocope(words string) string {
	switch {
	case strings.HasSuffix(words, "VEINTIUNO"):
		return strings.TrimSuffix(words, "VEINTIUNO") + "VEINTIÚN"
	case strings.HasSuffix(words, " UNO"), words == "UNO":
		return strings.TrimSuffix(words, "UNO") + "UN"
	}
	return words
}

// IntegerInWords entero en letras (hasta 999 999 999).
func IntegerInWords(n int64) string {
	if n < 0 {
		n = -n
	}
	if n == 0 {
		return "CERO"
	}
	if n > 999999999 {
		n = 999999999
	}
	var parts []string
	if m := n / 1000000; m > 0 {
		if m == 1 {
			parts = append(parts, "UN MILLÓN")
		} else {
			parts = append(parts, apocope(wordsUnder1000(int(m)))+" MILLONES")
		}
	}
	n %= 1000000
	if k := n / 1000; k > 0 {
		if k == 1 {
			parts = append(parts, "MIL")
		} else {
			parts = append(parts, apocope(wordsUnder1000(int(k)))+" MIL")
		}
	}
	if r := n % 1000; r > 0 {
		parts = append(parts, wordsUnder1000(int(r)))
	}
	return strings.Join(parts, " ")
}

// AmountInWords monto en letras para la leyenda 1000 de SUNAT: «CIENTO DIECIOCHO CON 00/100 SOLES».
func AmountInWords(amount float64, currency string) string {
	amount = math.Round(math.Abs(amount)*100) / 100
	whole := int64(amount)
	cents := int64(math.Round((amount - float64(whole)) * 100))
	if cents > 99 {
		whole += cents / 100
		cents %= 100
	}
	name := "SOLES"
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "USD":
		name = "DÓLARES AMERICANOS"
	case "EUR":
		name = "EUROS"
	}
	return fmt.Sprintf("%s CON %02d/100 %s", IntegerInWords(whole), cents, name)
}
