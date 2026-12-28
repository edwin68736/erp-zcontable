# Permisos por área y área «Estudio» — propuesta y estado (2026-12-28)

Documento de diseño. Las partes marcadas **Hecho** ya están en el código; el resto es propuesta pendiente de aprobación.

## 1. Principio

Cada **área** del ERP es completamente independiente: tiene sus propios módulos, su Inicio, sus pantallas, sus roles y
sus permisos. Dos áreas pueden tener un módulo con el mismo nombre (por ejemplo «Ventas»), pero son **módulos
distintos con permisos totalmente distintos**: nada se comparte.

Áreas hoy: **Contabilidad**, **Administración** y **Estudio** (nueva). Se prevé agregar más.

## 2. Área «Estudio» — **Hecho**

### Análisis del módulo «Estudio» anterior
Era un bloque que se mostraba al final del menú de Contabilidad **y** de Administración (transversal). Mezclaba:

| Enlace | Naturaleza |
|---|---|
| Configuración (`/settings/firm`) | General del estudio |
| Usuarios, Roles y permisos, Seguridad | General del estudio |
| Series y correlativos, Facturación electrónica | General (facturación) |
| Parametrización de actividades, Catálogo de actividades, Planes | Configuración de **Contabilidad** |
| Tarjeta de cumpleaños | Configuración de **Administración** |

Esto confundía: un asistente de Contabilidad veía «Usuarios» y el personal de Administración veía el catálogo de
actividades contables.

### Decisión
«Estudio» pasa a ser una **tercera área**, con su tarjeta en el selector de áreas, su Inicio (`/estudio`), su menú y su
permiso de entrada **`access.study_area`**. Concentra los ajustes generales y la configuración de cada área. Contabilidad
y Administración ya no traen ese bloque. Las URLs de las pantallas no cambian.

Menú de Estudio: **General** (Configuración, Usuarios, Roles y permisos, Seguridad) · **Facturación** (Series y
correlativos, Facturación electrónica) · **Configuración de Contabilidad** (Parametrización y Catálogo de actividades,
Planes) · **Configuración de Administración** (Tarjeta de cumpleaños).

### Reparto inicial del permiso `access.study_area`
- Super usuario: siempre. Administrador: por defecto.
- Una sola vez (migración `rbac_area_estudio_v1`): cualquier rol —de sistema o propio— que ya tuviera algún ajuste del
  estudio (`users.view`, `rbac.roles_view`, `settings.firm_view/update`, `security.*`).
- Supervisor, Contador, Gerencia, Asistente, Analista y Emisor: no entran. Se asigna desde Roles y permisos.

Archivos: `backend/rbac/{codes,registry}.go`, `backend/database/rbac_seed.go`, `frontend/src/navigation/{areas,sidebarConfig,homeModules,homeShortcuts}.ts`,
`frontend/src/pages/areas/AreaSelector.tsx`, `frontend/src/pages/Home.tsx`, `frontend/src/layouts/{Sidebar,Layout}.tsx`.

## 3. Estado actual de los permisos (análisis)

- 136 permisos con código `módulo.acción` (p. ej. `sales.emit`) en `backend/rbac/registry.go` (fuente única). Un rol tiene
  una lista de permisos; un usuario puede tener varios roles (`user_roles`).
- Salvo 7 de Administración y los de Estudio, todos nacieron para Contabilidad.
- Las pantallas de Administración (ventas, productos) **reutilizan los permisos de Contabilidad** (`sales.emit`,
  `products.view`). Entrar a un área depende de un permiso suelto (`access.*`).
- En ventas el backend solo exige `sales.emit` y recibe el área como parámetro de la petición: el permiso no está atado
  al área; la separación depende de la pantalla.

## 4. Propuesta de estructura por área y rol (pendiente)

1. **Cada permiso pertenece a un área** y el código lleva el área: `contabilidad.ventas.emitir` y
   `administracion.ventas.emitir` son dos permisos distintos. Áreas: `contabilidad`, `administracion`, `estudio` y las
   futuras.
2. **Cada área declara sus propios módulos.** Contabilidad: Supervisores, Asistente, Finanzas, Recursos… Administración:
   Archivos contables, Calendario, Cumpleaños… Un módulo con el mismo nombre en dos áreas se declara dos veces (puede
   partirse de una plantilla de código, pero cada área se edita por separado y puede divergir).
3. **Cada rol pertenece a un área** (p. ej. Supervisor y Asistente en Contabilidad; Emisor en Administración;
   Administrador del estudio en Estudio). El Super usuario es global y recibe solo los permisos de las áreas nuevas.
4. **Cada usuario tiene un rol por área** (Supervisor en Contabilidad, Emisor en Administración…). El formulario de
   usuario muestra un selector por área. Se sigue usando `user_roles`: el área sale del rol.
5. **Entrar a un área se deduce**: quien tiene algún rol en esa área entra. Desaparecen los permisos `access.*`
   (hoy su ausencia deja al usuario sin ninguna área).
6. **El backend valida el permiso del área pedida**: en rutas compartidas (ventas, productos, series, pagos) el control
   arma el permiso con el área de la petición y responde 403 si falta.
7. **Roles y permisos con una pestaña por área**; cada rol edita solo los permisos de su área.

### Migración sin perder datos
`role_permissions` enlaza por id, no por código: renombrar códigos no rompe lo que cada rol tiene.

1. Agregar `area` a permisos y roles y clasificar los 136 actuales (no cambia nada visible).
2. Renombrar códigos a `contabilidad.*` / `estudio.*`; para ventas, productos, series y pagos crear la copia de
   Administración y asignarla a quien hoy tiene `access.administration` más el permiso (marcador de una sola vez + copia
   previa de las tablas).
3. Backend: control por área en rutas compartidas.
4. Frontend: constantes `P.*`, guardas, menú y selector con área.
5. Roles por área, selector por área en usuarios y pestaña por área en Roles y permisos.
6. Quitar los permisos `access.*`.

Se tocan ~300 rutas y los códigos del frontend, pero es casi mecánico porque las rutas usan constantes.

## 5. Decisiones abiertas
- Qué módulos tendrá cada área nueva y qué roles de sistema se crean por área.
- Si «Estudio» tendrá roles propios (propuesta: sí, p. ej. «Administrador del estudio»).
- Calendario de implementación de los pasos 1–6.
