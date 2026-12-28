package kernel

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
)

// Limiter cuenta intentos FALLIDOS en una ventana deslizante, por clave (IP o usuario). En memoria: el backend corre
// como una sola instancia (los trabajos programados del ERP tampoco tienen bloqueo entre instancias).
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	hits   map[string][]time.Time
}

// NewLimiter límite de max fallos por window.
func NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{max: max, window: window, now: now, hits: map[string][]time.Time{}}
}

func (l *Limiter) prune(key string) []time.Time {
	cut := l.now().Add(-l.window)
	h := l.hits[key]
	i := 0
	for i < len(h) && !h[i].After(cut) {
		i++
	}
	h = h[i:]
	if len(h) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = h
	return h
}

// Blocked true si la clave ya alcanzó el máximo de fallos en la ventana. retryAfter dice en cuánto se libera.
func (l *Limiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.prune(key)
	if len(h) < l.max {
		return false, 0
	}
	return true, h[0].Add(l.window).Sub(l.now())
}

// Fail registra un fallo.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(key)
	l.hits[key] = append(l.hits[key], l.now())
	if len(l.hits) > 20000 { // evita crecer sin límite ante un barrido de claves
		for k := range l.hits {
			l.prune(k)
		}
	}
}

// Reset olvida los fallos de la clave (login correcto).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// RemoteIP la IP real de quien llama: detrás de un proxy de confianza (Traefik, red privada) se toma la última IP de
// X-Forwarded-For (la que agregó el proxy; la primera la puede escribir el propio cliente).
func RemoteIP(c fiber.Ctx) string {
	remote := strings.TrimSpace(c.IP())
	ip := net.ParseIP(remote)
	if ip != nil && (ip.IsPrivate() || ip.IsLoopback()) {
		if xff := strings.TrimSpace(c.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(last) != nil {
				return last
			}
		}
	}
	return remote
}

// UserKey clave del límite por usuario (usuario en minúsculas).
func UserKey(username string) string { return "user:" + strings.ToLower(strings.TrimSpace(username)) }

func ipKey(ip string) string { return "ip:" + ip }

// RateLimit límite de intentos fallidos en /auth/*: 5 cada 15 min por IP y por usuario. Antes de ejecutar mira si la IP o
// el usuario (del cuerpo, si viene) están bloqueados; después cuenta el intento si el handler lo marcó como fallido
// (MarkAuthFailed) o reinicia el contador del usuario si fue correcto (MarkAuthOK). Los mensajes son genéricos.
func RateLimit(l *Limiter) fiber.Handler {
	return func(c fiber.Ctx) error {
		ip := RemoteIP(c)
		user := peekUsername(c)
		keys := []string{ipKey(ip)}
		if user != "" {
			keys = append(keys, UserKey(user))
		}
		for _, k := range keys {
			if blocked, after := l.Blocked(k); blocked {
				secs := int(after.Seconds()) + 1
				c.Set("Retry-After", strconv.Itoa(secs))
				return Fail(c, fiber.StatusTooManyRequests, "too_many_attempts",
					"Demasiados intentos. Espere unos minutos e inténtelo de nuevo.")
			}
		}
		err := c.Next()
		if failed, _ := c.Locals(localAuthFailed).(bool); failed {
			for _, k := range keys {
				l.Fail(k)
			}
		} else if ok, _ := c.Locals(localAuthOK).(bool); ok && user != "" {
			l.Reset(UserKey(user))
		}
		return err
	}
}

// peekUsername lee el campo username del cuerpo JSON sin consumirlo (Fiber permite volver a leer el cuerpo).
func peekUsername(c fiber.Ctx) string {
	if len(c.Body()) == 0 {
		return ""
	}
	var b struct {
		Username string `json:"username"`
	}
	if json.Unmarshal(c.Body(), &b) != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(b.Username))
}
