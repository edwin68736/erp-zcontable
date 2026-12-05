# ZContable Helper

Programa pequeño para **Windows 64 bits** que corre en la PC de cada persona y le permite al ERP hacer lo que un navegador no
puede: abrir aplicaciones de escritorio y escribir en ellas. Hoy hace una cosa: el botón **PLAME** del menú «Accesos» de
*Claves SOL* abre el PDT PLAME instalado en la PC y entra con el RUC, usuario y clave SOL de la empresa.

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
`plame_windows.go` (ventana 1000×750; campos RUC/usuario/clave; botón Acceder; botón «Ingresar al PDT»; colores de
`classify`). Se midieron con PLAME V.4.7 a 100 % de escala.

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

## Límites conocidos

- Solo Windows 64 bits y solo PLAME instalado en `Program Files (x86)\PLAME` o `Program Files\PLAME` (o `ZCONTABLE_PLAME_EXE`).
- Un antivirus estricto puede objetar un programa que simula teclado y mouse; si pasa, añadir `ZContableHelper.exe` a las
  excepciones.
- Si ya hay una sesión iniciada dentro de PLAME, el auxiliar no hace nada (avisa `screen_unknown`): hay que salir de PLAME primero.
- Chrome reciente puede preguntar la primera vez si la página puede «conectarse a dispositivos de la red local»: hay que permitir.
