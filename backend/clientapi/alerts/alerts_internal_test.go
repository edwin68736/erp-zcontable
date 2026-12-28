package alerts

import (
	"testing"
	"time"

	"miappfiber/clientapi/rules"
)

func TestNextRun_0630DeLimaSiempreFutura(t *testing.T) {
	lima := rules.LimaLocation()
	for _, now := range []time.Time{
		time.Date(2026, 12, 27, 0, 10, 0, 0, lima),
		time.Date(2026, 12, 27, 6, 30, 0, 0, lima), // justo a la hora: la próxima es mañana
		time.Date(2026, 12, 27, 23, 59, 0, 0, lima),
	} {
		n := nextRun(now)
		l := n.In(lima)
		if !n.After(now) || l.Hour() != 6 || l.Minute() != 30 || n.Sub(now) > 24*time.Hour {
			t.Errorf("nextRun(%v) = %v", now, n)
		}
	}
}
