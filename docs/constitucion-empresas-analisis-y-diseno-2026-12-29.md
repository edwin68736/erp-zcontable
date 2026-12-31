# Constitución de empresas — análisis del Excel actual y diseño del módulo (2026-12-29)

Documento de análisis y diseño. **No hay nada implementado todavía**: hoy `Administración → Constitución de empresas` es una
pantalla «En construcción» (`ADMIN_SECTIONS` en `frontend/src/navigation/sidebarConfig.ts`).

Fuente: `13.- CONTROL CONSTITUCIONES 2.02.xlsx` (14 hojas, 5 visibles de trabajo + soporte). Todas las cifras de este
documento salen de leer el archivo real (celdas, fórmulas, listas desplegables y reglas de color), no de supuestos.
Lo que es **interpretación mía** y debe confirmar el estudio está marcado con ⚠️.

> **Versión 2 (misma fecha).** La primera lectura no vio los **901 comentarios de celda** del libro (la librería de lectura los
> ignora: aparecen como notas vacías). Una segunda pasada leyendo el archivo por dentro (XML) los recuperó y cambió varias
> conclusiones: ahora se entiende qué es «GRUPO CERRADO» y «CAMBIO PLAN», qué es la diferencia entre planes, de dónde sale la
> notaría y la provincia de cada empresa, cuáles son los **cargos adicionales** y cómo se tratan las devoluciones. Esos
> comentarios son, en la práctica, **datos que viven fuera de las columnas** (sección 3.5). También se descubrió que el libro viene de
> **Google Sheets** (varios usuarios a la vez) y que **se corrigió una cifra**: los «106 pendientes de cobro» de la primera versión
> no eran deuda real (sección 4.1).

---

## 0. Decisiones del estudio (confirmadas por el usuario el 2026-12-29)

1. **Las hojas antiguas ocultas (`C. SOCIOS`, `C. INDEPENDIENTE`) ya no se usan.** No se analizan ni se migran.
2. **No se importa el Excel como historial.** El módulo se trabaja **desde cero**: los expedientes nuevos nacen en el sistema. El Excel
   queda como archivo histórico fuera del ERP. (Queda por decidir qué pasa con los trámites que hoy están en curso: pregunta 1.)
3. **El pago a la notaría lo cobra el estudio al cliente.** Normalmente el cliente no paga directo a la notaría; el estudio recibe el
   dinero y paga a la notaría (los casos «pagaron en notaría Más Cárdenas» son la excepción). Por tanto los derechos notariales y registrales
   son **costos que el estudio adelanta y cobra** (ingreso y egreso del mismo expediente), con una marca de «pagado directo por el cliente» solo para la excepción.
4. **Las plantillas de documentos y el seguimiento en SUNARP SÍ entran en el alcance**, porque ya forman parte del trabajo diario del
   Excel (hoja `ESQUEMA`: «seleccionar de la carpeta de formatos»; comentarios «realizar consulta SIGUELO»).
5. **`C`, `G` (y `L`) no son personas fijas sino usuarios del sistema**: el responsable de cada expediente será un **usuario real del ERP**,
   no una letra. Los permisos se asignan por rol (sección 9.5), no por nombre de persona.

---

## 1. Resumen ejecutivo

- El estudio vende **5 servicios** (4 planes de constitución + modificaciones). Cada uno tiene su hoja, con su propio
  recorrido de etapas y su propio código de empresa: `ZS` Socio Arequipa, `ZI` Independiente Arequipa, `ZL` Independiente
  Lima, `ZA` SAC-S 100 % virtual, `MF` Modificaciones.
- Hay **~1.090 expedientes** (sep 2024 → dic 2026; ~75 nuevos al mes entre todos los planes) y **S/ 507 756** de costo total
  facturado en el histórico. La columna ESTADO marca 106 trámites como «PENDIENTE», pero **no son 106 deudas**: 47 son trámites abandonados con el adelanto retenido, 37 están en curso (≈ S/ 12 300 por cobrar), 4 terminaron con saldo pendiente (S/ 875) y 18 son modificaciones.
- El Excel funciona como **base de datos + tablero + checklist + caja chica + control de productividad** a la vez. Eso es
  lo que hay que separar al sistematizar: un expediente con etapas, cobros, egresos, certificados digitales, tarifario y
  reportes.
- **Hallazgo clave de la segunda pasada:** de los 1 019 expedientes de constitución, **888 terminaron, 79 siguen en curso y 52
  fueron abandonados por el cliente** («GRUPO CERRADO»). Casi todo lo que el Excel muestra como «PENDIENTE» de cobro son trámites
  abandonados con el adelanto ya retenido, no deuda por cobrar. El sistema debe distinguir *abandonado*, *en curso* y *terminado*.
- Una parte importante de la información está **en los comentarios** (provincia, notaría, citas de firma, motivo por el que un
  trámite está detenido, cargos extra de S/ 20–50, devoluciones). Hay que convertirla en campos reales.
- El Excel ya cae en problemas reales (sección 8): importes guardados como texto, fechas como texto, día/mes invertidos
  (4 casos en Modificaciones), RUC repetidos, métodos de pago escritos de dos formas, fórmulas con referencias rotas.
- **Recomendación de librería (sección 10):** usar una **grilla de datos con estilo Excel sobre registros estructurados**
  (no una «hoja de cálculo» libre). Candidata principal: **RevoGrid (MIT)**; alternativas: AG Grid Enterprise (de pago) o
  react-datasheet-grid (MIT, más simple). **Univer no se recomienda como pieza principal** porque guarda un libro
  completo y no filas de base de datos, y chocaría con permisos por columna, reportes SQL, paginación del lado del
  servidor y auditoría. Antes de decidir conviene un **spike de 1–2 días con datos reales** (sección 12, fase 0).

---

## 2. Inventario del Excel

| Hoja | Visible | Filas de datos | Qué es |
|---|---|---|---|
| `C. SOCIO` | sí | 259 (n.º 2239–2497) | Plan Socio Arequipa, código `ZS` |
| `C. INDEPENDIENTE AQP` | sí | 294 (3000–3293) | Plan Independiente Arequipa, `ZI` |
| `C. INDEPENDIENTE LIMA` | sí | 206 (6001–6206) | Plan Independiente Lima, `ZL` |
| `C. SACS` | sí | 260 (4000–4559) | Plan 100 % virtual, SAC-S, `ZA` (todo el Perú) |
| `MODIFICACIONES` | sí | 68 (5000–5067) | Trámites sobre empresas ya constituidas, `MF` |
| `CERTIFICADOS P1` | sí | 13 bloques apilados (paquetes 1 a 9) | Control de certificados digitales comprados por paquete |
| `ANEXO` | sí | — | Tarifario de los 4 planes + precios de servicios sueltos + mini-calculadora de costos |
| `RESUMEN PRODUCTIVIDAD` | sí | — | Conteo mensual por plan y por asistente, tiempo promedio, meta 4 días / límite 5 días |
| `ESQUEMA` | sí | — | Checklist del expediente de constitución (13 puntos) |
| `TABLA MAC` | sí | vacía | Sin contenido |
| `BASE DE DATOS` | **oculta** | — | Listas desplegables (catálogos de estados, métodos de pago, trámites) |
| `E.RESULTADOS` | **oculta** | — | Estado de resultados mensual (ingresos, costo del servicio, utilidad bruta, margen) |
| `C. SOCIOS` | **oculta** | 218 | Versión antigua (2024) del plan Socio. **Descartada** (decisión 1) |
| `C. INDEPENDIENTE` | **oculta** | — | Versión antigua del plan Independiente. **Descartada** (decisión 1) |

Volumen por mes (fecha de apertura): ver sección 3. Cada hoja tiene fila 1 congelada y 4–6 columnas congeladas
(n.º, razón social), filtros automáticos y **miles de celdas con lista desplegable** (≈ 2 300–4 000 por hoja).

Detalles de la segunda pasada:
- El libro **viene de Google Sheets** (los hilos de comentarios lo indican). Trabajan varias personas a la vez; el sistema debe
  soportar edición simultánea (ver sección 10.5).
- Las filas antiguas y las **columnas de egresos están ocultas** en la vista diaria (≈ 160–220 filas ocultas por hoja y 5–7 columnas de
  costo ocultas): quien trabaja el día a día no ve los costos.
- Hay 3 «tablas» de Excel (Table_1/2/3) definidas sobre la hoja Socio (bloque de datos y bloque de ingresos/egresos por separado).
- La columna **`ASIT.` (asistente) solo se usa desde agosto de 2026** en todas las hojas: antes no se registraba quién llevaba cada trámite.
- Las **marcas «ÚLTIMA DE [MES]»** (≈ 114 comentarios en la columna N°) señalan el último expediente de cada mes: es el corte mensual manual
  que usan los reportes (por eso los rangos de las fórmulas se escriben a mano).

---

## 3. Los cinco servicios y su recorrido (etapas)

Todas las hojas comparten un **bloque de identificación** y un **bloque económico**; cambia el **bloque de etapas**.

**Identificación (todas):** `ASIT.` (asistente responsable: `C`, `G`; en Modificaciones también `L`), `COD` (prefijo del
plan), `N°` (correlativo), `RAZÓN SOCIAL`, `FECHA DE APERTURA`.

**Económico (todas):** `ADELANTO`, `MÉTODO 1`, `SALDO`, `MÉTODO 2`, `COSTO TOTAL`, `ESTADO` (CANCELADO / PENDIENTE) y, a
la derecha, los **egresos**: reserva de nombre, derechos notariales, derechos registrales, otros, total egresos
(Independiente añade testimonio; SAC-S usa certificados en vez de notariales; Modificaciones añade «abogada»).

### 3.1 Etapas por plan

| # | Plan Socio AQP (`ZS`) | Independiente AQP (`ZI`) | Independiente Lima (`ZL`) | SAC-S virtual (`ZA`) | Modificaciones (`MF`) |
|---|---|---|---|---|---|
| 1 | N.º solicitud, título y **reserva de nombre** | igual | igual | **Generar links de validación** | **Trámite** (14 tipos) |
| 2 | **Objeto social** | igual | igual | **Validación de identidad** | **Requisitos** |
| 3 | **Documentos/declaraciones** → fecha «doc listo» → *días* | igual (*plazo elab. doc*) | **Ficha de solicitud completa** | **Objeto social** | **Minuta** |
| 4 | **Firma** | igual | **Docs enviados a notaría** | **Certificado digital descargado** | **Documentos firmados** |
| 5 | **Acto constitutivo** (OK / OK, ENVIADO) | igual | monto de capital | monto de capital | costo y **pago notaría** |
| 6 | Monto de capital | igual | **Pago notaría** → n.º **kárdex** | **Acto constitutivo** | presentación **SUNARP** + n.º título |
| 7 | **Pago notaría** (+ fecha de pago) | igual | **Firma AC** | **Firma digital** | **Aprobado RRPP** |
| 8 | **Expediente notaría** | igual | presentación **SUNARP** + n.º título | **Pago SUNARP** | n.º **escritura** |
| 9 | Presentación **SUNARP** + n.º título | igual | **Aprobado RRPP** | n.º título | **Entrega de testimonio** |
| 10 | **Inscrito SUNARP** | igual | **RUC** | **Aprobado RRPP** | **Regreso libro de actas** |
| 11 | **RUC** | igual | fecha finalización → *plazo* | **RUC** | fecha finalización → *días* |
| 12 | **Contrato contable** | **Testimonio** (SOLICITADO / EN OFICINA / ENTREGADO) | — | fecha finalización → *plazo* | — |
| 13 | fecha finalización → *plazo* | fecha finalización → *plazo* | — | — | — |

Cada celda de etapa guarda un **estado** (lista desplegable) y a veces una **fecha** al lado. El recorrido real es
secuencial pero **no se fuerza**: se puede marcar cualquier celda en cualquier orden.

### 3.2 Catálogos reales (hoja oculta `BASE DE DATOS` + valores efectivos)

| Campo | Valores en la lista | Valores que realmente aparecen además |
|---|---|---|
| Reserva de nombre | PENDIENTE, OBSERVADO, REINGRESADO, OK | GRUPO CERRADO |
| Objeto social | EN PROCESO, ENVIADO, PENDIENTE CONFIRMACION, OK | GRUPO CERRADO |
| Documentos/declaraciones, ficha, requisitos, minuta… | EN PROCESO, OK (o PENDIENTE, OK) | GRUPO CERRADO |
| Firma | PENDIENTE, OK | GRUPO CERRADO, CERRAR GRUPO |
| Acto constitutivo | PENDIENTE, OK, ENVIADO («OK, ENVIADO») | BORRADOR ENVIADO, GRUPO CERRADO |
| Pago/expediente notaría | PENDIENTE, OK | — |
| Inscrito SUNARP / Aprobado RRPP | PENDIENTE, OBSERVADO, LIQUIDADO, REINGRESADO, OK | GRUPO CERRADO |
| Contrato contable | FIRMO, PENDIENTE, CAMBIO PLAN, DESISTIO | MENSAJE FINAL |
| Método de pago | YAPE, TRANSFERENCIA, EFECTIVO | «TRANSF.» (variante de TRANSFERENCIA) |
| Estado de cobro | PENDIENTE, CANCELADO | — |
| Testimonio | SOLICITADO, EN OFICINA, ENTREGADO | — |
| Trámite (modificaciones) | 11 en la lista (Transformación, Cambio gerente, Aumento objeto social, Aumento de capital, Ampliación facultades, Aumento de socios, Varios actos, Donación de acciones, Cambio de razón social, Liquidación, Reducción de capital) | + Modificación objeto social, Nombramiento de apoderado, Transferencia titular gerente (escritas a mano) |

Distribución real de los campos de cierre (histórico completo):

| Plan | Contrato contable | Estado de cobro |
|---|---|---|
| Socio | FIRMO 139 · CAMBIO PLAN 43 · PENDIENTE 26 · DESISTIO 15 · MENSAJE FINAL 3 | CANCELADO 239 · PENDIENTE 20 |
| Independiente AQP | — | CANCELADO 268 · PENDIENTE 26 |
| Independiente Lima | — | CANCELADO 197 · PENDIENTE 9 |
| SAC-S | — | CANCELADO 227 · PENDIENTE 33 |
| Modificaciones | — | CANCELADO 45 · PENDIENTE 18 (5 sin estado) |

#### Cómo se leyeron los estados «raros» (segunda pasada, con evidencia de filas y comentarios)

| Valor | Dónde aparece | Qué significa (evidencia) | Cómo modelarlo |
|---|---|---|---|
| **GRUPO CERRADO** / CERRAR GRUPO | 52 expedientes (Socio 13, AQP 10, Lima 9, SAC-S 20), escrito en la **etapa donde el trámite se detuvo** | **El cliente abandonó o paralizó el trámite en esa etapa y se cerró su grupo de WhatsApp.** Ninguno de los 52 tiene RUC ni fecha de finalización y las etapas siguientes están vacías; 47 de 52 quedan «PENDIENTE» de cobro con el adelanto ya cobrado. Comentarios en esas filas: «NO CONTINUÓ CON EL TRÁMITE», «SEÑOR SOLICITO NO SEGUIR CON EL PROCESO», «SE VENCIÓ SU ACTO Y NO VOLVIÓ A RESPONDER», «NO HUBO RESPUESTA MÁS DE UN MES», «INDICÓ QUE SE PAUSARÁ EL PROCESO». Hay razones sociales como «a la espera del formulario» o «a la espera del nombre» (el cliente nunca los envió) | estado final **Abandonado** del expediente + **etapa en que se detuvo** + **motivo** + qué pasó con el dinero (retenido / devuelto) |
| **CAMBIO PLAN** (contrato contable, 43) y comentarios «CAMBIO A PLAN SOCIO / INDEPENDIENTE» (18) | Socio e Independiente | **Cambio de plan, en cualquiera de las dos direcciones.** La hoja `ANEXO` lo explica: *Plan Socio = «firma contrato de contabilidad por 6 meses»*; *Independiente AQP = «no incluye servicio de contabilidad»*; Lima: «no firma contrato de contabilidad» y solo se ofrece en La Victoria y Miraflores; SAC-S: «firma virtual, disponible para todo el Perú». O sea, el plan Socio es el precio con descuento a cambio de quedarse como cliente contable 6 meses | evento **«cambio de plan»** con fecha, plan anterior y nuevo, y ajuste de precio |
| **DESISTIO** (15) y **MENSAJE FINAL** (3) | contrato contable del plan Socio | Los 18 tienen RUC y fecha de finalización y están CANCELADOS: **la constitución sí se completó y se cobró; lo que no ocurrió fue la firma del contrato de contabilidad.** DESISTIO = el cliente lo rechazó; MENSAJE FINAL = ⚠️ el estudio le envió el mensaje de cierre y no hubo respuesta (por confirmar) | resultado comercial **«No se convirtió en cliente»** con motivo |
| **PENDIENTE** (contrato, 26) | plan Socio | 25 de 26 ya terminaron la constitución y **aún no firman**: es el embudo de conversión. Comentarios: «EN OFICINA INDICÓ QUE REGRESARÍA A FIRMAR EL CONTRATO», «FIRMARÁ 1/07/2026», «PAGÓ HONORARIOS ADELANTADOS PERO NO ENVIÓ SU USUARIO Y CLAVE SOL (FALTA ACTIVAR SU FICHA RUC)» | pipeline de conversión con **fecha comprometida** y alerta |
| **FIRMO** (139+2) | plan Socio | se convierte en cliente contable | crear la empresa en el ERP |
| LIQUIDADO / OBSERVADO / REINGRESADO | SUNARP | título que SUNARP pidió pagar más, observó o que se volvió a presentar | contador de observaciones y reingresos por título |

**Los 1 019 expedientes de constitución, por situación real:**

| Plan | Terminados | En curso | Abandonados |
|---|---|---|---|
| Socio | 220 | 26 | 13 |
| Independiente AQP | 253 | 31 | 10 |
| Independiente Lima | 189 | 8 | 9 |
| SAC-S | 226 | 14 | 20 |
| **Total** | **888 (87 %)** | **79 (8 %)** | **52 (5 %)** |

De los 79 en curso, **19 llevan más de 60 días abiertos** sin marcarse como abandonados: son candidatos a revisar (el sistema debe avisar).

### 3.3 Reglas escondidas en fórmulas y colores

| Regla | Dónde está | Qué hace |
|---|---|---|
| **Plazo total** = fecha finalización − fecha apertura | columna `PLAZO` | ≥ 31 días en **rojo**, ≤ 30 en **verde** |
| **Plazo de elaboración de documentos** = fecha «doc listo» − apertura | `DIAS` / `PLAZO ELAB. DOC` | > 5 en rojo (Socio), ≥ 6 rojo / ≤ 5 verde (AQP). Meta del estudio: **4 días** (límite **5**) |
| Estado por texto | etapas (`OK`, `EN PROCESO`, `PENDIENTE`) | verde / amarillo; `LIQUIDADO` morado; `ENVIADO` azul |
| Color de fila por asistente | `ASIT.` = `C` → azul claro, `G` → gris | distingue a quién pertenece el trámite |
| Correlativo | `COD` = `IF(N°<>"","ZS","")`; `N°` = anterior + 1 | genera el código y el número |
| Totales de egresos | `=SUM(...)` | suma de las columnas de gasto |
| Certificados | vencimiento = fecha validación + 15 días; restante = total − usados | ver sección 5 |

Estas reglas son **reglas de negocio** que el sistema debe aplicar solo (semáforo de plazos, alertas, correlativo), no
fórmulas que cada usuario puede romper.

### 3.4 Tiempos reales (cálculo sobre fechas válidas)

| Plan | Plazo medio | Mediana | Pasan de 30 días |
|---|---|---|---|
| Socio | 31,2 d | 24 | 82 de 220 (37 %) |
| Independiente AQP | 31,4 d | 27 | 103 de 253 (41 %) |
| Independiente Lima | 21,3 d | 18 | 28 de 189 (15 %) |
| SAC-S | 17,3 d | 13 | 22 de 226 (10 %) |
| Modificaciones | 77,2 d | 57 | 29 de 38 (76 %) |

Por asistente (`ASIT.` solo está llenada en las filas más recientes: ~25 % de las filas): los dos usuarios que figuran como `C` y `G` tienen
plazos medios parecidos (15–30 d según plan). **La productividad histórica real no es medible** porque el responsable no se
registró desde el principio; el sistema debe exigirlo desde el alta.

### 3.5 Lo que dicen los comentarios (901 en total)

| Tipo de comentario | Cantidad aprox. | Ejemplos | Qué dato encierra → campo propuesto |
|---|---|---|---|
| **Provincia / lugar** de la empresa | ≈ 380 (los más frecuentes: Islay-Mollendo, Moquegua, Camaná, Castilla-Aplao, Abancay, Andahuaylas, Espinar, Juliaca, Cusco, Huancayo, Callao, Lima) | «ISLAY_MOLLENDO», «MOQUEGUA», «CAMANA» (se escribe de 5 formas distintas) | **domicilio: departamento/provincia** (catálogo). En SAC-S sí existe la columna `CIUDAD` (51 valores distintos) |
| **Número de hoja de reserva** | ≈ 100 | «Z5838072» en la columna N° solicitud | número de hoja / solicitud de reserva |
| **Corte mensual** | ≈ 114 | «ÚLTIMA DE NOVIEMBRE» en N° | no hace falta: el sistema filtra por mes |
| **Notaría** | ≈ 61 | Holgado (19), Vilca (14), Morote (12), Más Cárdenas (5), Begazo (4), Torres, Linares | **catálogo de notarías** y notaría por expediente (cambia el costo) |
| **Motivo por el que una etapa está detenida** | ≈ 83 + 21 | «PENDIENTE OBJETO SOCIAL», «PENDIENTE DNI VIGENTE», «NO ENVIÓ LISTA DE BIENES», «A LA ESPERA DEL FORMULARIO», «PENDIENTE CORREO», «NO CONFIRMA OBJETO» | **observación por etapa** y marca **«esperando al cliente»** |
| **Retraso atribuido al cliente** | varios | «17 días, 13 retraso por cliente», «Retraso por parte del cliente al no enviar información a tiempo» | **días de espera del cliente** que se restan del plazo del estudio (hoy el plazo castiga al asistente por demoras del cliente) |
| **Cita de firma** | ≈ 22 | «LUNES 19 – 4:00 PM», «JUEVES 19 de marzo a las 3 pm», «FIRMARÁ 1/07/2026» | **fecha y hora de cita de firma** (agenda) |
| **Cargos adicionales** | ≈ 100 | «50 cargo de subgerente» (28), «nueva reserva S/30» (52), «+20 nueva documentación», «25 nuevo link de validación», «validación del cónyuge aporte en bienes S/50», «S/10 por partida de separación de patrimonios», «+100 por firma digital» | **líneas de cobro adicionales** por concepto (sección 4.5) |
| **Devoluciones / extornos** | 10 | «SE REALIZÓ EL EXTORNO DE S/300 (ADELANTO)», «EMPRESA SE LE HIZO DEVOLUCIÓN DE 200, SE LE COBRÓ SOLO 50 POR RESERVA Y AVANCES ADMINISTRATIVOS», «EMPRESA DESCONTADA: DEVOLUCIÓN» | **devolución** como movimiento, y regla de retención (S/ 50) |
| **Descuentos de reserva de nombre** | ≈ 8 | «se descontó la reserva de nombre 25.00», «25 menos por la reserva de nombre» | descuento por reserva ya hecha |
| **Comprobantes y forma de cobro** | ≈ 10 | «FACTURA 18 %», «no se emitió NV», «(-100) indica en TK 2515», «PAGO NO REGISTRADO EN CUENTA», «CARGADO A CUENTA CONTABILIDAD», «24/09 PAGO A CONTADOR», «PENDIENTE RH» | **comprobante por cobro** (nota de venta / ticket / factura) y conciliación; cobros que se cargan **a la cuenta de contabilidad mensual** del cliente |
| **Entregas** | ≈ 12 | «ENTREGADO A GERENTE EN NOTARÍA», «ENTREGADO A LA PRESIDENTA», «SE ENTREGÓ LIBRO DE ACTAS Y MATRÍCULAS AL GERENTE 03/12», «entregado a asistente 16/3/26» | **entrega de documentos** (qué, a quién, cuándo) |
| **Números de documento** | ≈ 20 | «KARDEX 10607», «EP: 1262», «1ER TÍTULO: 906920», «672949 título vehicular» | kárdex, n.º de escritura pública, títulos adicionales |
| **Consulta a SUNARP** | 4 | «SERVIDOR: Realizar consulta SIGUELO» en la columna del n.º de título | recordatorio de consultar **SIGUELO** (seguimiento público de SUNARP) |
| **Reglas del tarifario** (hoja ANEXO) | 17 | «Socios adicionales: cuando tiene más de 3 socios», «partida registral: más de 5 hojas S/10 la hoja», «hasta un capital de 100 000; si es mayor el costo es 500», «mantenimiento anual: pago obligatorio cada 12 meses», «hoja de contabilidad: hasta facturación de ventas de 20 000», «declaración anual: solo obligatoria para Régimen MYPE y General» | **reglas del cotizador** |
| **Certificados** (hoja CERTIFICADOS) | 3 | «DUPLICADO DEL PEDIDO 4028 – no se descargó el certificado por error – se envió correo de revocatoria», «SALIÓ OBSERVADO POR EL TEMA DE NOMBRES» | certificado **duplicado/revocado/observado** |
| **Instrucciones de proceso** (ESQUEMA) | 2 | «Seleccionar de la carpeta de formatos», «Colocar en cada carpeta» | existe una **carpeta de formatos** (plantillas de documentos) |

Observaciones útiles:
- Las citas, los motivos de espera y los números de escritura/kárdex **no tienen columna**: se escriben a mano en un comentario y se
  pierden al filtrar o exportar.
- Los autores de los hilos son cuentas de Google Sheets («Estudio Contable Zapana & Chávez», «cd2025zc», un usuario nombrado y «Anonymous»):
  confirma que se trabaja en una hoja compartida sin identificar bien quién cambia qué.
- Dos comentarios del resumen de productividad explican una fórmula misteriosa: **`P7+R7-1`** resta una empresa porque «ZI-3277 VILAX:
  EMPRESA DESCONTADA – DEVOLUCIÓN», y otros dos («6168 DEVOLUCIÓN», «6160 DEVOLUCIÓN») la quitan del conteo de octubre. Es decir, **los
  trámites con devolución se descuentan de la productividad, pero a mano**.

---

## 4. Dinero: cobros, egresos, tarifario y resultados

### 4.1 Cobros (ingresos)

> **Corrección a la versión 1:** los 106 «PENDIENTE» no son 106 deudas. Separados por situación real: **47 son trámites abandonados**
> (adelanto retenido S/ 7 950; el «saldo» teórico de S/ 9 305 nunca se cobrará), **37 están en curso** (saldo por cobrar S/ 12 275),
> **4 terminaron con saldo pendiente real** (S/ 875) y **18 son modificaciones** (S/ 6 081, solo 3 con fecha de finalización). La
> deuda vencida de verdad es muy pequeña; el Excel no la distingue de lo abandonado.

Política de cobro visible en los encabezados: el **adelanto se paga «al inicio del proceso»** y el **saldo «al firmar documentos»**. El adelanto es
casi siempre el **50 %** del costo total (139 de 259 en Socio, 178 de 294 en AQP, 116 de 206 en Lima, 145 de 260 en SAC-S).
Cada expediente tiene hasta **dos pagos** (más los cargos adicionales, 4.5): adelanto (+ método 1) y saldo (+ método 2); costo total y estado
(PENDIENTE/CANCELADO). Hoy no se guarda **la fecha de cada pago** (solo la «fecha de pago de notaría» en 50 filas), ni quién
cobró, ni el comprobante emitido. En Modificaciones hay `ADELANTO 1` y `ADELANTO 2`.

### 4.2 Egresos (costo del servicio)
Columnas a la derecha, **llenadas solo en ~10 % de las filas** (p. ej. Socio: reserva de nombre 30 filas, derechos
notariales 27, registrales 6): el estudio hoy **no tiene el costo real de la mayoría de sus expedientes**. Importes típicos:
reserva de nombre S/ 15 o 26,40 (SAC-S 18,70), derechos notariales S/ 65 o 160–320 (Lima 200–500), testimonio S/ 50,
certificado digital S/ 42, derechos registrales S/ 100–400.

### 4.3 Tarifario (hoja `ANEXO`)
Cuatro tablas de precios por **tramo de capital** → `SID SUNARP` (costo) y `CLÁUSULAS/FACULTADES` (costo adicional), una por
plan. Ejemplo Arequipa Socio: capital hasta 5 000 → 250 / 470; 5 001–10 000 → 470 / 550; … hasta 1 000 000. Algunos
tramos son fórmula (`capital × 1,09 %`, `anterior − 500`), es decir, hay precios **calculados** y precios **escritos a mano**
mezclados. Aparte, una tabla de **servicios sueltos**:

| Servicio | Precio |
|---|---|
| Reserva de nombre | 30 |
| Socios adicionales (c/u) / Cargos adicionales (c/u) | 50 / 50 |
| Testimonio / Partida registral (máx. 5 hojas) / Vigencia de poder | 60 / 60 / 60 |
| Hoja de contabilidad / contabilidad cero | 200 / 100 |
| Declaración anual | 500 |
| Mantenimiento anual | 200 |
| Legalización de libros / Redacción de contratos | 50 / 50 |
| RNP bienes y servicios / consultor de obras / ejecutor de obras | 99 / 378 / 458 |

Y una **mini-calculadora** de aumento de capital (capital → notaría + abogado + contador + tasa registral 0,89 %).

### 4.4 Estado de resultados (hoja oculta `E.RESULTADOS`)
Mensual: ingresos por plan (**adelantos, saldos cobrados, saldos pendientes**) → costo del servicio por plan → utilidad bruta
por plan → margen bruto (hoy `0,52` fijo). Solo el bloque de ingresos de noviembre está calculado; costos y utilidad están
vacíos. Es el **reporte financiero que el estudio quería y nunca pudo cerrar** por faltar el costo.

### 4.5 Cargos adicionales, devoluciones y rentabilidad

**Cargos adicionales** (hoy escritos en comentarios y sumados a mano en `COSTO TOTAL`):

| Concepto | Monto visto | Regla |
|---|---|---|
| Cargo de subgerente / cargo adicional | S/ 50 | tarifario: cargos adicionales S/ 50 c/u |
| Socio adicional | S/ 50–60 | más de 3 socios, sin importar el tipo de sociedad |
| Nueva reserva de nombre | S/ 30 | cuando el nombre sale observado o el cliente lo cambia (52 casos); a veces se descuenta la reserva anterior (S/ 15–26,40) |
| Nueva documentación / modificación de documentos | S/ 20–50 | cuando el cliente cambia datos después de preparados los documentos |
| Link de validación nuevo (SAC-S) | S/ 25 | |
| Validación del cónyuge (aporte en bienes, SAC-S) | S/ 50 | |
| Partida de separación de patrimonios | S/ 10 | |
| Firma digital | S/ 100 | en algunos casos del plan Socio |
| Modificación de minuta | S/ 50 | |
| Redacción de acta (modificaciones) | S/ 50 | |

Un cobro ya no es un solo «costo total» sino **costo base del tarifario + cargos adicionales**; al registrarlos por concepto se puede
medir cuánto aportan y por qué ocurren (reservas repetidas = datos mal enviados por el cliente).

**Devoluciones.** Cuando el cliente abandona después de adelantar, hay tres desenlaces vistos: el estudio **retiene** el adelanto (47 casos
«PENDIENTE»), lo **devuelve menos S/ 50** «por reserva y avances administrativos», o lo **extorna** completo. Falta confirmar la regla (pregunta 1).

**Rentabilidad (solo con los ≈ 100 expedientes que sí tienen egresos; muestra no representativa):** margen Socio ≈ 54 %, Independiente AQP ≈ 68 %,
Lima ≈ 43 %, SAC-S ≈ 56 %. Ticket medio por expediente: Socio S/ 381, AQP S/ 551, Lima S/ 593, SAC-S S/ 307, Modificaciones S/ 1 041.
Ingresos del último trimestre completo (por mes de apertura), por plan: Socio S/ 4–12 mil, AQP S/ 7–10 mil, Lima S/ 5–13 mil,
SAC-S S/ 4–7 mil, Modificaciones S/ 1–5 mil al mes.

---

## 5. Certificados digitales (hoja `CERTIFICADOS P1`)

Solo para el plan SAC-S (cada socio necesita certificado digital). Se compran por **paquetes** (hay 13 bloques apilados en la
misma hoja, numerados del paquete 1 al 9, de 50–100 certificados, con vigencia de 90 días desde la compra):

`Paquete` → `fecha inicio`, `fecha fin` (= inicio + 90), `total` y `restante` (= total − usados) → por certificado:
`N.º`, fecha solicitud, **n.º de pedido** (`PD2026…`), **empresa** (texto libre tipo «ZA- 4216 NOMBRE…»), validación
(Ok / Pendiente / No realizado), fecha de validación, **vencimiento = validación + 15 días**, descarga (casilla), y
«certificado adicional S/ 50».

Problemas: la empresa va **escrita a mano** (no enlazada al expediente `ZA-nnnn`), el mismo paquete tiene 2 certificados por
empresa casi siempre (uno por socio) sin forma de saberlo, y el «restante» se cuenta con `COUNTA` sobre un rango fijo (da
−11 en un paquete). El plazo de 15 días tras validar es una **alerta de vencimiento** natural.

---

## 6. Productividad (hoja `RESUMEN PRODUCTIVIDAD`)

Por mes (oct, nov, dic) × plan × asistente (usuarios `G` y `C`): **cantidad** de expedientes abiertos y **tiempo promedio**
(`AVERAGEIFS`). Todo son `COUNTIFS`/`AVERAGEIFS` con **rangos fijos escritos a mano** (`E214:E257`, `E238:E294`…), que hay
que editar cada mes; hay ya inconsistencias (el rango de diciembre llega a la fila 281 en una columna y a 257 en otra, y
una fórmula resta `-1` sin explicación). Octubre: 78 expedientes nuevos; noviembre: 74 (meta 4 días, límite 5).

---

## 7. Checklist del expediente (hoja `ESQUEMA`)

Procedimiento de calidad previo a notaría. **Documentos Notaría Linares** (9): 1 solicitud de reserva de nombre, 2 reserva de
nombre (verificar escritura y vigencia), 3 DNI de socios (+ cónyuges, + partida si hay separación de bienes), 4 objeto social
(nombre en el encabezado, aprobado por el gerente, máx. 1 000 palabras), 5 DJ aporte de dinero (monto = letras, datos,
firma y huella), 6 inventario valorado de aporte de bienes (marca/modelo/serie), 7 declaración de beneficiario final,
8 constancia de acto constitutivo, 9 acto constitutivo. **Documentos Registros** (4): 10 expediente escaneado, 11 partida
registral, 12 anotación de inscripción, 13 RUC. Más un paso 0 (elegir matriz E.I.R.L. o S.R.L./S.A.C. y llenarla).

Hoy es solo texto. En el sistema es un **checklist por expediente** con quién lo verificó y cuándo.

---

## 8. Problemas de calidad de datos detectados

| Problema | Evidencia | Consecuencia |
|---|---|---|
| Importes guardados **como texto** | `"  175.00 "`, `"4,500.00"`; 78/259 filas en Socio, 87/294 en AQP | las sumas fallan o dependen de celdas vecinas |
| Fechas como **texto** o con día/mes invertido | `"8/5/2026"`, `"01/09/2026"`, `"no biometrico"`; **4 filas en Modificaciones** con fin < apertura (p. ej. 2024-09-18 → 2024-05-12, debería ser 12-05) | plazos negativos o absurdos (78, 280 días) |
| Métodos de pago con **dos grafías** | `TRANSF.` / `TRANSFERENCIA` (≈ 80 filas) | reportes por método incompletos |
| Capital inconsistente | SAC-S con `5`, `3.998`, `2` (probablemente en miles) junto a `4500`, `6000` | tarifa por tramo mal calculada |
| **RUC duplicados** y vacíos | 5 RUC repetidos; ≈ 36–41 filas sin RUC por hoja | no se puede cruzar con SUNAT ni con el cliente |
| Razones sociales repetidas | 1 en Socio, 1 en Lima, 6 en Modificaciones (normal en modificaciones) | confusión de expediente |
| **Fórmulas con referencias rotas** | `PLAZO` Socio usa `X2-FJ2=0` (columna ajena); `DOCUMENTOS DECLARACIONES` con `#NAME?` (función `IMAGE` que Excel no reconoce) | funciona por casualidad |
| Estados que se «inventan» | «GRUPO CERRADO», «CERRAR GRUPO», «MENSAJE FINAL», «BORRADOR ENVIADO» fuera de la lista | no se puede reportar fiable |
| Columnas distintas por plan para el mismo concepto | `FIRMA`/`FIRMA AC`/`FIRMA DIGITAL`, `PLAZO`/`DIAS`/`DIAS TRANSCURRIDOS` | no se pueden comparar planes |
| Rangos de reportes escritos a mano | `E214:E257` etc. | cada mes alguien edita fórmulas |
| Sin auditoría | nadie sabe quién cambió qué | errores no rastreables |
| Sin responsable histórico | `ASIT.` llena en ~25 % | productividad no medible |
| La información está **en comentarios** | 901 comentarios con provincia, notaría, citas, cargos extra, devoluciones | no se puede filtrar, sumar ni auditar |
| Egresos y costos **ocultos** por defecto | 5–7 columnas de costo ocultas en cada hoja | quien opera no ve el costo; nadie lo completa (≈ 10 %) |
| «Pendiente» mezcla deuda, abandono y trámite en curso | 106 «PENDIENTE» = 47 abandonados + 37 en curso + 22 otros | la deuda real se sobreestima |
| Productividad ajustada a mano | `-1` en una fórmula; empresas «descontadas» por devolución | cifras que nadie puede reproducir |
| Plazo penaliza al asistente por demoras del cliente | «17 días, 13 de retraso por cliente» | indicadores injustos y poco útiles |
| Sin vínculo con el cliente real | el expediente no apunta a la empresa del ERP | al terminar hay que re-registrar a mano |

---

## 9. Qué debe hacer el sistema (todo lo que hoy se hace en el Excel)

### 9.1 Mapa Excel → sistema

| Hoy en el Excel | En el sistema |
|---|---|
| 5 hojas, una por plan | **un solo tipo «expediente»** con `plan` y una pantalla/vista por plan |
| Celdas de etapa con lista desplegable | **etapas configurables por plan** (catálogo), cada una con estado, fecha, responsable y observación |
| Colores condicionales | **semáforos calculados** por el servidor (plazo, doc listo, vencimiento de certificado) |
| Fórmulas de plazo | campos **calculados** (no editables) |
| Correlativo por prefijo | **secuencia por plan** automática y sin huecos |
| `ADELANTO`/`SALDO`/métodos | **cobros** como registros (fecha, monto, método, quién) con saldo calculado |
| Egresos en columnas | **gastos** como registros por concepto, enlazables al expediente |
| `ANEXO` tarifario | **catálogo de tarifas** + **cotizador** (capital + plan + servicios → precio) |
| `CERTIFICADOS P1` | **paquetes de certificados** + certificados enlazados al expediente y al socio |
| `RESUMEN PRODUCTIVIDAD` | **reporte** por mes/plan/asistente generado desde datos |
| `E.RESULTADOS` | **estado de resultados** por plan y mes (ingresos − costo real) |
| `ESQUEMA` | **checklist** por expediente, quién y cuándo |
| Filtro automático / búsqueda | filtros del lado del servidor + vistas guardadas |
| Pegar desde otro Excel | **pegado de bloques en la grilla** con validación (no hay importación del historial) |
| Exportar | exportar a Excel (ya existe `exceljs` en el frontend) |

### 9.2 Modelo de datos propuesto

Tablas nuevas (prefijo `incorporation_`; las pantallas viven en el área Administración):

| Tabla | Para qué | Campos clave |
|---|---|---|
| `incorporation_plans` | catálogo de los 5 servicios | código (`ZS`,`ZI`,`ZL`,`ZA`,`MF`), nombre, ciudad/ámbito, correlativo inicial, activo |
| `incorporation_stage_defs` | etapas de cada plan, en orden | plan, clave, nombre, tipo (`estado`, `estado+fecha`, `número`, `casilla`), lista de valores permitidos, obligatoria, orden |
| `incorporation_files` | **expediente** (una fila = una fila del Excel) | plan, n.º, razón social, fecha apertura, asistente, supervisor, `company_id` (nulo hasta que exista), RUC, n.º solicitud, título reserva, capital, tipo de sociedad (EIRL/SAC/SRL/SACS), estado global (`en_curso`, `finalizado`, `cerrado`, `desistió`), fecha finalización, observaciones |
| `incorporation_file_stages` | valor de cada etapa del expediente | expediente, etapa, estado, fecha, usuario, observación (**historial: cada cambio es una fila**) |
| `incorporation_payments` | cobros | expediente, fecha, monto, método (catálogo), tipo (adelanto/saldo/otro), comprobante, usuario |
| `incorporation_expenses` | egresos | expediente, concepto (catálogo: reserva, notaría, registral, testimonio, certificado, abogada, otro), monto, fecha, comprobante |
| `incorporation_price_tiers` | tarifario por capital | plan, capital desde/hasta, SID SUNARP, cláusulas/facultades, vigente desde |
| `incorporation_services` | servicios sueltos | descripción, precio |
| `incorporation_modifications` | extiende el expediente para `MF` | trámite (catálogo), n.º escritura, requisitos/minuta/etc. (como etapas), costo notaría |
| `digital_cert_packages` | paquetes de certificados | n.º paquete, fecha inicio, vigencia (90 d), total |
| `digital_certificates` | cada certificado | paquete, expediente, n.º pedido, socio, estado validación, fecha validación, vencimiento (calculado), descargado, adicional |
| `incorporation_checklist_items` + `incorporation_file_checks` | plantilla del `ESQUEMA` y su verificación por expediente | ítem, expediente, verificado por, fecha |
| `incorporation_audit` | auditoría de cambios | quién, cuándo, campo, valor anterior/nuevo |
| `incorporation_charges` | **cargos adicionales** y conceptos del cobro (ver 4.5) | expediente, concepto (catálogo), monto, motivo, fecha |
| `incorporation_refunds` | devoluciones/extornos | expediente, monto, fecha, motivo, quién autorizó, método |
| `notaries` | catálogo de notarías | nombre (Holgado, Vilca, Morote, Más Cárdenas, Begazo, Torres, Linares…), ciudad, tarifas |
| `incorporation_appointments` | citas de firma / entregas | expediente, tipo, fecha y hora, lugar, responsable, estado |
| `incorporation_deliveries` | entrega de documentos | expediente, documento (testimonio, libro de actas, matrícula…), entregado a, fecha |
| `incorporation_stage_blocks` | periodos «esperando al cliente» | expediente, etapa, desde, hasta, motivo (catálogo) — **se resta del plazo del estudio** |

Campos adicionales del expediente (`incorporation_files`): **provincia/departamento**, **notaría**, **número de hoja de reserva (Z…)**, **kárdex**,
**n.º de escritura pública**, **motivo de abandono**, **etapa donde se detuvo**, **plan de origen** (para cambios de plan), **resultado comercial**
(firmó contrato / no firmó / pendiente con fecha comprometida), **fecha comprometida de firma de contrato**.

Decisión de diseño importante: **etapas como datos, no como columnas**. Si cada etapa fuera una columna de la tabla, cada
plan tendría 8–12 columnas propias y cualquier cambio de proceso obligaría a migrar la base. Con `stage_defs` el estudio
puede agregar una etapa nueva (p. ej. «biometría») sin tocar código, y la grilla se arma sola desde el catálogo del plan.
La contrapartida: reportes con más uniones; se mitiga con una vista SQL «expediente + estado por etapa» para el tablero.

### 9.3 Reglas de negocio que el sistema aplica solo

1. **Correlativo** por plan, asignado al crear, sin huecos y sin reutilizar.
2. **Plazo total** = finalización − apertura; **plazo de documentos** = «doc listo» − apertura; semáforo
   (≤ 30 verde / ≥ 31 rojo; documentos meta 4 / límite 5 días). Parámetros editables.
3. **Estado de cobro** = PENDIENTE si Σ cobros < costo total; CANCELADO al completar. Deja de ser un campo que se escribe.
4. **Estado global del expediente**: `finalizado` cuando tiene RUC y fecha de finalización; `cerrado` (ex «grupo cerrado»)
   y `desistió` como terminales **con motivo**.
5. **Vencimiento de certificado** = validación + 15 días, con alerta; **restante del paquete** = total − certificados enlazados.
6. **Monto de capital** se valida (número, > 0) y **sugiere el tramo del tarifario**.
7. Un **RUC** no puede repetirse entre expedientes de constitución (aviso, no bloqueo).
8. **Alertas**: expediente sin avance en N días, doc listo > 5 días, certificado por vencer, saldo pendiente > X días.
9. **Conversión a cliente**: al registrar el RUC (y, en Plan Socio, contrato contable = FIRMÓ) ofrecer **crear la empresa en
   el ERP** (`companies`, cliente tipo «estudio») con el asistente y el plan de suscripción ya asignados. Hoy esto es un
   doble registro manual.
10. **Responsable obligatorio** desde el alta (para medir productividad desde el primer día).
11. **Abandono**: marcar «Abandonado» exige etapa, motivo y qué pasa con el dinero (retener, devolver, devolver menos S/ 50); el expediente sale de
    «en curso», **no cuenta como deuda** y sale (o no) de la productividad según la regla que se decida.
12. **Alerta de trámite dormido**: en curso sin movimiento > N días (hoy hay 19 con más de 60 días).
13. **Plazo del estudio = plazo total − días esperando al cliente.** Se muestran los dos números.
14. **Cambio de plan** como evento: guarda plan anterior y nuevo, recalcula precio y deja historial; el plan Socio exige seguimiento del **contrato
    contable a 6 meses** (embudo: terminado y sin firmar → fecha comprometida → alerta).
15. **Cobros: adelanto al inicio y saldo al firmar**: el sistema sugiere el 50 % de adelanto y marca el saldo como «por cobrar en la firma»;
    cada cobro lleva **comprobante** (nota de venta, ticket o factura) y conciliación.
16. **Cotizador con reglas** del ANEXO: más de 3 socios → socio adicional; partida > 5 hojas → S/ 10 por hoja; capital > 100 000 → regla de S/ 500;
    plan Lima solo en distritos habilitados; cargos adicionales como líneas.

### 9.4 Pantallas

| Pantalla | Contenido |
|---|---|
| **Expedientes** (vista Excel) | pestañas por plan (Socio, AQP, Lima, SAC-S, Modificaciones); grilla editable con columnas = identificación + etapas del plan + cobro; filtros (asistente, estado, mes, pendientes, atrasados); orden; congelar columnas; **paginación del lado del servidor con el componente `Pagination`** (regla del proyecto); exportar a Excel |
| **Ficha del expediente** | todo el expediente en una vista: etapas con historial, cobros, egresos, checklist, certificados, documentos adjuntos, línea de tiempo |
| **Nuevo expediente / cotizador** | elegir plan, capital, servicios → precio y adelanto sugerido → crea con correlativo |
| **Cobros** | pendientes de cobro, por antigüedad, por asistente |
| **Certificados digitales** | paquetes, restante, certificados por vencer, vinculación a expediente |
| **Tablero** | atrasados, en curso por etapa, ingresos del mes, productividad por asistente/plan (reemplaza `RESUMEN PRODUCTIVIDAD`) |
| **Resultados** | ingresos vs costo real vs utilidad por plan y mes (reemplaza `E.RESULTADOS`) |
| **Configuración** | planes, etapas y listas de valores, tarifario, servicios, metas de plazo |
| **Documentos del expediente** | generación de documentos desde plantillas y seguimiento SUNARP (ver 9.6) |

### 9.5 Permisos (área Administración, ver `docs/permisos-por-area-propuesta-2026-12-28.md`)

Permisos propios del módulo (no reutilizar los de Contabilidad): `incorporation.view`, `incorporation.edit`,
`incorporation.create`, `incorporation.close`, **`incorporation.finance_view`** (ver cobros/egresos/resultados — hoy el
asistente ve todo el Excel, incluidos márgenes), `incorporation.finance_edit`, `incorporation.catalog` (planes/etapas/tarifas),
`incorporation.documents` (generar y descargar documentos), `incorporation.sunarp` (consultas de seguimiento). El asistente edita solo sus expedientes si el estudio lo decide.

### 9.6 Plantillas de documentos y seguimiento SUNARP (entran en el alcance)

**Plantillas.** La hoja `ESQUEMA` describe el expediente que se arma para la notaría y el registro. Cada documento pasa a ser una **plantilla**
que el sistema llena con los datos del expediente (razón social, socios, capital, objeto social, aporte en dinero o bienes, gerente):

| N.º | Documento (según `ESQUEMA`) | Datos que necesita |
|---|---|---|
| 0 | Matriz de constitución (E.I.R.L. o S.R.L./S.A.C.) | tipo de sociedad, datos base |
| 1 | Solicitud de reserva de nombre | denominaciones, solicitante |
| 2 | Reserva de nombre (verificación de escritura y vigencia) | n.º de hoja Z…, vigencia |
| 3 | DNI de socios (+ cónyuges, + partida si hay separación de bienes) | socios, estado civil, régimen |
| 4 | Objeto social (máx. 1 000 palabras, encabezado con el nombre) | texto aprobado por el gerente |
| 5 | Declaración jurada de aporte de dinero | monto en cifras y en letras, socios, firma y huella |
| 6 | Inventario valorado de aporte de bienes | bien, marca, modelo, serie, valor |
| 7 | Declaración de beneficiario final | socios, gerente |
| 8 | Constancia de acto constitutivo | datos de la sociedad |
| 9 | Acto constitutivo / minuta | todo lo anterior, notaría |
| 10–13 | Expediente escaneado, partida, anotación de inscripción, RUC | **archivos adjuntos**, no plantillas |

Requisitos: plantillas **versionadas y editables por el estudio** (no en código), variables con validación (el monto «coincide con las letras»,
conteo de palabras del objeto social, socios completos), salida en **Word y PDF**, historial de qué versión se generó y quién la generó, y
carpeta de adjuntos por expediente con los documentos 10–13. ⚠️ Los textos legales de las plantillas los debe proveer el estudio.

**Seguimiento en SUNARP.** Hoy el asistente consulta a mano el estado del título («SIGUELO») para pasar la etapa a «inscrito», «observado»,
«liquidado» o «reingresado». El diseño debe contemplar: (1) guardar el **n.º de título y la fecha de presentación** (ya existen), (2) un
**recordatorio y registro de cada consulta** (quién, cuándo, resultado) y (3) **si técnicamente es posible, automatizar la consulta**. ⚠️ Esto último
no está comprobado: SIGUELO es un portal público y puede tener restricciones (captcha, sesiones, términos de uso). Debe resolverse con un
**estudio de factibilidad** antes de prometerlo. Si no es automatizable, el módulo igualmente ordena las consultas manuales y
sus resultados. (El ERP ya resuelve un problema parecido con SUNAFIL: leer desde la PC del usuario con el auxiliar de Windows.)

### 9.7 Clientes y relación con el resto del ERP (requisito del 2026-12-29)

El módulo es de **Administración**, pero **la misma persona o empresa puede haber hecho una constitución, luego una modificación u otro trámite, y además ser (o llegar a ser) cliente de contabilidad**. Por eso el expediente **no es una isla**: se enlaza con las empresas y contactos que el ERP ya tiene.

**Lo que ya existe en el ERP y se reutiliza** (no se inventa un segundo catálogo de clientes):
- `Company` (RUC obligatorio, `client_type` = `estudio` | `externo`) y `Contact` (pertenece a una empresa).
- El ciclo de vida actual: **externo** (registro rápido en caja, `CreateExternal`) → **estudio** (`ConvertToStudio`, al firmar contabilidad).
- Buscador de empresa (`CompanySearchInput`), listado de externos y los permisos `companies.external.view` / `companies.convert_to_studio`.

**Problema:** al abrir un expediente de constitución **todavía no hay RUC** (se obtiene al final), y `Company` exige RUC. Por eso el solicitante no puede ser una `Company` al inicio.

**Propuesta (D28):**
| Pieza | Qué es | Detalle |
|---|---|---|
| **Solicitante** | Persona que pide el servicio | Registro propio y reutilizable: nombre, DNI, celular, correo. Un mismo solicitante puede tener varios expedientes (constitución, modificación, otros) y se ven juntos. Se busca por DNI/nombre al abrir un expediente para no duplicarlo. |
| **Expediente** | Constitución, modificación u otro trámite | Campo `kind` = `constitucion` \| `modificacion` \| `otro`. `company_id` **opcional**: vacío en constituciones nuevas hasta tener RUC; **obligatorio** en modificaciones y otros trámites (la empresa ya existe: sea cliente de estudio o externo). |
| **Socios / partícipes** | Personas de la sociedad | DNI, estado civil, % de capital, aporte (dinero/bienes), cargo. Sirven para llenar las plantillas (D22) y no se repiten por expediente si ya se registraron antes. |
| **Alta de empresa** | Al obtener el RUC | Se crea la `Company` como **externo** reutilizando `CreateExternal` y se enlaza al expediente. Si ya existía con ese RUC, se enlaza sin duplicar. |
| **Paso a contabilidad** | Contrato firmado (Plan Socio o conversión posterior) | Se usa el `ConvertToStudio` existente. Cierra el embudo «contrato PENDIENTE» del Excel y alimenta «CARGADO A CUENTA CONTABILIDAD» (D9). |
| **Historial del cliente** | Vista de consulta | Todos los expedientes del solicitante/empresa, con su estado y sus comprobantes; opcional: pestaña «Trámites de Administración» en la ficha de la empresa (solo con el permiso del área, sin mezclar permisos de Contabilidad). |

**En la grilla:** cada fila muestra la **empresa enlazada** (o «—» si aún no tiene RUC) y una insignia **«N más»** con los otros trámites del mismo cliente; desde ahí se abre su historial.

**Reglas de separación de áreas:** quien tiene solo Administración ve los trámites; no ve la contabilidad de la empresa (declaraciones, honorarios mensuales, claves SOL). Quien tiene Contabilidad no ve los cobros y márgenes de Administración salvo que tenga ese permiso (D20).

**Por decidir con el estudio:** (1) si el solicitante debe poder convertirse en contacto de la empresa cuando se cree; (2) si un cliente de contabilidad existente que pide una modificación debe aparecer también en el módulo de contabilidad (propuesta: solo un aviso en la ficha, sin duplicar datos).

---

## 10. Librería de grilla tipo Excel

### 10.1 Qué se necesita (de lo que hace el Excel hoy)

Imprescindible: celdas editables en línea, **listas desplegables** por celda, columnas **congeladas**, **colores por regla**,
**copiar/pegar desde Excel** (bloques), filtros y orden, selección de rango y arrastrar para rellenar, navegación con
teclado, ~300–1 000 filas por plan con miles de celdas, **React 18 + Tailwind 3**, licencia utilizable en un sistema
comercial sin pagar por usuario final. Deseable: validación de celdas, ocultar/mover columnas, vistas guardadas, exportar
a Excel con estilos.

### 10.2 Dos familias (la decisión importante)

| Familia | Qué guarda | Ejemplos | Encaja con este módulo |
|---|---|---|---|
| **Grilla de datos con estilo Excel** | **filas de una base de datos**; cada celda → un campo | RevoGrid, AG Grid, Handsontable, react-datasheet-grid, Glide | **Sí**: los expedientes son registros con permisos, auditoría y reportes |
| **Hoja de cálculo completa** | un **libro** (JSON con celdas, estilos, fórmulas) | Univer, Fortune-sheet, Jspreadsheet | No como pieza principal: fórmulas libres, pero datos no consultables por SQL, sin reglas por columna, difícil paginar y auditar |

Razones concretas para no usar una hoja de cálculo completa como almacén: (a) el ERP exige **listas con paginación del lado del
servidor**; un libro se carga entero. (b) Los **permisos por columna** (cobros/egresos) y la **auditoría de cambios** viven en el
servidor. (c) Los reportes (productividad, resultados) son consultas SQL, no fórmulas. (d) Las fórmulas del Excel de hoy son casi
todas reglas de negocio, que pasan al backend. Una hoja de cálculo sí sería útil como **herramienta adicional** (p. ej. un
cotizador libre), no como el módulo.

### 10.3 Candidatos (versiones y licencias verificadas en npm el 2026-12-29)

| Librería | Versión | Licencia | React | Fortalezas | Riesgos / límites |
|---|---|---|---|---|---|
| **RevoGrid** (`@revolist/revogrid` + `@revolist/react-datagrid`) | 4.35.0 | **MIT** (hay edición Pro de pago) | wrapper para React | virtualización, copiar/pegar con Excel, selección de rango y autorrelleno, filtros y orden, columnas fijas, agrupación de columnas, editores a medida | Excel con estilos, validación avanzada y otros plugins son **Pro** (de pago); núcleo web-component (≈ 8 MB sin empaquetar); hay que probar la integración con Tailwind y el idioma |
| **AG Grid** (`ag-grid-community` / `ag-grid-react`) | 37.0.0 | MIT (Community) / comercial (Enterprise) | 17–19 | el más maduro y documentado | **selección de rango, portapapeles estilo Excel y exportación a Excel son Enterprise (de pago)**; Community no alcanza para «sentirse como Excel» |
| **Handsontable** (`handsontable` + `@handsontable/react-wrapper`) | 19.0.0 | **licencia propia**: gratis solo para uso *no comercial* con solicitud; **uso comercial = pago** (la 19.0 exige clave) | ≥ 18 | el más parecido a Excel | licencia comercial por desarrollador/quote; paquete muy pesado (≈ 66 MB sin empaquetar) |
| **react-datasheet-grid** | 4.11.6 | **MIT** | 15–19 | muy liviano (≈ 0,3 MB), pegar desde Excel/Sheets, teclado, simple de integrar | es sobre todo una grilla de **edición**; filtros, orden, rango avanzado y congelado hay que construirlos |
| **Glide Data Grid** | 6.0.3 | **MIT** | 16–**18** | canvas, muy rápido (millones de filas) | máximo React 18 (bloquea subir a 19); editores en superposición; el portapapeles no está verificado |
| **Univer** (`@univerjs/presets`) | 1.7.0 | **Apache-2.0** (núcleo) + plugins comerciales | independiente (propia UI) | hoja de cálculo real: 500+ fórmulas, validación de datos, formato condicional, filtros | modelo de libro (ver 10.2); funciones avanzadas (tablas dinámicas, gráficos, servidor) son de pago; bundle grande |
| **Fortune-sheet** | 1.0.4 | MIT | ≥ 18.2 | hoja de cálculo ligera | ≈ 8 MB; **última publicación nov-2025**; mismo problema de modelo que Univer |
| **Jspreadsheet CE** | 5.0.4 | MIT (el campo de licencia de npm está vacío; el sitio dice MIT) | wrapper | simple, parecido a Excel | última publicación ago-2025; la edición de pago gana lo importante |
| **TanStack Table + Virtual** | 9.3.8 / 3.15.5 | MIT | ≥ 18 | máximo control, ya conocido en el ecosistema | **sin edición de celdas ni rango**: habría que construir todo |
| `react-data-grid` (Adazzle) | 7.0.0-beta.64 | MIT | **solo React 19** | buena grilla de edición | requiere React 19 y el frontend usa 18 → **descartada** |

Las capacidades de RevoGrid se leyeron de su README en npm (el propio proveedor); la licencia/precio de AG Grid y Handsontable
de sus páginas oficiales. **Ningún precio está confirmado** en este documento: se debe consultar con cada proveedor antes de decidir.

### 10.4 Recomendación

1. **Primera opción: RevoGrid (núcleo MIT).** Es la única de las gratuitas que declara a la vez rango, autorrelleno, pegado
   desde Excel, filtros, orden y columnas fijas, sin cobrar. Lo que falta (validación fina, listas, colores) se hace con
   *column types* y plantillas de celda propias; la exportación a Excel con estilos la hacemos nosotros con `exceljs`, que
   **ya está en el proyecto**.
2. **Segunda opción: react-datasheet-grid.** Si el spike muestra que RevoGrid choca con el diseño (Tailwind, teclado,
   rendimiento), esta es sencilla y confiable para edición; se construirían filtros y orden en el servidor, que de todos modos
   exige la regla de paginación.
3. **Tercera opción, de pago: AG Grid Enterprise** (o Handsontable con licencia comercial) si el estudio prefiere pagar por
   madurez y soporte. Se decide con precios reales en la mano.
4. **No usar** Univer/Fortune como módulo principal. Univer queda como candidato para un **cotizador/calculadora libre**
   dentro del módulo, más adelante.

### 10.5 Cómo respetar la regla «toda lista paginada del lado del servidor»

La grilla no carga los 1 090 expedientes: pide **una página** (50–100 filas) con los filtros y el orden aplicados en el
servidor y la muestra con el componente `Pagination` del sistema. Cada celda editada se guarda con **`PATCH` de un campo**
(optimista, con reversión si falla y con `row_version` para detectar que otro usuario la modificó). Pegar un bloque desde
Excel envía **un lote** de cambios con validación fila por fila. Así se conserva la sensación de Excel sin perder las
garantías de una base de datos. Los avisos de resultado van por `notify.*` y los estados de carga por `<Alert>`, como en el
resto del ERP.

### 10.6 Resultado del spike (fase 0, 2026-12-29)

Prueba hecha con datos inventados (100 filas × 25 columnas, 50 por página) en una pantalla solo de desarrollo (`administracion/constitucion-empresas/spike-grilla`, no entra al build de producción), en el navegador local.

| Criterio D24 | RevoGrid 4.35 | react-datasheet-grid 4.11 |
|---|---|---|
| (a) 100×20 fluido | ✅ Fluido; render de la pestaña ≈ 55 ms | ✅ Fluido; ≈ 175 ms |
| (b) Lista desplegable por celda | ✅ Con editor propio en React (el valor se guarda al elegir) | ✅ Componente propio en la celda |
| (c) Pegar bloque con validación | ✅ Evento `beforerangeedit`: bloque válido aceptado (3 filas), bloque con «abc» **rechazado completo** | ⚠️ Pegado por columna (`pasteValue`); no se probó el bloque entero |
| (d) Columnas congeladas | ✅ N.º y razón social quedan fijas al desplazar a la derecha | ❌ **No tiene columnas fijas a la izquierda** (solo una a la derecha): al desplazar, N.º y razón social desaparecen |
| (e) Color por regla | ✅ `cellProperties` (verde/ámbar/azul/gris/rojo) | ✅ `cellClassName` |
| (f) Teclado | ✅ Flechas, Enter para editar, Esc, Supr | ✅ similar |
| (g) Tailwind / paleta | ✅ Tema compacto + variables CSS; las celdas heredan la tipografía | ✅ pero pide su propio CSS |
| (h) Español | ✅ Todo el texto lo ponemos nosotros | ✅ idem |
| Extras | Ordenar por columna, filtros, selección por rango, rellenar arrastrando, redimensionar | Sin ordenar ni filtros; más simple |

**Conclusión:** RevoGrid cumple los ocho criterios y react-datasheet-grid falla el (d), que el Excel usa de forma clara (columnas N.º/razón social siempre visibles). **Se confirma RevoGrid** (D24). Se detectó que el editor desplegable de RevoGrid se abre como lista nativa: sirve, y puede cambiarse por un buscador propio si se necesita. Pendiente para la fase 1: probar con las 25–30 columnas reales y el guardado por celda contra el servidor.

---

## 11. Preguntas resueltas, preguntas abiertas y riesgos

**Resueltas en la segunda pasada (por evidencia, a confirmar en una frase):** GRUPO CERRADO = cliente abandonó en esa etapa; CAMBIO PLAN = cambio
entre Socio e Independiente (el Socio exige contrato contable de 6 meses); DESISTIO = completó la constitución pero no firmó contrato contable;
«L» aparece solo en una fila de Modificaciones (QORI ELEMENTS, oct-2026) y el responsable se registra solo desde ago-2026; la provincia y la notaría vienen
en los comentarios; los egresos están ocultos en la vista diaria.

**Cerradas por decisión del estudio:** ver sección 0 (hojas antiguas descartadas, sin importar historial, la notaría la cobra el estudio, plantillas y SUNARP en alcance, `C`/`G` son usuarios).

**Abiertas:** ninguna de las anteriores; quedan las confirmaciones ⚠️ de la sección 13 (D5) y los formatos Word que debe entregar el estudio antes de la fase 3.

**Riesgos técnicos:** arrancar sin historial implica definir bien los catálogos desde el primer día (no hay datos para probar contra la realidad); la grilla de edición con buen teclado es lo más delicado de la UX; el modelo de etapas-como-datos
exige una vista de reporte bien diseñada; SUNARP y las notarías no ofrecen API (los estados se digitan; la consulta de SIGUELO requiere estudio de factibilidad); las plantillas legales dependen de que el estudio entregue los textos.

---

## 12. Plan por fases (propuesto)

| Fase | Entrega | Cierra |
|---|---|---|
| **0 — Spike de grilla** (1–2 días) | prototipo con RevoGrid y react-datasheet-grid sobre 200 filas reales: edición, desplegables, pegado desde Excel, congelado, colores, rendimiento, Tailwind | decide la librería con evidencia |
| **1 — Base** | tablas, migraciones, permisos, catálogos (planes/etapas/valores/notarías/provincias), pantalla Expedientes con grilla por plan (lectura + edición, paginada), ficha del expediente, alta de expedientes desde cero | reemplaza las 4 hojas de constitución |
| **2 — Dinero** | cobros, cargos adicionales y egresos como registros, estado de cobro calculado, tarifario + cotizador, devoluciones, comprobantes | reemplaza `ANEXO` y las columnas económicas |
| **3 — Plantillas y SUNARP** | plantillas de documentos con variables (Word/PDF), carpeta de adjuntos, checklist del expediente, registro de consultas SUNARP y estudio de factibilidad de SIGUELO | reemplaza `ESQUEMA` y la carpeta de formatos |
| **4 — Modificaciones y certificados** | trámites con etapas propias, paquetes y certificados enlazados al expediente, alertas de vencimiento | reemplaza `MODIFICACIONES` y `CERTIFICADOS P1` |
| **5 — Control** | tablero de atrasados y productividad, estado de resultados, conversión a cliente del ERP, alertas | reemplaza `RESUMEN PRODUCTIVIDAD`, `E.RESULTADOS` |
| **6 — Corte** | fecha de corte: los expedientes nuevos solo en el sistema; los que estaban en curso, según lo decidido en la pregunta 1 | se deja de usar el Excel |

Como **no hay importación**, no hay corrida en paralelo de datos históricos: hay una **fecha de corte** a partir de la cual todo expediente
nuevo se registra solo en el sistema. El Excel queda como archivo de consulta. Los expedientes que a la fecha de corte siguen en curso
necesitan una regla (se terminan en el Excel, o se cargan a mano en el sistema); es la pregunta 1.

### 12.1 Estado de la fase 1 (2026-12-29, piloto SAC-S, solo en local)

**Hecho:**
- Base de datos: `incorporation_plans`, `incorporation_stage_defs` (etapas como datos; una etapa puede editar un campo del expediente como capital, RUC o fecha de finalización), `incorporation_applicants` (solicitante reutilizable), `notaries`, `incorporation_files` (con `row_version`), `incorporation_file_stages` e `incorporation_audit` (historial de cada cambio). Datos iniciales: los 5 planes con su siguiente correlativo (ZA 4560, ZI 3294, ZS 2498, ZL 6207, MF 5068), **solo SAC-S habilitado** con sus 9 etapas y las 7 notarías conocidas.
- Permisos del área Administración: ver, editar, supervisar (anular/reabrir) y catálogo; roles de sistema **Asistente de constitución** y **Supervisor de constitución**; el Administrador de Administración los tiene todos y la Gerencia de Administración solo ve.
- API `/api/admin/incorporation/...`: planes, responsables, solicitantes, expedientes (listado paginado en el servidor con búsqueda, estado y responsable), alta con correlativo sin huecos, edición por celda con control de versión (409 con la fila vigente), abandono/anulación/reapertura, enlace o alta de la empresa del ERP (D28).
- Pantallas: **Expedientes** (grilla RevoGrid con columnas fijas, listas desplegables, pegado de bloques, semáforo del plazo, paginación del sistema y guardado por celda) y **Ficha** del expediente (datos, etapas, estado, solicitante, empresa del ERP, otros trámites del cliente e historial).
- Reglas aplicadas: responsable obligatorio, RUC válido, fechas no futuras ni de finalización anterior a la de apertura, «Terminado» automático con RUC + fecha de finalización, abandono con motivo, anulado no editable.

**Falta de la fase 1:** habilitar y definir las etapas de los otros planes (AQP, Socio, Lima), pantalla de notarías (el backend ya existe), comprobar con el estudio las listas de valores de SAC-S y probar en el VPS de pruebas.

### 12.2 Estado de la fase 2 — Dinero (2026-12-29, en local; commits ab4d73d y bea0f12)

**Hecho (D5–D8, D10, D11, D20):**
- Tablas `incorporation_payments`, `incorporation_charges`, `incorporation_expenses`, `incorporation_refunds`, `incorporation_price_tiers` y dos campos del expediente (`base_price`, `expenses_confirmed_at`). **Nada se borra: se anula con motivo** (queda tachado en pantalla y en el historial).
- **Estado de cobro calculado** (no se escribe): sin costo · sin cobrar · cobro parcial · cancelado · no cobrable (abandonado o anulado: no es deuda). Total = costo base + cargos adicionales vigentes. El cobro no puede superar el saldo y no se cobra sin costo definido; el costo no puede quedar por debajo de lo cobrado.
- **Tarifario** de los 4 planes de constitución cargado desde la hoja ANEXO (28 tramos por capital; el hueco 800 001–850 000 del Excel queda cubierto) y **cotizador** (tramo, cláusulas/facultades, socios adicionales a S/ 50 desde el cuarto). El alta de expediente sugiere el costo y el adelanto del 50 %.
- **Cargos adicionales** con catálogo y monto sugerido (D7) y **egresos** con costos estándar por plan (SAC-S: reserva 18,70 y certificado 42), quién pagó (estudio o cliente) y **confirmación de egresos obligatoria para terminar** (D10; un egreso nuevo en un expediente en curso pide confirmar de nuevo).
- **Devoluciones** (D8): solo de abandonados; retención sugerida = mayor entre S/ 50 y lo gastado en terceros; la pide quien gestiona y **la aprueba otra persona con permiso de supervisión**; solo entonces resta de lo cobrado.
- **Margen** (cobrado − devuelto − costo del estudio) visible solo con el permiso nuevo `administracion.incorporation.finance` (Supervisor de constitución, Gerencia de Administración y Administrador; no el Asistente).
- Pantallas: panel **Dinero** en la ficha, columnas de costo/cobrado/saldo/cobro/egresos en la grilla, y **Cobranzas** (saldos por cobrar del más antiguo al más reciente, paginada en servidor).

**Falta de la fase 2:** pantalla para editar el tarifario y los servicios sueltos (hoy se edita en la base), enlazar el comprobante con la facturación electrónica del ERP (hoy solo tipo y número, D11), reporte «cobros sin comprobante», cambio de plan con recálculo (D9), cobro «a cuenta de contabilidad» (D12, fase 5), estado de resultados (fase 5) y validar con el estudio D5 y los costos estándar.

### 12.3 Estado de la fase 3 — Plantillas, carpeta y SUNARP (2026-12-29, commit `c7e98bd`, solo en local)

**Hecho (D22–D25):**
- Tablas `incorporation_partners` (socios con estado civil, régimen, cónyuge, % y aporte; el retiro no borra), `incorporation_checklist_items` + `incorporation_file_checks` (los 14 puntos de la hoja ESQUEMA, quién y cuándo), `incorporation_attachments` (carpeta; se retira con motivo, no se borra), `incorporation_templates` + `incorporation_template_versions` (una plantilla por documento y tipo de sociedad, con versiones), `incorporation_generated_docs` y `incorporation_sunarp_queries`; y el campo `corporate_purpose` (objeto social, máx. 1 000 palabras) en el expediente.
- **Plantillas Word (.docx) con marcas `{{variable}}`**: motor propio que une el texto de cada párrafo (una marca partida en varios «runs» se llena igual y conserva el formato), procesa también encabezados y pies, y **repite el párrafo o la fila de tabla una vez por socio** cuando usa `{{socio.*}}`. ~40 marcas (expediente, solicitante, socio, aportes, capital en letras…). Se sube desde **Plantillas** (permiso de catálogo); cada subida es una versión nueva y avisa de las marcas que no existen. Hay un modelo de ejemplo por documento (sin texto legal).
- **Generación con control**: antes de generar se revisan datos faltantes, marcas desconocidas, socios sin documento, porcentajes ≠ 100 %, aportes ≠ capital y objeto social > 1 000 palabras; si hay avisos se muestran y se puede «generar de todos modos» (queda marcado «con avisos»). Cada documento generado queda en el historial con la versión de plantilla usada.
- **Carpeta de archivos** del expediente (PDF, imágenes o Word hasta 15 MB), **checklist** con huella y panel de **socios**. Los archivos se guardan en `STORAGE_PATH/incorporation/…` y **no se publican por `/storage`** (la ruta devuelve 404): solo se bajan por la API con sesión y permiso.
- **SUNARP asistido** (D23): pestaña SUNARP en la ficha (n.º de título, enlace a Síguelo Plus, registro de cada consulta con resultado y nota, y opción de actualizar la etapa «Aprobado RRPP») y pantalla **Títulos SUNARP** (paginada: en curso con título y sin inscribir, los nunca consultados primero, «falta consultar hoy»).
- Permisos: se reutilizan los existentes (ver = ver y bajar; gestionar = socios, checklist, adjuntos, generar y registrar consultas; catálogo = subir plantillas). Sin permisos nuevos.

**Estudio de factibilidad de SIGUELO (solo información pública; verificar con SUNARP):** Síguelo Plus (https://sigueloplus.sunarp.gob.pe/) pide oficina/zona registral, año, n.º de título y un **captcha en cada consulta**; no hay cuenta ni API pública conocida ni términos que hablen de automatizar. Existe el SID (Sistema de Intermediación Digital), pero exige convenio y certificado digital. Conclusión: **solo asistido** (la persona resuelve el captcha y anota el resultado); automatizarlo contra el captcha no se hace. Si el estudio quiere seguimiento automático, el camino es **pedir por escrito a SUNARP** el acceso por convenio / servicio web. Nota: varios datos vienen de fuentes secundarias (gob.pe no respondió al estudio) y la lista de estados de Síguelo no está verificada.

**Falta de la fase 3:** **salida en PDF** (requiere instalar LibreOffice en el servidor; hoy solo Word), los **formatos reales del estudio** (D22: el repositorio no tiene texto legal; hay que subir las plantillas del estudio), habilitar documentos y checklist de los planes AQP/Socio/Lima, adjuntar la ficha RUC/partida al terminar y validar con el estudio.

---

### 12.4 Estado de la fase 4 — Modificaciones y certificados digitales (2026-12-29, solo en local, sin commit)

**Modificaciones (plan MF, ya activo):**
- `incorporation_plans.kind` distingue `constitucion` de `modificacion`. Un expediente de modificación **exige la empresa del ERP** (de ella salen razón social y RUC; el enlace no se puede quitar) y un **trámite** de 14 (los 11 de la hoja MODIFICACIONES + 3 redactados a mano). No usa tipo de sociedad ni capital.
- 12 etapas propias: trámite, requisitos, minuta, documentos firmados, costo de notaría, pago de notaría, n.º de título, aprobado RRPP, n.º de escritura, testimonio (solicitado / en oficina / entregado), libro de actas y fecha de finalización. Con n.º de título y «Aprobado RRPP» también entra a la pestaña y la lista de SUNARP.
- Sin costos estándar (no hay plantilla de egresos); conceptos de cargo nuevos **Derechos notariales** y **Derechos registrales** «(al costo)» — los derechos se cobran aparte (D5). La ficha oculta objeto social, generación de documentos y checklist (siguen socios y carpeta de archivos).
- `SeedIncorporationModifications` es idempotente (no pisa etapas ya editadas).
- Las personas de Administración no tienen el permiso del listado de empresas de Contabilidad, así que el módulo trae su propio buscador `GET /api/admin/incorporation/companies?q=` (RUC o razón social, máx. 20, solo id/RUC/nombre).

**Certificados digitales (solo expedientes SAC-S):**
- Tablas `incorporation_cert_packages` (n.º, compra, vigencia 90 días, total) e `incorporation_certificates` (paquete, expediente, socio, n.º de pedido, solicitud, validación pendiente/ok/no realizado, descargado, adicional, anulación con motivo).
- Reglas: cupo = total − no anulados (anular libera el cupo); la solicitud debe caer dentro de la vigencia del paquete; pedido único entre no anulados; validado exige fecha (≥ solicitud, no futura); «descargado» solo si está validado; **un certificado validado vence a los 15 días** (por vencer ≤ 5) y un paquete avisa a ≤ 15 días con cupo libre.
- Pantalla **Certificados** (paginada; tarjetas de alerta que filtran, paquetes y certificados, nuevo paquete / agregar / editar / anular) y panel «Certificados digitales» en la pestaña Socios y documentos de la SAC-S (cuántos socios faltan por certificado). Permisos reutilizados (ver / gestionar / catálogo).
- «Adicional» solo marca el certificado; el cobro de S/ 50 se registra a mano como cargo (no se automatiza).

**Falta de la fase 4:** vencimiento de certificados en la campana/panel general (hoy solo en su pantalla), cargo automático del certificado adicional, validar con el estudio la lista de trámites y las etapas de MF.

---

### 12.5 Estado de la fase 5 — Control (2026-12-30, en local, sin commit)

**Esperas del cliente (D15):** botón «Esperando al cliente» en la ficha (motivo del catálogo — falta DNI, objeto social, formulario, bienes, pago, otro con detalle — más nota). Mientras dura la espera el expediente no cuenta contra el estudio ni se marca atrasado; «Reanudar» cierra la espera. Un expediente solo puede tener una espera abierta, solo se pausan los «en curso», y todo queda en el historial («Espera del cliente» / «Fin de la espera») y en la tarjeta «Esperas del cliente». Tabla `incorporation_pauses`.

**Plazos y avisos configurables (D16):** tabla `incorporation_settings` (plazo total 30 d, aviso por inactividad 7 d, alerta 14 d, preguntar «¿abandonar?» a los 60 d). Se editan desde Control con el permiso de catálogo; se valida 1–365, aviso < alerta y abandonar > plazo. Cada expediente trae `control` (días del estudio sin esperas, días corridos, atrasado, inactivo, ¿abandonar?); la grilla y la ficha lo muestran como semáforo y etiquetas.

**Pantalla Control (`/administracion/constitucion-control`, permiso de ver):** tarjetas que filtran la lista (en curso, atrasados, sin movimiento, ¿abandonar?, esperando al cliente, por pasar a cliente, RUC sin empresa creada y —solo con permiso de finanzas— cobrado en el mes), en curso por plan, alerta de certificados, lista paginada del lado del servidor, **productividad por persona y mes** (permiso de supervisar: abiertos, terminados, abandonados, con devolución, promedio del estudio y corrido, % en plazo; los expedientes con devolución no entran a los promedios) y **estado de resultados** (permiso de finanzas: por mes de apertura y plan, cobrado menos devoluciones contra egresos que paga el estudio, utilidad, margen, aviso de egresos sin confirmar; máx. 24 meses).

**Conversión a cliente del estudio (D14, parte):** listas «Por pasar a cliente del estudio» (terminado con empresa externa) y «RUC sin empresa creada»; el enlace lleva a la pantalla de Contabilidad (`/companies/external?q=RUC`) porque crear el cliente exige todos sus datos; solo se muestra con el permiso de convertir.

**Falta de la fase 5 (decisiones para validar con el estudio):**
- **D12 «cargar a cuenta de contabilidad»** NO se implementó: crear un cargo en la empresa del ERP desde Administración exige decidir periodo contable, concepto y quién lo puede ver (hoy Administración no ve el módulo de cobranzas de Contabilidad). Mientras tanto se registra como cargo del expediente y se cobra desde Contabilidad.
- «En curso por etapa» (hoy solo por plan), resultado comercial del Plan Socio (D14, plan aún inactivo), vencimiento de certificados en la campana general y cargo automático del certificado adicional.

### 12.6 Estado de la fase 6 — Corte (2026-12-30, en local, sin commit)

**Planes habilitados:** `SeedIncorporationPlans` (idempotente, al arrancar) activa **Plan Socio (ZS), Independiente Arequipa (ZI) e Independiente Lima (ZL)** con el recorrido de su hoja (sección 3.1): ZS 17 etapas (incluye contrato contable FIRMÓ / PENDIENTE / CAMBIO PLAN / DESISTIÓ), ZI 17 (con testimonio en vez de contrato) y ZL 14 (ficha de solicitud, docs enviados a notaría, kárdex, firma del acto). `titulo` y `aprobado_rrpp` conservan su clave porque las usa el seguimiento SUNARP; «Fecha documentos listos» y «Pago notaría (fecha)» son etapas de fecha. Si un plan ya tiene etapas no se toca. Los correlativos ya estaban sembrados desde la fase 1 (ZS 2498, ZI 3294, ZL 6207, ZA 4560, MF 5068).

**Carga inicial (D2)** — pantalla `/administracion/constitucion-carga` (permiso de catálogo; `GET /incorporation/import/columns`, `POST /incorporation/import`): se elige plan y responsable, se **pegan las filas copiadas del Excel** (celdas con tab; columnas fijas N.º, razón social, fecha de apertura, ciudad, solicitante, costo total, adelanto cobrado, método, seguidas de las etapas del plan en su orden; el botón «Copiar encabezados» da ese orden para acomodar el Excel) y **Revisar** valida todo sin crear nada (fechas dd/mm/aaaa o aaaa-mm-dd, valores de lista, RUC, capital, número repetido o ya usado, adelanto con costo y método). Si **todas** las filas están bien se habilita «Cargar N expedientes» (máx. 300 por vez); si alguna falla no se crea ninguna. Cada fila entra **en curso** con el N.º del Excel (el correlativo del plan solo avanza si el número cargado lo supera), el adelanto queda como cobro con fecha de apertura y el historial dice «Carga inicial». Sin solicitante se usa «Por completar (carga inicial)». La fecha de finalización debe ir vacía: solo se cargan expedientes en curso.

**Procedimiento del día del corte (D1/D2):** 1) con el correlativo de cada plan en el siguiente número del Excel (ya está); 2) por cada hoja del Excel, filtrar «en curso», acomodar columnas en el orden de la pantalla, copiar las filas y cargarlas; 3) revisar la grilla de cada plan y completar solicitante/notaría; 4) congelar el Excel como archivo (solo lectura); 5) desde ese día todo expediente nuevo nace en el sistema.

**Falta:** validar con el estudio las etapas de ZS/ZI/ZL y el cuadro de columnas; completar el checklist y las plantillas por plan (D22); y todo lo pendiente de fases anteriores (tarifario administrable, enlace de comprobantes, cambio de plan D9, salida PDF, D12). La carga inicial no importa históricos (D1): los 888 terminados y 52 abandonados quedan en el Excel.

---

### 12.7 Estado de los pendientes de cierre (2026-12-30, en local, sin commit)

Lo que faltaba tras las fases 5 y 6, hecho para que el estudio valide el módulo completo:

- **D12 — cobro «A cuenta de contabilidad».** Es un método de cobro más: no entra dinero a Administración, sino que crea una deuda manual (nota de venta) en la empresa del cliente, en Contabilidad. Solo para empresas ya clientes del estudio (`client_type = estudio`). Anular el cobro anula la deuda solo si Contabilidad aún no la cobró; si ya tiene pagos, se avisa y no se anula. Estos importes no entran en devoluciones. En el panel de Dinero se ve el enlace al estado de cuenta y si la deuda está pendiente, cobrada o anulada.
- **Certificado adicional.** Marcar «adicional» en un certificado carga solo S/ 50 al cliente (monto editable en Tarifario); desmarcarlo o anular el certificado anula el cargo.
- **Cambio de plan (D9).** Botón en la ficha (solo constitución en curso): pasa al siguiente número del plan nuevo, conserva historial y etapas que coincidan, y sube el costo por la diferencia de tarifario (nunca lo baja solo).
- **Tarifario editable.** Pantalla «Tarifario»: tramos de capital por plan (precio y precio con cláusulas), servicios sueltos y costos estándar por plan. Se guardan en `incorporation_price_tiers` y `incorporation_catalog_prices`; lo editado se ve en cotizaciones y cargos nuevos, no cambia lo ya registrado.
- **Comprobantes (D11).** Cada cobro lleva tipo y número; si es boleta o factura y el número coincide con un comprobante que el ERP emitió para Administración, queda enlazado (✓ en el panel). Pantalla «Comprobantes» con dos listas paginadas: cobros sin comprobante y boletas/facturas que no están entre las emitidas por el ERP; desde ahí se completan o corrigen.
- **Control.** «En curso por etapa» (con un plan elegido: cada expediente cuenta en la primera etapa de estado aún no OK) y «Resultado comercial» del Plan Socio (terminados según `contrato_contable`: firmó, pendiente, desistió, cambio de plan). Los certificados por vencer/vencidos y los paquetes por vencer aparecen también en la campana general (con permiso de ver constitución).
- **PDF de documentos generados.** Botón «PDF» en la lista de generados, **solo si el servidor tiene LibreOffice** (`soffice`). En local y en el servidor de pruebas no se ofrece. El contenedor de producción (imagen `golang`) no lo trae: instalarlo agranda bastante la imagen y el despliegue; queda como decisión aparte.

**No hecho (decisiones/insumos del estudio):** plantillas Word reales por plan (D22) y checklist distinto por plan (hoy el checklist es global).

## 13. Decisiones aprobadas (D1–D27)

Cada decisión sale de la evidencia del análisis; la última columna dice qué dato la respalda. **Aprobadas por el usuario el 2026-12-29** (las 27, tal como están escritas). Los puntos marcados ⚠️ (en especial D5: el precio de constitución ya incluye notaría y registros) se validan con el estudio al construir la fase 2.

### 13.1 Arranque y datos

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D1 | **Fecha de corte** = primer día hábil de un mes, cuando las fases 1 y 2 estén listas. Desde esa fecha todo expediente nuevo nace solo en el sistema. | Sin importación no hay migración: basta un corte limpio. |
| D2 | **Los expedientes en curso se cargan a mano en el sistema el día del corte** (≈ 80–100 filas, pegándolas en la grilla); el Excel queda congelado como archivo. No se terminan en el Excel. | Dos sistemas a la vez duplican trabajo y parten los reportes; el volumen es pequeño y la grilla acepta pegar bloques. De los 79 en curso, 19 llevan > 60 días: se deciden uno por uno (abandonar o cargar). |
| D3 | **Numeración**: cada plan continúa su correlativo: ZS **2498**, ZI **3294**, ZL **6207**, ZA **4560**, MF **5068** (configurable). | Son los últimos números del Excel (2497, 3293, 6206, 4559, 5067); los códigos ya circulan en certificados, comentarios y con clientes («ZA-4216»). |
| D4 | El **responsable es un usuario del ERP, obligatorio al crear**; no hay letras sueltas. | `ASIT.` solo se llena desde ago-2026; la productividad no es medible sin él. |

### 13.2 Modelo de negocio y dinero

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D5 | **Precio = honorarios del estudio + derechos de terceros.** En **constitución** el precio del tarifario **ya incluye** notaría y registros (el estudio los paga y los absorbe); en **modificaciones** los derechos se **cobran aparte, al costo**. | Constitución: egresos de S/ 65–250 contra costos totales de S/ 250–600 dan márgenes de 43–68 %, coherentes con el 52 % de `E.RESULTADOS`. Modificaciones: comentarios como «170 DN + 32 DR + 50 redacción de acta». ⚠️ El estudio debe confirmarlo. |
| D6 | **Cobro en dos tiempos**: adelanto (50 % por defecto) al iniciar y saldo al firmar; cada pago es un registro con fecha, método, usuario y comprobante. | Encabezados «Al inicio del proceso» / «Cancelar al firmar documentos»; el adelanto es exactamente 50 % en 54–61 % de los casos. |
| D7 | **Cargos adicionales** como líneas con catálogo y monto sugerido: subgerente 50, socio adicional 50, nueva reserva 30, nueva documentación 20–50, link de validación 25, validación de cónyuge 50, minuta modificada 50, separación de patrimonios 10. | Aparecen en ≈ 100 comentarios; hoy se suman a mano al costo total. |
| D8 | **Abandono**: el sistema calcula una **retención sugerida = mayor entre S/ 50 y lo ya gastado en terceros** (reserva, notaría, certificado); el resto se devuelve. **Un supervisor aprueba** la devolución. Casos especiales (error del estudio) → devolución total con motivo. | Caso real: devolución de S/ 200 y retención de S/ 50 «por reserva y avances administrativos»; extorno de S/ 300; hoy 47 abandonados conservan adelanto sin regla escrita. |
| D9 | **Cambio de plan** = evento con fecha; el precio se **recalcula con el tarifario**: Socio→Independiente cobra la **diferencia entre columnas «SID SUNARP»** del tramo de capital (ej. capital ≤ 5 000: 450 − 250 = **S/ 200**); Independiente→Socio solo baja el precio si **firma el contrato contable**. Un supervisor puede ajustar con motivo. | Tarifario del `ANEXO`; Plan Socio exige contrato contable de 6 meses; 43 «CAMBIO PLAN» y 18 comentarios de cambio. |
| D10 | **Egresos con costo estándar sugerido y obligatorios para cerrar**: el sistema precarga reserva (15 / 26,40 / 18,70), derechos notariales (65 en Arequipa; 200–500 Lima), testimonio 50, certificado 42; el usuario confirma o corrige; **no se puede marcar «terminado» sin egresos confirmados** (0 permitido si es el caso). | Hoy solo ≈ 10 % tiene egreso; sin esto el margen nunca se calcula. |
| D11 | **Comprobantes**: cada cobro lleva tipo y número (nota de venta, ticket, boleta o factura) enlazados a la **facturación electrónica del ERP**; reporte «cobros sin comprobante». Factura con IGV 18 % cuando el cliente la pide. | Comentarios «FACTURA 18 %», «no se emitió NV», «TK 2515». La facturación del ERP ya pasó pruebas en beta. |
| D12 | **«Cargar a cuenta de contabilidad»** es una forma de cobro: genera un cargo pendiente en la empresa del ERP (solo si el cliente ya existe en el ERP, caso típico de modificaciones). Se diseña en la fase 5, tras revisar cómo registra hoy el ERP los cobros contables. | Comentarios «CARGADO A CUENTA CONTABILIDAD», «PENDIENTE RH». |

### 13.3 Proceso y estados

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D13 | **Estado global del expediente** (calculado y explícito): *En curso* · *Terminado* · *Abandonado* (con etapa y motivo) · *Anulado*. «GRUPO CERRADO», «CERRAR GRUPO» desaparecen de las etapas. | 888 terminados / 79 en curso / 52 abandonados. |
| D14 | **Resultado comercial** (solo Plan Socio): *Firmó contrato* · *Pendiente (con fecha comprometida)* · *No firmó – rechazó* · *No firmó – sin respuesta*. Se retiran los nombres «DESISTIO» y «MENSAJE FINAL». Al firmar y registrar el RUC, el sistema **ofrece crear la empresa en el ERP** (con asistente y plan). | 139 firmaron, 26 pendientes, 15 desistieron, 3 sin respuesta. |
| D15 | **Pausas por cliente**: botón «esperando al cliente» con motivo (falta DNI, objeto social, formulario, bienes, pago). El **plazo del estudio descuenta esas pausas**; se muestran ambos plazos. | Comentarios «retraso por cliente», «pendiente DNI/objeto social» (≈ 100). |
| D16 | **Umbrales de alerta configurables** (valores iniciales): documentos listos **≤ 4 días** (límite 5, como hoy); plazo total **≤ 30 días** (verde) / > 30 (rojo); **trámite dormido** = sin movimiento 7 días (amarillo) y 14 días (rojo); a los **60 días** el sistema pide «¿abandonar?»; certificado vence a **15 días** de validado. | Reglas actuales del Excel + hay 19 expedientes en curso con > 60 días sin decisión. |
| D17 | **Productividad** por usuario y mes: asignados, terminados, abandonados (se muestran aparte), tiempo promedio **neto** (sin pausas del cliente) y bruto; los abandonados con devolución **no cuentan** en el promedio ni en la meta (automatiza el `-1`). | Fórmula `P7+R7-1` y comentarios «empresa descontada: devolución». |
| D18 | **Catálogos cerrados** para provincia, notaría, métodos de pago (Yape, Transferencia, Efectivo), estados de etapa por plan y motivos (abandono, pausa, devolución); un administrador de catálogos puede añadir valores, nadie escribe texto libre en esas celdas. | «TRANSF.»/«TRANSFERENCIA», provincia escrita de 5 formas, estados inventados. |
| D19 | **Citas de firma y entregas** con fecha y hora (agenda por usuario) y registro de **entrega de documentos** (qué, a quién, cuándo). | ≈ 22 citas y ≈ 12 entregas hoy en comentarios. |

### 13.4 Personas, permisos y edición

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D20 | **Tres roles** del área Administración: **Asistente de constitución** (ve y edita sus expedientes, registra cobros del expediente y egresos estándar; no ve márgenes ni resultados), **Supervisor de constitución** (ve todo, reasigna, aprueba devoluciones y cambios de plan, ve productividad, cierra el mes), **Finanzas/Gerencia** (ve cobros, egresos, márgenes y resultados; edita tarifario y catálogos). Permisos del 9.5, repartidos por rol. | Hoy cualquiera ve todo, incluidos los costos que están ocultos en las hojas. |
| D21 | **Edición simultánea con versión por fila**: si dos usuarios tocan la misma fila, el segundo ve «esta fila cambió; ver cambios» y no se pisa; la grilla refresca cada pocos segundos; toda edición queda en auditoría. | Hoy es Google Sheets compartido sin trazabilidad. |

### 13.5 Plantillas, SUNARP y tecnología

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D22 | **Plantillas en Word (.docx) con variables**, versionadas y editables por el estudio; el sistema las llena y entrega .docx (y PDF cuando haga falta). Una versión por tipo de sociedad (E.I.R.L., S.A.C., S.R.L., S.A.C.S.) para los 9 documentos del `ESQUEMA`. Los adjuntos 10–13 (expediente escaneado, partida, anotación, RUC) van como archivos. El estudio entrega los formatos actuales **antes de la fase 3**. | `ESQUEMA` y su «carpeta de formatos»; los notarios trabajan con Word. |
| D23 | **SUNARP en tres niveles**: **(1)** fase 3, seguimiento asistido: recordatorio diario mientras el título esté presentado, registro de cada consulta (quién, cuándo, resultado) y estados *presentado / observado / liquidado / reingresado / inscrito*; **(2)** estudio de factibilidad de leer SIGUELO desde la PC del usuario con el auxiliar de Windows (como se hizo con SUNAFIL), **solo si lo permiten sus condiciones de uso**; **(3)** no se promete automatización completa. | Comentarios «realizar consulta SIGUELO»; el ERP ya resolvió algo similar con SUNAFIL. |
| D24 | **Grilla**: arquitectura de «grilla sobre registros» con paginación en el servidor (50–100 filas), guardado por celda y pegado de bloques. Librería **RevoGrid (MIT)** como candidata, con **spike de 1–2 días antes de confirmar**. Criterios de aprobación del spike: (a) 100 filas × 20 columnas fluidas, (b) listas desplegables por celda, (c) pegar un bloque desde Excel con validación, (d) 4 columnas congeladas, (e) color por regla (semáforo), (f) teclado (Enter, Tab, flechas, F2), (g) integración con Tailwind y la paleta del ERP, (h) texto en español. Si falla (c) o (f): **react-datasheet-grid**; si el estudio prefiere pagar: AG Grid Enterprise. | Sección 10. |
| D25 | **Pagos a terceros** (notaría, SID SUNARP, certificado) se registran como **egreso del expediente con quién lo pagó** (estudio o cliente directo); el cliente directo es la excepción y no cuenta como costo del estudio. | Decisión 3 del estudio. |
| D28 | **Clientes enlazados al ERP**: el expediente (constitución, modificación u otro trámite) se vincula a un **solicitante reutilizable** y, al obtener el RUC, a una `Company` (externo, vía `CreateExternal`); el paso a contabilidad usa `ConvertToStudio`. Modificaciones y otros trámites exigen empresa existente. Detalle en 9.7. | Requisito del usuario (2026-12-29): los mismos clientes pueden tener varios trámites y ser clientes de contabilidad. |

### 13.6 Orden de trabajo

| # | Decisión propuesta | Evidencia / motivo |
|---|---|---|
| D26 | **Piloto: SAC-S (`ZA`)**, luego **Independiente AQP (`ZI`)**, **Socio (`ZS`)**, **Independiente Lima (`ZL`)** y por último **Modificaciones (`MF`)**. | SAC-S: menos etapas, plazo medio 17 días, 260 casos, el de menor ticket (menor riesgo). AQP: más volumen (294) y base de la lógica de notaría. Socio: añade el embudo de contrato contable. Lima: depende de notarías distintas. Modificaciones: modelo distinto (trámite en vez de constitución). |
| D27 | **Fases** como en la sección 12, con la fase 0 (spike) primero. Cada fase se prueba en el VPS de pruebas antes de producción; los permisos nuevos nacen en el área Administración. | Reglas de despliegue del proyecto. |

---

## 14. Apéndice — columnas del Excel y su destino

| Columna del Excel | Hojas | Destino propuesto |
|---|---|---|
| `ASIT.` | todas | `incorporation_files.assistant_user_id` (obligatorio) |
| `COD` + `N°` | todas | plan + correlativo (`incorporation_files.number`) |
| `RAZÓN SOCIAL`, `CIUDAD` (SAC-S) | todas | `business_name`, `city` |
| `FECHA DE APERTURA` | todas | `opened_at` |
| `N° SOLICITUD`, `TÍTULO RESERVA DE NOMBRE` | Socio, AQP, Lima | campos del expediente |
| `RESERVA DE NOMBRE`, `OBJETO SOCIAL`, `DOCUMENTOS DECLARACIONES`, `FIRMA`, `ACTO CONSTITUTIVO`, `PAGO NOTARIA`, `EXPEDIENTE NOTARIA`, `INSCRITO SUNARP`, `CONTRATO CONTABLE`, `TESTIMONIO`, `FICHA`, `DOC ENVIADOS NOTARIA`, `FIRMA AC`, `APROBADO RRPP`, `GENERAR LINKS`, `VALIDACIÓN IDENTIDAD`, `CERT. DIGITAL`, `FIRMA DIGITAL`, `PAGO SUNARP`, `REQUISITOS`, `MINUTA`, `DOC. FIRMADOS`, `ENTREGA TESTIMONIO`, `REGRESO LIBRO ACTAS` | según plan | `incorporation_file_stages` (una etapa por columna, definida en `stage_defs`) |
| `FECHA DOC LISTO`, `DÍAS` | Socio, AQP | fecha de la etapa «Documentos» + plazo calculado |
| `FECHA DE PAGO` / `FECHA PAGO NOTARIA` | Socio, AQP | fecha de la etapa «Pago notaría» |
| `FECHA DE PRESENTACIÓN SUNARP`, `NÚMERO DE TÍTULO` | todas | etapa «Presentación SUNARP» (fecha + número) |
| `N° KARDEX`, `N° ESCRITURA` | Lima, Modificaciones | número de la etapa correspondiente |
| `RUC` | todas | `incorporation_files.ruc` (único, aviso si se repite) |
| `FECHA FINALIZACIÓN` | todas | `finished_at`; **`PLAZO`/`DÍAS TRANSCURRIDOS` se calculan** |
| `MONTO DE CAPITAL` | todas | `capital` (decimal) → sugiere tramo de tarifa |
| `TRÁMITE` | Modificaciones | `incorporation_modifications.procedure_id` |
| `COSTO NOTARIA` | Modificaciones | gasto «notaría» |
| `ADELANTO`, `MÉTODO 1`, `SALDO`, `MÉTODO 2`, `ADELANTO 1/2` | todas | `incorporation_payments` (uno por pago) |
| `COSTO TOTAL` | todas | `incorporation_files.total_price` |
| `ESTADO` (CANCELADO/PENDIENTE) | todas | **calculado**: saldo = costo − Σ cobros |
| `OTROS INGRESOS` | Socio, AQP, Lima, SAC-S | cobro con tipo «otro» |
| `RESERVA NOMBRE`, `DERECHOS NOTARIALES`, `DERECHOS REGISTRALES`, `TESTIMONIO` (egreso), `CERTIFICADOS`, `ABOGADA`, `OTROS EGRESOS` | según plan | `incorporation_expenses` (concepto del catálogo) |
| `TOTAL EGRESOS` | todas | **calculado** |

---

*Elaborado el 2026-12-29 (versión 2: incluye los 901 comentarios). Decisiones D1–D27 aprobadas. Siguiente paso: spike de la fase 0 (grilla).*
