package web

import (
	"net/http"
	"os"
	"strings"

	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshconfig"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshkeys"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshsetup"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshtest"
)

func (s *Server) loadEntries() ([]sshconfig.HostEntry, error) {
	return sshconfig.ParseFile(s.configPath)
}

func (s *Server) saveEntries(entries []sshconfig.HostEntry) error {
	return sshconfig.WriteFile(s.configPath, entries)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tagMap, _ := s.credStore.GetAllTags()
	allTags, _ := s.credStore.GetDistinctTags()

	activeTag := r.URL.Query().Get("tag")
	if activeTag != "" {
		entries = filterByTag(entries, tagMap, activeTag)
	}

	descMap, _ := s.credStore.GetAllDescriptions()

	s.templates.ExecuteTemplate(w, "index.html", map[string]any{
		"Entries":   entries,
		"TagMap":    tagMap,
		"DescMap":   descMap,
		"AllTags":   allTags,
		"ActiveTag": activeTag,
	})
}

func (s *Server) handleHostTable(w http.ResponseWriter, r *http.Request) {
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tagMap, _ := s.credStore.GetAllTags()
	allTags, _ := s.credStore.GetDistinctTags()

	activeTag := r.URL.Query().Get("tag")
	if activeTag != "" {
		entries = filterByTag(entries, tagMap, activeTag)
	}

	descMap, _ := s.credStore.GetAllDescriptions()

	s.templates.ExecuteTemplate(w, "host_table.html", map[string]any{
		"Entries":   entries,
		"TagMap":    tagMap,
		"DescMap":   descMap,
		"AllTags":   allTags,
		"ActiveTag": activeTag,
	})
}

func (s *Server) handleNewHostForm(w http.ResponseWriter, r *http.Request) {
	keys, _ := sshkeys.ListKeys()
	s.templates.ExecuteTemplate(w, "host_form.html", map[string]any{
		"IsNew":       true,
		"Entry":       sshconfig.HostEntry{},
		"SSHKeys":     keys,
		"Tags":        "",
		"Description": "",
	})
}

func (s *Server) handleCreateHost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	entry := entryFromForm(r)
	if entry.Host == "" {
		http.Error(w, "Host is required", http.StatusBadRequest)
		return
	}

	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Check for duplicate
	for _, e := range entries {
		if e.Host == entry.Host {
			http.Error(w, "Host already exists", http.StatusConflict)
			return
		}
	}

	entries = append(entries, entry)
	if err := s.saveEntries(entries); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Store password if provided
	if pw := r.FormValue("password"); pw != "" {
		s.credStore.SavePassword(entry.Host, pw)
	}

	// Store tags
	if tags := parseTags(r.FormValue("tags")); len(tags) > 0 {
		s.credStore.SetTags(entry.Host, tags)
	}

	// Store description
	s.credStore.SetDescription(entry.Host, strings.TrimSpace(r.FormValue("description")))

	s.handleHostTable(w, r)
}

func (s *Server) handleEditHostForm(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	keys, _ := sshkeys.ListKeys()

	for _, e := range entries {
		if e.Host == host {
			tags, _ := s.credStore.GetTags(host)
			desc, _ := s.credStore.GetDescription(host)
			s.templates.ExecuteTemplate(w, "host_form.html", map[string]any{
				"IsNew":       false,
				"Entry":       e,
				"SSHKeys":     keys,
				"Tags":        strings.Join(tags, ", "),
				"Description": desc,
			})
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) handleUpdateHost(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	updated := entryFromForm(r)
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	found := false
	for i, e := range entries {
		if e.Host == host {
			// Preserve Extra fields from existing entry
			updated.Extra = e.Extra
			entries[i] = updated
			found = true
			break
		}
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	if err := s.saveEntries(entries); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Store password if provided
	if pw := r.FormValue("password"); pw != "" {
		s.credStore.SavePassword(host, pw)
	}

	// Update tags (always set — empty list clears them)
	s.credStore.SetTags(host, parseTags(r.FormValue("tags")))

	// Update description
	s.credStore.SetDescription(host, strings.TrimSpace(r.FormValue("description")))

	s.handleHostTable(w, r)
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	filtered := entries[:0]
	for _, e := range entries {
		if e.Host != host {
			filtered = append(filtered, e)
		}
	}

	if err := s.saveEntries(filtered); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.credStore.DeletePassword(host)
	s.credStore.DeleteTags(host)
	s.credStore.DeleteDescription(host)

	s.handleHostTable(w, r)
}

func (s *Server) handleDeleteConfirm(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	s.templates.ExecuteTemplate(w, "delete_confirm.html", map[string]any{
		"Host": host,
	})
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	content := sshconfig.RenderConfig(entries)
	s.templates.ExecuteTemplate(w, "config_preview.html", map[string]any{
		"Content": content,
	})
}

func (s *Server) handleSetupKeyForm(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	keys, _ := sshkeys.ListKeys()

	for _, e := range entries {
		if e.Host == host {
			hasPw, _ := s.credStore.HasPassword(host)
			s.templates.ExecuteTemplate(w, "setup_key.html", map[string]any{
				"Entry":       e,
				"SSHKeys":     keys,
				"HasPassword": hasPw,
			})
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) handleSetupKey(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var entry *sshconfig.HostEntry
	var entryIdx int
	for i, e := range entries {
		if e.Host == host {
			entry = &entries[i]
			entryIdx = i
			break
		}
	}
	if entry == nil {
		http.NotFound(w, r)
		return
	}

	// Resolve password: use saved if requested, otherwise form value
	password := r.FormValue("password")
	if r.FormValue("use_saved_password") == "true" && password == "" {
		if saved, err := s.credStore.GetPassword(host); err == nil && saved != "" {
			password = saved
		}
	}

	// Resolve existing key path: handle __custom__ sentinel
	existingKeyPath := strings.TrimSpace(r.FormValue("existing_key_path"))
	if existingKeyPath == "__custom__" {
		existingKeyPath = strings.TrimSpace(r.FormValue("existing_key_path_custom"))
	}

	keys, _ := sshkeys.ListKeys()

	req := sshsetup.Request{
		Host:            entry.Host,
		HostName:        entry.HostName,
		Port:            entry.Port,
		User:            strings.TrimSpace(r.FormValue("user")),
		Password:        password,
		Mode:            r.FormValue("mode"),
		ExistingKeyPath: existingKeyPath,
	}

	result, err := sshsetup.Execute(req)
	if err != nil {
		hasPw, _ := s.credStore.HasPassword(host)
		s.templates.ExecuteTemplate(w, "setup_key.html", map[string]any{
			"Entry":       *entry,
			"Error":       err.Error(),
			"SSHKeys":     keys,
			"HasPassword": hasPw,
		})
		return
	}

	// Save password after successful key setup (if entered manually)
	if pw := r.FormValue("password"); pw != "" {
		s.credStore.SavePassword(host, pw)
	}

	// Always update config with the key path (covers both generated and existing keys)
	tildePrivPath := result.PrivateKeyPath
	if home, err := homeDirPrefix(); err == nil {
		tildePrivPath = strings.Replace(result.PrivateKeyPath, home, "~", 1)
	}
	entries[entryIdx].IdentityFile = tildePrivPath
	entries[entryIdx].IdentitiesOnly = "yes"
	if err := s.saveEntries(entries); err != nil {
		s.templates.ExecuteTemplate(w, "setup_key.html", map[string]any{
			"Entry":   *entry,
			"Error":   "Key copied but failed to update config: " + err.Error(),
			"SSHKeys": keys,
		})
		return
	}

	s.templates.ExecuteTemplate(w, "setup_key.html", map[string]any{
		"Entry":     *entry,
		"Success":   true,
		"Generated": result.Generated,
	})
}

func (s *Server) handleTestPassword(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var entry *sshconfig.HostEntry
	for i, e := range entries {
		if e.Host == host {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		http.NotFound(w, r)
		return
	}

	password, _ := s.credStore.GetPassword(host)
	if password == "" {
		s.templates.ExecuteTemplate(w, "test_result.html", map[string]any{
			"Host":     entry.Host,
			"HostName": entry.HostName,
			"Method":   "password",
			"Success":  false,
			"Error":    "No saved password for this host. Save a password first via Edit or Setup Key.",
		})
		return
	}

	user := entry.User
	if user == "" {
		user = os.Getenv("USER")
	}

	err = sshtest.TestWithPassword(entry.HostName, entry.Port, user, password)
	s.templates.ExecuteTemplate(w, "test_result.html", map[string]any{
		"Host":     entry.Host,
		"HostName": entry.HostName,
		"Method":   "password",
		"Success":  err == nil,
		"Error":    errStr(err),
	})
}

func (s *Server) handleTestKey(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	entries, err := s.loadEntries()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var entry *sshconfig.HostEntry
	for i, e := range entries {
		if e.Host == host {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		http.NotFound(w, r)
		return
	}

	if entry.IdentityFile == "" {
		s.templates.ExecuteTemplate(w, "test_result.html", map[string]any{
			"Host":     entry.Host,
			"HostName": entry.HostName,
			"Method":   "key",
			"Success":  false,
			"Error":    "No identity file configured for this host. Set one via Edit or Setup Key.",
		})
		return
	}

	user := entry.User
	if user == "" {
		user = os.Getenv("USER")
	}

	err = sshtest.TestWithKey(entry.HostName, entry.Port, user, entry.IdentityFile)
	s.templates.ExecuteTemplate(w, "test_result.html", map[string]any{
		"Host":     entry.Host,
		"HostName": entry.HostName,
		"Method":   "key",
		"Success":  err == nil,
		"Error":    errStr(err),
	})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func homeDirPrefix() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return home, nil
}

func parseTags(raw string) []string {
	var tags []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		t := strings.TrimSpace(part)
		if t != "" && !seen[t] {
			seen[t] = true
			tags = append(tags, t)
		}
	}
	return tags
}

func filterByTag(entries []sshconfig.HostEntry, tagMap map[string][]string, tag string) []sshconfig.HostEntry {
	var filtered []sshconfig.HostEntry
	for _, e := range entries {
		for _, t := range tagMap[e.Host] {
			if t == tag {
				filtered = append(filtered, e)
				break
			}
		}
	}
	return filtered
}

func entryFromForm(r *http.Request) sshconfig.HostEntry {
	identityFile := strings.TrimSpace(r.FormValue("identityfile"))
	if identityFile == "__custom__" {
		identityFile = strings.TrimSpace(r.FormValue("identityfile_custom"))
	}

	return sshconfig.HostEntry{
		Host:           strings.TrimSpace(r.FormValue("host")),
		HostName:       strings.TrimSpace(r.FormValue("hostname")),
		User:           strings.TrimSpace(r.FormValue("user")),
		Port:           strings.TrimSpace(r.FormValue("port")),
		IdentityFile:   identityFile,
		IdentitiesOnly: strings.TrimSpace(r.FormValue("identitiesonly")),
		ProxyJump:      strings.TrimSpace(r.FormValue("proxyjump")),
		ForwardAgent:   strings.TrimSpace(r.FormValue("forwardagent")),
	}
}
