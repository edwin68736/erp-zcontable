# ZContable Accesos (extensión de Chrome y Edge)

Desde *Claves SOL* → «Accesos ▾» → **Facturador**: abre el sitio del facturador de la empresa **y entra solo** (rellena el usuario y
la contraseña en su página de acceso). Sin la extensión, ese botón abre el modal de siempre para copiar los datos a mano.

Un sitio web no puede escribir dentro de otro (son dominios distintos); por eso hace falta una extensión, que sí ve el formulario
real de la página. Es la contraparte de `tools/zcontable-helper` (que abre PLAME, una aplicación de escritorio).

## Instalar (una vez por navegador)

Mientras no esté en la tienda de extensiones:

1. Descomprimir `ZContableAccesos.zip` en una carpeta fija (no se puede borrar después).
2. Chrome: `chrome://extensions` · Edge: `edge://extensions` → activar **Modo de desarrollador** → **Cargar descomprimida** → elegir la carpeta.

Para repartirla a todo el estudio sin pasos manuales, lo correcto es publicarla en la **Chrome Web Store** (como «no listada», pago
único de US$ 5) y/o en **Edge Add-ons** (gratis): se instala con un clic y se actualiza sola.

## Cómo funciona

1. El ERP detecta la extensión con un `ping` (`window.postMessage`). Un puente (`erp-bridge.js`), inyectado **solo** en las páginas
   del ERP (lista en `manifest.json`), recibe la orden `open-login {url, usuario, clave}`.
2. El fondo (`background.js`) abre la pestaña y guarda los datos en `chrome.storage.session` (memoria: se borran al cerrar el
   navegador; ningún script de página los ve), con vencimiento de 90 s, ligados a **esa pestaña y a ese sitio (host)**.
3. En cada página, `filler.js` pregunta al fondo si hay algo para esa pestaña. Si no, no hace nada. Si lo hay y el sitio coincide,
   espera hasta 15 s el formulario de acceso, lo rellena y lo envía (`fill.js`).

### Reglas de seguridad (probadas en `test/e2e.mjs`)

- Solo las páginas del ERP pueden dar órdenes; cualquier otra web no recibe respuesta ni logra abrir pestañas.
- Los datos se entregan **una sola vez**, y se borran **antes** de enviar el formulario: si el sitio rechaza la clave no se reintenta
  solo (evita bloquear la cuenta).
- Si el sitio redirige a otro dominio, **no se le entrega la contraseña**.
- Solo direcciones `http(s)`; nada de `javascript:`.
- No toca páginas sin formulario de acceso (p. ej. ya hay una sesión abierta) ni con dos campos de contraseña (registro, cambio).
- No envía el formulario si hay **captcha** o queda otro campo vacío (p. ej. un RUC aparte): lo deja rellenado y avisa en una
  esquina de la página.
- Reconoce el formulario por su estructura (contraseña visible + el campo de texto pegado a ella), no por nombres fijos, así que
  sirve para Tukifac (55 de las 76 empresas con facturador) y para los demás facturadores.

> La extensión se inyecta en todos los sitios `http(s)` para poder rellenar el facturador de cada empresa (hay decenas de dominios
> distintos), pero fuera de una orden del ERP no hace nada ni lee la página.

## Pruebas

```powershell
node tools/zcontable-extension/test/e2e.mjs
```

Abre Edge (o `CHROME_PATH`) con la extensión cargada, simula el ERP y varios facturadores (formulario tipo Tukifac, el HTML real de
Tukifac, con captcha, con otro campo, que se dibuja tarde, sin formulario, con dos contraseñas, con redirección) y comprueba qué se
rellena, qué se envía y qué **no**. Nota: Chrome 137+ ya no permite cargar extensiones por línea de comandos; Edge sí (mismo motor).

## Empaquetar

```powershell
./build.ps1    # dist/ZContableAccesos.zip + copia en frontend/public/downloads/
```
