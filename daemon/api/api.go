// Package api is the control plane's HTTP interface, used by the Mac app, the CLI and the MCP server.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/library"
	"github.com/t1anz0ng/pagedock/daemon/manager"
)

const maxBody = 64 << 20

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		code := http.StatusInternalServerError
		var bad *library.Error
		switch {
		case errors.As(err, &bad):
			code = http.StatusUnprocessableEntity
		case errors.Is(err, library.ErrNotFound):
			code = http.StatusNotFound
			err = errors.New("That item no longer exists.")
		}
		w.WriteHeader(code)
		v = map[string]string{"error": err.Error()}
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Handler serves the control API. Every request must carry the token, which keeps
// hosted pages and other websites from controlling PageDock.
func Handler(m *manager.Manager, token string, newID func() string) http.Handler {
	mux := http.NewServeMux()
	// change decodes a body, runs fn and answers with the new state.
	change := func(pattern string, fn func(*http.Request, *json.Decoder) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := fn(r, json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))); err != nil {
				reply(w, nil, err)
				return
			}
			reply(w, m.State(), nil)
		})
	}
	decode := func(d *json.Decoder, v any) error {
		if err := d.Decode(v); err != nil {
			return library.Errorf("The request isn't valid: %v", err)
		}
		return nil
	}

	mux.HandleFunc("GET /v1/state", func(w http.ResponseWriter, r *http.Request) { reply(w, m.State(), nil) })
	mux.HandleFunc("GET /v1/requests", func(w http.ResponseWriter, r *http.Request) { reply(w, m.Requests(), nil) })
	mux.HandleFunc("GET /v1/activity", func(w http.ResponseWriter, r *http.Request) { reply(w, m.Activities(), nil) })
	mux.HandleFunc("GET /v1/search", func(w http.ResponseWriter, r *http.Request) { reply(w, m.Search(r.URL.Query().Get("q")), nil) })
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) { events(w, r, m) })

	change("PATCH /v1/settings", func(r *http.Request, d *json.Decoder) error {
		var p manager.SettingsPatch
		if err := decode(d, &p); err != nil {
			return err
		}
		return m.PatchSettings(p)
	})
	// The app reports whether it is the active app, which decides how eagerly changes are looked for.
	change("PUT /v1/focus", func(r *http.Request, d *json.Decoder) error {
		var b struct{ Active bool }
		if err := decode(d, &b); err != nil {
			return err
		}
		m.Focus(b.Active)
		return nil
	})
	change("POST /v1/retry", func(*http.Request, *json.Decoder) error { m.Retry(); return nil })

	mux.HandleFunc("POST /v1/welcome", func(w http.ResponseWriter, r *http.Request) {
		id, err := m.Welcome(r.Context())
		reply(w, map[string]any{"pageId": id, "state": m.State()}, err)
	})
	mux.HandleFunc("POST /v1/pages", func(w http.ResponseWriter, r *http.Request) {
		var p manager.Publish
		err := decode(json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)), &p)
		var id string
		if err == nil {
			id, err = m.Publish(r.Context(), p)
		}
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, map[string]any{"pageId": id, "state": m.State()}, nil)
	})
	change("PATCH /v1/pages/{id}", func(r *http.Request, d *json.Decoder) error {
		var p manager.PagePatch
		if err := decode(d, &p); err != nil {
			return err
		}
		return m.PatchPage(r.PathValue("id"), p)
	})
	change("POST /v1/pages/{id}/vault", func(r *http.Request, _ *json.Decoder) error { return m.PutBack(r.PathValue("id")) })
	change("POST /v1/vault/create", func(*http.Request, *json.Decoder) error { return m.CreateVault() })
	change("POST /v1/vault/retry", func(*http.Request, *json.Decoder) error { m.RetryVault(); return nil })
	change("POST /v1/pages/{id}/offline", func(r *http.Request, _ *json.Decoder) error {
		return m.MakeOffline(r.Context(), r.PathValue("id"))
	})
	mux.HandleFunc("POST /v1/pages/{id}/agent-note", func(w http.ResponseWriter, r *http.Request) {
		text, err := m.AgentNote(r.PathValue("id"))
		reply(w, map[string]string{"text": text}, err)
	})
	change("DELETE /v1/pages/{id}", func(r *http.Request, _ *json.Decoder) error {
		return m.Delete(func(l *library.Library) ([]string, error) { return l.DeletePage(r.PathValue("id")) })
	})

	skill := func(w http.ResponseWriter) {
		text, targets := m.Skill()
		reply(w, map[string]any{"text": text, "targets": targets, "migratePrompt": manager.MigratePrompt}, nil)
	}
	mux.HandleFunc("GET /v1/skill", func(w http.ResponseWriter, r *http.Request) { skill(w) })
	for method, install := range map[string]bool{"PUT": true, "DELETE": false} {
		mux.HandleFunc(method+" /v1/skill/{id}", func(w http.ResponseWriter, r *http.Request) {
			if err := m.SetSkill(r.PathValue("id"), install); err != nil {
				reply(w, nil, err)
				return
			}
			skill(w)
		})
	}

	mux.HandleFunc("GET /v1/claude-cache", func(w http.ResponseWriter, r *http.Request) {
		// One JSON object on each line while the scan runs. It stops when the client goes away.
		w.Header().Set("Content-Type", "application/x-ndjson")
		rc, enc := http.NewResponseController(w), json.NewEncoder(w)
		m.ClaudeCache(r.Context(), func(c manager.CachedArtifacts) {
			_ = enc.Encode(c)
			_ = rc.Flush()
		})
	})
	change("POST /v1/claude-cache", func(r *http.Request, d *json.Decoder) error {
		var b struct{ IDs []string }
		if err := decode(d, &b); err != nil {
			return err
		}
		return m.ImportClaudeCache(r.Context(), b.IDs)
	})

	type category struct {
		Name, Symbol, Emoji, Color *string
		Position                   *int
	}
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	change("POST /v1/categories", func(r *http.Request, d *json.Decoder) error {
		var c category
		if err := decode(d, &c); err != nil {
			return err
		}
		return m.Update(func(l *library.Library) error {
			cat, err := l.AddCategory(newID(), str(c.Name), str(c.Symbol), str(c.Color))
			if err != nil {
				return err
			}
			return cat.SetEmoji(str(c.Emoji))
		})
	})
	change("PATCH /v1/categories/{id}", func(r *http.Request, d *json.Decoder) error {
		var c category
		if err := decode(d, &c); err != nil {
			return err
		}
		return m.Update(func(l *library.Library) error {
			cat := l.Category(r.PathValue("id"))
			if cat == nil {
				return library.ErrNotFound
			}
			if c.Symbol != nil {
				cat.SetSymbol(*c.Symbol)
			}
			if c.Emoji != nil {
				if err := cat.SetEmoji(*c.Emoji); err != nil {
					return err
				}
			}
			if c.Color != nil {
				cat.Color = *c.Color
			}
			if c.Name != nil {
				if err := l.RenameCategory(cat.ID, *c.Name); err != nil {
					return err
				}
			}
			if c.Position != nil {
				return l.MoveCategory(r.PathValue("id"), *c.Position)
			}
			return nil
		})
	})
	change("DELETE /v1/categories/{id}", func(r *http.Request, _ *json.Decoder) error {
		return m.Delete(func(l *library.Library) ([]string, error) { return l.DeleteCategory(r.PathValue("id")) })
	})

	type folder struct{ Name, CategoryID, ParentID *string }
	change("POST /v1/folders", func(r *http.Request, d *json.Decoder) error {
		var f folder
		if err := decode(d, &f); err != nil {
			return err
		}
		return m.Update(func(l *library.Library) error {
			_, err := l.AddFolder(newID(), str(f.Name), str(f.CategoryID), str(f.ParentID))
			return err
		})
	})
	change("PATCH /v1/folders/{id}", func(r *http.Request, d *json.Decoder) error {
		var f folder
		if err := decode(d, &f); err != nil {
			return err
		}
		return m.Update(func(l *library.Library) error {
			cur := l.Folder(r.PathValue("id"))
			if cur == nil {
				return library.ErrNotFound
			}
			name, cat, parent := cur.Name, cur.CategoryID, cur.ParentID
			if f.Name != nil {
				name = *f.Name
			}
			if f.CategoryID != nil && *f.CategoryID != cat {
				cat, parent = *f.CategoryID, ""
			}
			if f.ParentID != nil {
				parent = *f.ParentID
			}
			return l.UpdateFolder(cur.ID, name, cat, parent)
		})
	})
	change("DELETE /v1/folders/{id}", func(r *http.Request, _ *json.Decoder) error {
		return m.Delete(func(l *library.Library) ([]string, error) { return l.DeleteFolder(r.PathValue("id")) })
	})

	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func events(w http.ResponseWriter, r *http.Request, m *manager.Manager) {
	ch, stop := m.Subscribe()
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	_, _ = w.Write([]byte(": ready\n\n"))
	_ = rc.Flush()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		var data []byte
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			data = []byte(": ping\n\n")
		case e := <-ch:
			b, _ := json.Marshal(e)
			data = append(append([]byte("data: "), b...), "\n\n"...)
		}
		if _, err := w.Write(data); err != nil {
			return
		}
		_ = rc.Flush()
	}
}
