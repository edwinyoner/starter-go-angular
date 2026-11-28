// Package storage guarda archivos subidos por los usuarios (p. ej. fotos de perfil).
//
// Los módulos dependen solo de la interfaz Storage. Hoy la implementación es
// en disco local (Local); si un cliente despliega varias instancias de la API
// o quiere usar S3 / Cloud Storage, basta con escribir otra implementación
// sin tocar los módulos.
package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// Storage es el puerto de almacenamiento de archivos.
type Storage interface {
	// Put guarda data bajo key (p. ej. "avatars/12-ab34.jpg"), reemplazándolo si existe.
	Put(ctx context.Context, key string, data []byte) error
	// Delete borra el archivo; si no existe, no es error.
	Delete(ctx context.Context, key string) error
	// URL devuelve la dirección pública desde la que el navegador lo descarga.
	URL(key string) string
}

// PublicPrefix es la ruta HTTP bajo la que se sirven los archivos locales.
const PublicPrefix = "/uploads"

// Local guarda en un directorio del servidor y la propia API lo sirve.
type Local struct {
	dir     string // directorio raíz en disco
	baseURL string // p. ej. http://localhost:8080 (sin barra final)
}

func NewLocal(dir, baseURL string) (*Local, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("STORAGE_DIR inválido: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("creando STORAGE_DIR: %w", err)
	}
	return &Local{dir: abs, baseURL: strings.TrimRight(baseURL, "/")}, nil
}

// Mount sirve los archivos en GET /uploads/<key>. Sin listado de directorios:
// nadie puede enumerar las fotos de otros usuarios.
func (l *Local) Mount(r *gin.Engine) {
	r.StaticFS(PublicPrefix, gin.Dir(l.dir, false))
}

func (l *Local) URL(key string) string {
	return l.baseURL + PublicPrefix + "/" + key
}

// Put escribe primero un archivo temporal y luego lo renombra: así nadie
// descarga una imagen a medio escribir.
func (l *Local) Put(_ context.Context, key string, data []byte) error {
	full, err := l.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return fmt.Errorf("creando carpeta: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".upload-*")
	if err != nil {
		return fmt.Errorf("creando archivo temporal: %w", err)
	}
	defer os.Remove(tmp.Name()) // no hace nada si el rename tuvo éxito
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("escribiendo archivo: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cerrando archivo: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return fmt.Errorf("ajustando permisos: %w", err)
	}
	return os.Rename(tmp.Name(), full)
}

func (l *Local) Delete(_ context.Context, key string) error {
	full, err := l.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("borrando archivo: %w", err)
	}
	return nil
}

// resolve convierte la clave en una ruta DENTRO de dir. Rechaza claves como
// "../../etc/passwd": aunque hoy las claves las genera el servidor, esta
// defensa evita que un error futuro permita escribir fuera de la carpeta.
func (l *Local) resolve(key string) (string, error) {
	clean := path.Clean("/" + key)[1:]
	if clean == "" || clean != key || strings.Contains(key, "\\") {
		return "", fmt.Errorf("clave de archivo inválida")
	}
	return filepath.Join(l.dir, filepath.FromSlash(clean)), nil
}

// IsKey distingue una clave propia ("avatars/x.jpg") de una URL externa
// antigua ("https://..."), que no se debe intentar borrar del disco.
func IsKey(s string) bool {
	return s != "" && !strings.Contains(s, "://")
}
