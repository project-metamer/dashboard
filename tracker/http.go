package tracker

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Address is where the website runs. It answers only on this computer.
const Address = "127.0.0.1:5890"
const URL = "http://" + Address + "/"

// Handler serves the pages in web and the tracker data.
func Handler(s *Store, web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get()
		reply(w, d, err)
	})
	mux.HandleFunc("GET /preview/{file...}", func(w http.ResponseWriter, r *http.Request) {
		// The preview is made by the same code as the published files.
		d, err := s.Get()
		if err != nil {
			reply(w, nil, err)
			return
		}
		c, err := s.siteChat()
		if err != nil {
			reply(w, nil, err)
			return
		}
		files, err := PublicFiles(d, c, web, s.now())
		if err != nil {
			reply(w, nil, err)
			return
		}
		name := r.PathValue("file")
		if name == "" {
			name = "index.html"
		}
		b, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
	})
	mux.HandleFunc("POST /api/publish", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		d, err := s.Get()
		if err == nil && d.Publish != nil {
			d, err = s.Publish(r.Context(), web)
			reply(w, d, err)
			return
		}
		dir := ""
		if err == nil {
			dir, err = s.SavePublic(web)
		}
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"folder": dir})
	})
	mux.HandleFunc("GET /api/chat", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Chat()
		reply(w, c, err)
	})
	mux.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		var o ChatOp
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&o); err != nil {
			reply(w, nil, err)
			return
		}
		c, err := s.DoChat(o)
		reply(w, c, err)
	})
	mux.HandleFunc("GET /api/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"live": s.Live(r.Context())})
	})
	mux.HandleFunc("POST /api/op", func(w http.ResponseWriter, r *http.Request) {
		// Another website's plain form cannot send JSON, so this blocks it.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		var o Op
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&o); err != nil {
			reply(w, nil, err)
			return
		}
		d, err := s.Do(o)
		reply(w, d, err)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, d any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(d)
}

// LocalOnly refuses requests that did not come from this computer's own page.
func LocalOnly(next http.Handler) http.Handler {
	local := func(host string) bool {
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		return host == "127.0.0.1" || host == "localhost"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := local(r.Host)
		if o := r.Header.Get("Origin"); ok && o != "" {
			u, err := url.Parse(o)
			ok = err == nil && u.Host == r.Host
		}
		if !ok {
			http.Error(w, "this tracker only answers on its own computer", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// DataDir is the data folder beside the program, unless one is named with
// the METAMER_DATA environment variable.
func DataDir() (string, error) {
	if d := os.Getenv("METAMER_DATA"); d != "" {
		return d, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "data"), nil
}
