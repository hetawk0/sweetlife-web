package website

import (
	"bytes"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:public
var embeddedAssets embed.FS

type handler struct {
	files fs.FS
}

func New() (http.Handler, error) {
	files, err := fs.Sub(embeddedAssets, "public")
	if err != nil {
		return nil, err
	}
	return NewWithFS(files), nil
}

func NewWithFS(files fs.FS) http.Handler {
	return handler{files: files}
}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
		target := strings.TrimRight(r.URL.Path, "/")
		if target == "" {
			target = "/"
		}
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusPermanentRedirect)
		return
	}

	relativePath := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/")), "/")
	if relativePath == "" {
		relativePath = "."
	}
	if relativePath != "." && (!fs.ValidPath(relativePath) || strings.Contains(relativePath, "\\")) {
		http.NotFound(w, r)
		return
	}
	if relativePath == "." {
		relativePath = ""
	}

	if body, ok := h.readAsset(relativePath); ok {
		serve(w, r, relativePath, body, false)
		return
	}
	if body, ok := h.readPage(relativePath); ok {
		serve(w, r, pageFileName(relativePath), body, true)
		return
	}
	if !strings.Contains(path.Base(relativePath), ".") {
		// The empty application shell for signed-in routes; index.html is the public home page.
		if body, ok := h.readPage("200.html"); ok {
			w.Header().Set("X-Robots-Tag", "noindex")
			serve(w, r, "200.html", body, true)
			return
		}
	}

	http.NotFound(w, r)
}

func (h handler) readAsset(name string) ([]byte, bool) {
	if name == "" {
		return nil, false
	}
	body, err := fs.ReadFile(h.files, path.Join("assets", name))
	return body, err == nil
}

func (h handler) readPage(name string) ([]byte, bool) {
	if name != "" && !strings.Contains(path.Base(name), ".") {
		if body, err := fs.ReadFile(h.files, path.Join("pages", name+".html")); err == nil {
			return body, true
		}
	}
	body, err := fs.ReadFile(h.files, path.Join("pages", pageFileName(name)))
	return body, err == nil
}

func pageFileName(name string) string {
	if name == "" {
		return "index.html"
	}
	if !strings.Contains(path.Base(name), ".") {
		return path.Join(name, "index.html")
	}
	return name
}

func serve(w http.ResponseWriter, r *http.Request, name string, body []byte, isPage bool) {
	extension := strings.ToLower(path.Ext(name))
	contentType := mime.TypeByExtension(extension)
	if extension == ".webp" {
		contentType = "image/webp"
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	// Embedded files only change with a deployment, which also empties Vercel's edge cache.
	w.Header().Set("Vercel-CDN-Cache-Control", "max-age=86400")
	if isPage {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(name, "_app/immutable/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(body))
}
