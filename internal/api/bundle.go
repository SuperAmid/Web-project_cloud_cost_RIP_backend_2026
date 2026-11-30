package api

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// WithBundle — ЛР7, ветка bundle: веб-сервис сам отдаёт собранный фронтенд
// (npm run build в репозитории фронтенда → содержимое dist/ копируется в папку bundle/).
// Тогда отдельный сервер фронтенда не нужен: страницы, /api и медиафайлы идут с одного адреса.
//
//	/api/..., /swagger/...  → методы веб-сервиса (api);
//	/provider-media/...     → обратный прокси в MinIO (изображения и видео);
//	файл из bundle/         → сам файл (js, css, иконки, manifest, Service Worker);
//	любой другой адрес      → bundle/index.html: маршруты SPA разбирает react-router.
//
// Если папки bundle нет, возвращается api без изменений.
func WithBundle(api http.Handler, dir, minioEndpoint string) http.Handler {
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		log.Printf("bundle фронтенда не найден (%s) — отдаются только /api и /swagger", index)
		return api
	}
	files := http.FileServer(http.Dir(dir))
	minio := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: minioEndpoint})
	log.Printf("bundle фронтенда: %s, медиафайлы через /provider-media → http://%s", dir, minioEndpoint)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/api/"), p == "/swagger", strings.HasPrefix(p, "/swagger/"):
			api.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/provider-media/"):
			minio.ServeHTTP(w, r)
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			api.ServeHTTP(w, r) // 404 в формате JSON
		default:
			// Service Worker и index.html не кешируются браузером: после новой сборки
			// приложение сразу получает свежие файлы
			name := path.Base(p)
			if name == "sw.js" || name == "index.html" || name == "/" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path.Clean(p)))); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, index)
		}
	})
}
