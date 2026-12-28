// Package kernel es lo transversal mínimo de la API del cliente: configuración, tokens, middleware de sesión y de
// empresa activa, límite de intentos, bitácora, contraseñas y las convenciones de respuesta. NO tiene reglas de negocio
// (esas viven en rules) ni conoce a ningún paquete de pantalla.
//
// Solo puede depender de la biblioteca estándar, Fiber/GORM/JWT/bcrypt y de clientapi/store.
package kernel
