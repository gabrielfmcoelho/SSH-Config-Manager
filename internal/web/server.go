package web

import (
	"embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/gabrielfmcoelho/ssh-config-manager/internal/credstore"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshkeys"
)

// Server holds the HTTP handlers and config state.
type Server struct {
	configPath string
	templates  *template.Template
	mux        *http.ServeMux
	credStore  *credstore.Store
}

// NewServer creates a new web server with routes registered.
func NewServer(configPath string, templateFS embed.FS, creds *credstore.Store) (*Server, error) {
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"defaultVal": func(val, fallback string) string {
			if val == "" {
				return fallback
			}
			return val
		},
		"keyInList": func(path string, keys []sshkeys.KeyInfo) bool {
			for _, k := range keys {
				if k.PrivatePath == path {
					return true
				}
			}
			return false
		},
		"joinTags": func(tags []string) string {
			return strings.Join(tags, ", ")
		},
	}).ParseFS(templateFS, "templates/*.html", "templates/partials/*.html")
	if err != nil {
		return nil, err
	}

	s := &Server{
		configPath: configPath,
		templates:  tmpl,
		mux:        http.NewServeMux(),
		credStore:  creds,
	}
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleIndex)
	s.mux.HandleFunc("GET /hosts", s.handleHostTable)
	s.mux.HandleFunc("GET /hosts/new", s.handleNewHostForm)
	s.mux.HandleFunc("POST /hosts", s.handleCreateHost)
	s.mux.HandleFunc("GET /hosts/{host}/edit", s.handleEditHostForm)
	s.mux.HandleFunc("PUT /hosts/{host}", s.handleUpdateHost)
	s.mux.HandleFunc("DELETE /hosts/{host}", s.handleDeleteHost)
	s.mux.HandleFunc("GET /hosts/{host}/delete-confirm", s.handleDeleteConfirm)
	s.mux.HandleFunc("GET /hosts/{host}/setup-key", s.handleSetupKeyForm)
	s.mux.HandleFunc("POST /hosts/{host}/setup-key", s.handleSetupKey)
	s.mux.HandleFunc("POST /hosts/{host}/test-password", s.handleTestPassword)
	s.mux.HandleFunc("POST /hosts/{host}/test-key", s.handleTestKey)
	s.mux.HandleFunc("POST /preview", s.handlePreview)
}

// ServeHTTP implements the http.Handler interface.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
