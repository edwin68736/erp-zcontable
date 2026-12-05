// Package downloads lleva DENTRO del propio backend los instaladores que el ERP ofrece a quien los necesita, para que viajen con la
// aplicación (mismo despliegue, mismo dominio) y no dependan de ningún otro sitio.
//
// Los archivos se generan con los scripts de compilación y se versionan aquí:
//
//	tools/zcontable-helper/build.ps1     → ZContableHelper.exe   (auxiliar de Windows: abre PLAME y escribe la clave SOL)
//	tools/zcontable-extension/build.ps1  → ZContableAccesos.zip  (extensión de Chrome/Edge: entra al facturador y a AFP Net)
package downloads

import _ "embed"

//go:embed ZContableHelper.exe
var helperExe []byte

//go:embed ZContableAccesos.zip
var accessExtensionZip []byte

// File es un instalador descargable.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// Files son los instaladores disponibles, por nombre exacto del archivo (lista cerrada: nada se sirve desde el disco por nombre).
var Files = map[string]File{
	"ZContableHelper.exe": {
		Name:        "ZContableHelper.exe",
		ContentType: "application/vnd.microsoft.portable-executable",
		Data:        helperExe,
	},
	"ZContableAccesos.zip": {
		Name:        "ZContableAccesos.zip",
		ContentType: "application/zip",
		Data:        accessExtensionZip,
	},
}
