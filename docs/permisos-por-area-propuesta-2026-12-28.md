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

## 5. Decisiones tomadas (2026-12-28)

- **Estudio tendrá roles propios**: «Administrador del estudio» (usuarios, roles, seguridad, configuración) y «Facturación»
  (series y facturación electrónica).
- **Un rol por área para cada usuario**: el formulario de usuario trae un selector por área; un rol pertenece a una sola
  área.
- **Roles de sistema de Administración**: Emisor de comprobantes (solo ventas), Encargado de archivos (archivos
  contables), Administrador de Administración (toda el área) y Gerencia de Administración (ver reportes y ventas sin
  editar catálogos ni configuración).
- **Arranque**: inmediato, empezando por el paso 1.

## 6. Estado de la migración

| Paso | Estado |
|---|---|
| 1. Clasificar cada permiso por área | **Hecho (local)**: columna `permissions.area`, función `rbac.AreaOf`/`PermDef.Area()` (`backend/rbac/areas.go`) y siembra; sin cambios visibles |
| 2. Códigos con prefijo de área y copias independientes por área | **Hecho (local)**: ver sección 7 |
| 3. Control por área en las rutas compartidas del backend | **Hecho (local)**: ver sección 8 |
| 4. Frontend con área en `P.*`, guardas y menú | **Hecho (local)**: ver sección 9 |
| 5. Roles por área, selector por área en usuarios y pestaña por área en Roles y permisos | **Hecho (local)**: ver sección 10 |
| 6. Quitar los permisos `access.*` | **Hecho (local)**: ver sección 11 |

### Clasificación del paso 1
La regla sale del módulo del registro: Recursos, Finanzas, Supervisores y Ventas → Contabilidad; Administración →
Administración; Estudio (incluidos los `access.*`) → Estudio. Ventas, productos, categorías, series y pagos los usan hoy
las dos áreas: quedan en su área de origen y el paso 2 crea la copia independiente de Administración.

## 7. Paso 2 — códigos con área y permisos propios de Administración (hecho en local)

### Formato del código
`<área>.<módulo>.<acción>`: el código anterior con el área delante. Ejemplos: `sales.emit` → `contabilidad.sales.emit`;
`users.view` → `estudio.users.view`; `books.manage` → `administracion.books.manage`; `admin.calendar_view` →
`administracion.calendar_view`; `access.accounting` → `estudio.access.accounting`. El mapa completo está en
`backend/rbac/legacy_codes.go`. Las constantes (`rbac.SalesEmit`, `P.salesEmit`…) conservan su nombre; solo cambió su valor.

### Migración de las bases existentes
- `rbac_codes_area_prefix_v1` (se ejecuta **antes** de la siembra): renombra el texto del código en `permissions`. Los roles
  enlazan por id de permiso, así que **no se pierde ningún vínculo** (lo comprueba una prueba).
- Las marcas de migración ya aplicadas conservan su nombre histórico (`legacyName`) para que ninguna migración de una sola
  vez se repita y devuelva permisos que el administrador quitó.

### Permisos propios de Administración (15 nuevos)
Decisiones del usuario: Productos y categorías, anular venta con nota de crédito y series de cada área tienen permisos propios.

| Módulo (Administración) | Permisos |
|---|---|
| Ventas (7) | `emit`, `history`, `history_all` (ver las ventas de todos; copia de «Ver comprobantes»), `catalog_pick`, `companies_pick`, `line_price_edit`, `annul` |
| Productos y servicios (6) | `products.view/create/update/delete`, `products.categories_view/create` |
| Series (en Estudio, 2) | `estudio.series_administracion.view/manage` (las de Contabilidad: `estudio.series_contabilidad.view/manage`) |

Migración `rbac_admin_own_permissions_v1` (una sola vez): quien ya tenía el permiso original **y** entraba a Administración
recibe la copia propia; quien no entraba a Administración no la recibe. Después cada área se administra por separado.
Roles de sistema: el Emisor de Comprobantes recibe las cinco de venta de Administración; Administrador, Supervisor y Gerencia
(que se derivan de «todo menos lo denegado») las reciben también; Asistente y Analista no. El paso 5 reemplaza esto por roles por área.

### Lo que aún usa los permisos de Contabilidad (pasos 3 y 4)
Las rutas del backend y las pantallas de Administración todavía validan los permisos de Contabilidad (`sales.*`,
`products.*`, `fiscal.series_*`, `credit_note`). Los pasos 3 (backend por área) y 4 (frontend) los cambian a los propios.
Hasta entonces los permisos propios existen y se reparten, pero no se exigen.

## 8. Paso 3 — el backend exige el permiso del área (hecho en local)

Antes bastaba tener `sales.emit` para vender en CUALQUIER área cambiando el parámetro `area`. Ahora la ruta comprueba el permiso
**del área sobre la que opera** (`middleware.RequireAreaPermission`, `routes/area_permissions.go`):

| Cómo se conoce el área | Rutas |
|---|---|
| Cuerpo (`area`) | emitir venta (por defecto Administración), crear producto, crear categoría, crear serie |
| Parámetro de la URL (`?area=`) | historial de ventas, catálogo del POS, listados de productos, categorías, series, comprobantes y pagos |
| El registro mismo (`:id`) | detalle de venta, ver/editar/eliminar producto, ver/editar serie, y de un comprobante: ver, estado electrónico, archivos, reintentar y anular con nota de crédito |
| Sin área (clientes, subir comprobante de pago) | basta tener el permiso en alguna área |

- Un área inventada cuenta como Contabilidad (igual que antes). Editar una serie exige permiso sobre su área actual **y** sobre la nueva.
- Copiar productos de un catálogo a otro exige ver el de origen y crear en el de destino.
- Listados sin área o con «todas» se acotan a las áreas en las que el usuario tiene permiso (no se filtran datos de otra).
- Acciones de cobranza/impuestos sobre comprobantes (crear/vincular pago, descartar, liquidación) y el listado de Pagos son **solo
  de Contabilidad**: sobre un comprobante de Administración dan 403.
- «Ver todas las ventas» del POS: cada área usa su propio permiso (`FiscalReceiptsList` / `administracion.sales.history_all`); sin él
  solo se ven las ventas propias. El cambio de precio al vender también es por área.
- Pruebas: `middleware/area_permission_test.go` (vender en un área no vale en la otra; registro autorizado por su área; sin área
  se acota; copiar).

## 9. Paso 4 — el frontend usa los permisos de cada área (hecho en local)

- `frontend/src/rbac/areaPermissions.ts`: tablas `SALES_PERMS`, `PRODUCT_PERMS` y `SERIES_PERMS` (permiso de Contabilidad y su copia propia
  de Administración) y los ayudantes `salesPerms(area)`, `productPerms(area)`, `seriesPerms(area)` y `permAreaOf(valor)`.
- Rutas de Administración (`/administracion/ventas`, `/historial`, `/productos…`) y su menú exigen los permisos propios de Administración;
  las de Contabilidad siguen con los de Contabilidad. Un permiso de una área ya no abre el módulo de la otra (prueba en `areas.test.ts`).
- Nueva venta, historial, anular con nota de crédito, reintentar envío, cambiar precio, elegir cliente, buscar productos, catálogo
  (crear/editar/eliminar/copiar) y la barra de estado del comprobante usan el permiso del área de la pantalla o del comprobante.
- Series y correlativos (en Estudio): se entra con el permiso de cualquiera de las dos áreas; se ven y se editan solo las series de las áreas
  permitidas, y al crear una serie el selector de área ofrece solo las que el usuario puede gestionar.
- La búsqueda de productos del POS (`/pos/products`) ahora recibe el área.

## 10. Paso 5 — roles por área (hecho en local)

### Reglas
- Cada rol pertenece a **una sola área** (`roles.area`: contabilidad | administracion | estudio; el Super usuario es «todas»). Solo puede
  llevar permisos de su área, más los **comunes** (hoy: ver el membrete del estudio, que necesita todo PDF).
- Cada usuario tiene **a lo sumo un rol por área** (el Super usuario va solo). Sin rol en un área, no entra a ella.
- El permiso de entrada a un área (`estudio.access.*`) ya **no se asigna a mano ni se lista**: cada rol lo lleva solo. Quedan en la base
  para no tocar las guardas; el paso 6 los retira.
- «Ver todas las empresas» (`contabilidad.access.studio`) pasó a Contabilidad (era del módulo Estudio por error).

### Roles de sistema
| Área | Roles |
|---|---|
| Contabilidad | Administrador, Supervisor, Contador, Asistente, Analista, Gerencia (los de siempre, ya solo con permisos de Contabilidad) |
| Administración | Emisor de Comprobantes, Encargado de archivos (libros), Administrador de Administración (toda el área), Gerencia de Administración (ve ventas, catálogos y calendario sin editar) |
| Estudio | Administrador del estudio (usuarios, roles, seguridad, configuración), Facturación (series de ambas áreas y facturación electrónica) |

### Migración de las bases existentes (`rbac_roles_by_area_v1`, una sola vez, al final de la siembra)
1. El área de un rol de sistema es fija; la de un rol propio sale de a qué áreas entraba (si entraba a Contabilidad, o a ninguna → Contabilidad).
2. Lo que el rol usaba en OTRA área (porque también tenía el permiso de entrada a ella) pasa a un rol nuevo de esa área, asignado a los mismos
   usuarios (nadie pierde acceso). El **Administrador** de sistema usa «Administrador de Administración» y «Administrador del estudio». Los demás
   obtienen un rol propio «<rol> (Administración)» / «<rol> (Estudio)». Un rol de sistema sin usuarios no genera copia.
3. Lo que el rol llevaba de un área a la que no podía entrar se quita (nunca se habría usado).
4. Cada rol queda con el permiso de entrada de su área.
Probado con una copia de los datos locales: Administrador → 3 roles (uno por área); los 3 Supervisores y el Contador conservaron su acceso a
Administración con un rol propio de esa área; los 13 Asistentes no cambiaron.

### API y pantallas
- `POST /users` y `PUT /users/:id` reciben `role_ids` (uno por área; `role_id` sigue aceptándose). `POST /roles` exige `area`; `GET /permissions/catalog?area=`
  devuelve solo lo asignable a esa área; guardar permisos rechaza los de otra área.
- Roles y permisos: una pestaña por área (cada una con sus roles y su matriz). El Super usuario se muestra en todas, solo lectura.
- Usuario: tres selectores (Contabilidad, Administración, Estudio) y la casilla «Acceso total (Super usuario)».

## 11. Paso 6 — la entrada a un área se deriva de los roles (hecho en local)

- Los permisos `estudio.access.accounting|administration|study_area` **ya no existen** en el registro ni en la base. Quien tiene un rol de un área
  entra a esa área; el Super usuario (área «todas») entra a las tres.
- El servidor los entrega al frontend dentro de la lista de permisos como códigos derivados `area.contabilidad`, `area.administracion` y
  `area.estudio` (no están en la base ni se asignan a roles). Así el selector de áreas, las guardas y el menú siguen igual; solo cambió el valor
  de `P.accessAccounting`, `P.accessAdministration` y `P.accessStudioArea`.
- Migración: las bases antiguas conservan las filas hasta que corren las migraciones que todavía las leen (`rbac_roles_by_area_v1` y los
  respaldos anteriores); al final de la siembra `retireAreaAccessPermissions` las borra con sus vínculos. En una base nueva no existen.
- Consecuencias: ya no hay que dar «entrar al área» a un rol (ni puede quitarse por error); los contadores de permisos de cada rol son exactos
  (antes sumaban 1 por el permiso oculto); crear o clonar un rol ya no agrega permisos por su cuenta.
- Probado con la copia de los datos locales de antes del paso 2 (cadena completa de migraciones): mismos roles y asignaciones que el paso 5, con un
  permiso menos por rol y sin ningún permiso de entrada en la base.

## 12. Pruebas por rol en local y correcciones (2026-12-28)

Se crearon 13 usuarios de prueba locales (`t_*`, uno por rol de sistema y uno con tres roles) y se probó con cada uno:
- **API**: 560 comprobaciones (30 rutas, con las dos variantes de área donde aplica); la respuesta coincide con el permiso en todos los casos.
- **Navegador**: inicio de sesión real, Inicio de cada área y visita a cada acceso, registrando redirecciones y errores de la API; además pantallas de Usuarios, edición
  de usuario con tres áreas, Nueva venta e Historial.

Errores hallados y corregidos:
1. **Reportes financieros y estado de cuenta** pedían la configuración completa del estudio (ahora solo del área Estudio) y sin ella imprimían el PDF sin nombre ni logo.
   Ahora usan el membrete (`/firm-config/branding`), que ve todo rol.
2. **Gerencia de Administración** no veía el membrete: el historial de comprobantes daba 403. Ahora el membrete se agrega a Encargado de archivos,
   Gerencia de Administración y Analista (los demás ya lo tenían) y se completa en las bases existentes.
3. **Contabilidad perdía la lista de usuarios** para asignar equipos y responsables (era de Usuarios, ahora Estudio): nuevo `GET /users/directory`
   (nombre, usuario, roles; sin DNI, teléfono, dirección ni correo) para quien tiene `users.view`, «ver todas las empresas» o edita controles,
   liquidaciones o declaraciones.
4. **Contador**: el acceso «Empresas» de Inicio lo mandaba de vuelta a Inicio (la ruta pedía `controls_view`, que el Contador no tiene; ahora pide
   `company_credentials.view`, igual que su menú y la pantalla).
5. **Gerencia de Administración** veía el botón «Nueva venta» sin poder emitir; y «Ver historial» se mostraba a quien no puede verlo. Ahora dependen de su permiso.
6. **Usuarios** mostraba los roles de las áreas sin distinguirlos («Supervisor, Supervisor (Administración)»): ahora una etiqueta por rol con su área.

### Segunda ronda: prueba completa (2026-12-28)

- **Todas las rutas de la API** (385, leídas de `routes.go`): 3 899 peticiones con los 14 usuarios de prueba. Lo no permitido responde 403 en todos los casos; las
  lecturas permitidas no dan 403 salvo las que además filtran por empresa o por área (esperado). Escrituras con área (series, ventas, productos, categorías, ambas áreas):
  112 comprobaciones, 0 diferencias.
- **Navegador**: 13 usuarios × 39 pantallas: la pantalla abre o redirige exactamente según su permiso (0 diferencias) y 61 botones (Nueva empresa, Importar,
  Nuevo/Editar/Eliminar de productos, pagos, series, usuarios, copiar desde Contabilidad…) aparecen solo con su permiso.
- **Roles y usuarios por API**: crear un rol por área; área inválida rechazada; un permiso de otra área se rechaza; clonar; usuario con tres áreas; dos roles de la misma área
  rechazado; lista vacía rechazada; quitar el rol de un área o pasar a Super usuario cambia el acceso al instante (sin cerrar sesión); el Administrador de Estudio administra
  roles de todas las áreas y el de Contabilidad no ve la pantalla de roles.

Errores hallados y corregidos en esta ronda:
7. **Calendario y claves de empresas sin permiso** en su lectura (`GET /finance/calendar*`, `GET /finance/company-credentials*`): cualquier usuario con sesión podía leerlos.
   Ahora piden calendario/controles (calendario) y ver claves o actualizar gerente (claves).
8. **Productos**: `/products/new`, `/products/:id/edit` y las de Administración se abrían con solo «ver»; ahora piden crear o editar.
9. **Roles**: un usuario eliminado seguía contando como «usuario» del rol y impedía eliminarlo para siempre. Ahora solo cuentan los usuarios vigentes y al eliminar el rol
   se limpian esas filas (prueba nueva `TestRoleService_usuariosEliminadosNoRetienenElRol`).

Sin corregir (decisión pendiente):
- La tarjeta de Administración en el selector sigue «Próximamente» (una prueba lo exige); el área ya tiene ventas, productos, libros, calendario y cumpleaños.
- «Constitución de empresas» y «Finanzas» de Administración son pantallas «En construcción» que ven todos los roles del área (también el Emisor).
- Analista abre Comprobantes con el filtro de empresas vacío (no tiene permiso de ver empresas).
- La lista de Usuarios no está paginada en el servidor (regla del proyecto).
- Un administrador de Usuarios puede asignar el rol Super usuario (ya era así).
