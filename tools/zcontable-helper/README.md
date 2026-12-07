# ZContable Helper

Programa pequeño para **Windows 64 bits** que corre en la PC de cada persona y le permite al ERP hacer lo que un navegador no
puede. Hace dos cosas desde el menú «Accesos» de *Claves SOL*:

- **PLAME**: abre el PDT PLAME instalado en la PC y entra con el RUC, usuario y clave SOL de la empresa.
- **Facturador y AFP Net** (desde la versión 1.1): abre el sitio en una ventana de Chrome/Edge **propia de ZContable** y rellena el
  formulario de acceso. Es la alternativa a la extensión `tools/zcontable-extension` (que usa el navegador normal de la persona): el
  ERP prueba primero la extensión y, si no está, usa el auxiliar.

## Cómo se usa

1. Una sola vez por PC: descargar `ZContableHelper.exe` (el ERP lo ofrece al pulsar PLAME si no lo encuentra, desde
   `/api/downloads/ZContableHelper.exe`, servido por el propio backend) y abrirlo. Se
   copia a `%LOCALAPPDATA%\ZContableHelper`, se registra para iniciar con Windows (clave `HKCU\...\Run`, **sin administrador**) y
   arranca. Windows SmartScreen puede avisar porque el programa no está firmado: «Más información → Ejecutar de todos modos».
2. En *Claves SOL* → «Accesos ▾» → **PLAME**: el auxiliar abre PLAME (o reutiliza la ventana), salta la bienvenida, escribe los
   tres datos y pulsa «Acceder». No hay que tocar el teclado ni el mouse unos segundos (el ERP lo avisa).

`ZContableHelper.exe --uninstall` lo quita. `--serve` solo arranca el servicio (lo que ejecuta Windows al iniciar sesión).

## Cómo funciona

- Escucha **solo en `127.0.0.1:47831`**. API: `GET /v1/health` y `POST /v1/plame/open` con `{ruc, usuario, clave}` en JSON.
- Solo atiende a las páginas del ERP (`DefaultOrigins` en `server.go`: producción, pruebas y `localhost:5174`); cualquier otra web
  recibe 403 y no puede ni leer la respuesta. Las órdenes (POST) exigen un origen conocido y `Content-Type: application/json`
  (eso obliga al navegador a preguntar antes). Para otros dominios: variable `ZCONTABLE_HELPER_ORIGINS` (separados por coma).
- Los datos viajan en el cuerpo de la petición, no en una URL, y **no se guardan ni se escriben en el log**.
- Aplica la misma normalización que SUNAT (`browserSolInput` del backend): usuario en mayúsculas y máx. 8; clave máx. 12.
- Una apertura a la vez (un segundo clic recibe 409 `busy`).

### Por qué se maneja «a ojo»

PLAME es una aplicación **Adobe AIR** (`PDT_PLAME.exe` + `PDT601.swf`): su pantalla es Flash y no expone campos que se puedan
leer. Se maneja como lo haría una persona: se mira el color de unos puntos para saber en qué pantalla está (acceso, bienvenida u
otra) y se escribe con mouse y teclado simulados (`SendInput`). Antes de cada paso se confirma que PLAME sigue al frente; si la
persona cambió de ventana, **no se escribe** (error `interrupted`) y si la pantalla no es una conocida durante 20 s, tampoco
(`screen_unknown`), para no escribir una clave donde no toca.

**Si SUNAT publica otra versión de PLAME con otra pantalla**, hay que remedir las posiciones: constantes al inicio de
`plame_windows.go` (campos RUC/usuario/clave; botón Acceder; botón «Ingresar al PDT»; colores de `classify`). Se midieron
con PLAME V.4.7 en una pantalla con escala 125 % (ventana 1000×750).

**Tamaños de pantalla:** la ventana de PLAME es de 800×600 y Windows la agranda según la escala (800×600 al 100 %, 1200×900 al
150 %...). `layout.go` calcula la proporción a partir del tamaño real y ajusta clics y puntos de color; la resolución del monitor
no influye. Hasta la 1.1.0 solo funcionaba al 125 %. Probado con el PLAME real al 100 % y al 125 %.

## Pruebas

```powershell
cd tools/zcontable-helper
go test ./...          # servicio: orígenes, validación, normalización, errores, una apertura a la vez
```

Para probar contra el PLAME real **sin enviar nada a SUNAT**: arrancar con `ZCONTABLE_HELPER_DRYRUN=1` (escribe los datos pero
no pulsa «Acceder»).

## Compilar

```powershell
./build.ps1    # vet + pruebas + compila + copia a backend/downloads/ZContableHelper.exe
```

El backend lleva el .exe **dentro** (`go:embed` en `backend/downloads`), así que viaja con cualquier despliegue sin pasos extra. Tras
cambiar el auxiliar: correr `build.ps1` y **commitear `backend/downloads/ZContableHelper.exe`** (`.gitignore` lo permite aunque ignore `*.exe`).

## Entrar a sitios web (facturador, AFP Net)

`POST /v1/login/open` con `{url, usuario, clave, documento?}`. `GET /v1/health` anuncia `login: {supported, browser}` (un auxiliar 1.0 no
trae esa clave, así que el ERP sabe que hay que actualizarlo).

- Abre Chrome (o Edge) con `--remote-debugging-port=0` y un **perfil propio** en `%LOCALAPPDATA%ZContableHelperrowser-profile` (sus
  sesiones se conservan). Chrome 136+ no permite el control remoto sobre el perfil normal de la persona, y así tampoco se toca su
  navegador. Si esa ventana ya está abierta, se reutiliza (la dirección sale de `DevToolsActivePort`).
- Rellena el formulario **desde dentro de la página** por el protocolo de depuración (CDP; cliente WebSocket propio en
  `browserlogin.go`, sin dependencias) con el mismo reconocedor de formularios que la extensión: `fill.js` (copia del de la extensión;
  `build.ps1` la copia y una prueba falla si difieren).
- Reglas de seguridad (probadas en `browserlogin_test.go` con un Chrome real): solo `http(s)`; **no escribe la contraseña si el sitio
  redirigió a otro dominio** (`other_site`); no toca páginas sin formulario de acceso (`no_form`, p. ej. ya hay sesión); no envía si hay
  captcha u otro campo vacío (AFP Net: RUC, usuario y clave quedan escritos y el cursor en el captcha). Los datos viajan en el cuerpo de la
  petición y no se registran. A diferencia de la clave SOL, aquí no se normaliza nada.
- Variables: `ZCONTABLE_BROWSER` (ruta del navegador a usar), `ZCONTABLE_BROWSER_HEADLESS=1` (solo pruebas).

## Límites conocidos

- Solo Windows 64 bits y solo PLAME instalado en `Program Files (x86)\PLAME` o `Program Files\PLAME` (o `ZCONTABLE_PLAME_EXE`).
- Un antivirus estricto puede objetar un programa que simula teclado y mouse; si pasa, añadir `ZContableHelper.exe` a las
  excepciones.
- Si ya hay una sesión iniciada dentro de PLAME, el auxiliar no hace nada (avisa `screen_unknown`): hay que salir de PLAME primero.
- Chrome reciente puede preguntar la primera vez si la página puede «conectarse a dispositivos de la red local»: hay que permitir.
