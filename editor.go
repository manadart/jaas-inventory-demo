package main

import (
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:generate python3 scripts/erd.py
//go:embed web/*.html web/schema.svg
var webFiles embed.FS

//go:embed web/inventory.css
var stylesheet []byte

var editorTemplate = template.Must(template.New("editor").Funcs(template.FuncMap{
	"inc": func(i int) int { return i + 1 },
}).ParseFS(webFiles, "web/*.html"))

type editorPage struct {
	Entities []entity
	Current  entity
	Fields   []field
	Saved    bool
	DDL      string
}

func routes(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	editor := func(w http.ResponseWriter, r *http.Request) {
		if err := serveEditor(db, w, r); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			log.Printf("inventory editor: %v", err)
			http.Error(w, "Could not load or save inventory metadata.", http.StatusInternalServerError)
		}
	}
	mux.HandleFunc("GET /{$}", editor)
	mux.HandleFunc("GET /entities/{uuid}", editor)
	mux.HandleFunc("POST /entities/{uuid}", editor)
	mux.HandleFunc("GET /schema.svg", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webFiles, "web/schema.svg")
	})
	mux.HandleFunc("GET /inventory.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(stylesheet)
	})
	return http.NewCrossOriginProtection().Handler(mux)
}

func serveEditor(db *sql.DB, w http.ResponseWriter, r *http.Request) error {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Could not read the form.", http.StatusBadRequest)
			return nil
		}
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	entities, err := listEntities(ctx, tx)
	if err != nil {
		return err
	}
	uuid := r.PathValue("uuid")
	if uuid == "" && len(entities) > 0 {
		uuid = entities[0].UUID
	}
	idx := slices.IndexFunc(entities, func(e entity) bool { return e.UUID == uuid })
	if idx == -1 {
		return sql.ErrNoRows
	}
	page := editorPage{Entities: entities, Current: entities[idx], DDL: schema, Saved: r.Method == http.MethodGet && r.URL.Query().Get("saved") == "1"}
	page.Fields, err = fieldsFor(ctx, tx, page.Current)
	if err != nil {
		return err
	}

	status := http.StatusOK
	if r.Method == http.MethodPost {
		changed, err := applyForm(page.Fields, r.PostForm)
		if errors.Is(err, errUnknownField) {
			http.Error(w, "This entity type does not accept that field. Reload the form.", http.StatusBadRequest)
			return nil
		}
		if err != nil {
			return err
		}
		if slices.ContainsFunc(page.Fields, func(f field) bool { return f.Issue != "" }) {
			status = http.StatusUnprocessableEntity
		} else {
			for _, f := range changed {
				if err := replaceValues(ctx, tx, uuid, f); err != nil {
					return err
				}
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			http.Redirect(w, r, "/entities/"+url.PathEscape(uuid)+"?saved=1", http.StatusSeeOther)
			return nil
		}
	}

	if err := tx.Rollback(); err != nil {
		return err
	}
	var out bytes.Buffer
	if err := editorTemplate.ExecuteTemplate(&out, "editor.html", page); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err = out.WriteTo(w)
	return err
}

var errUnknownField = errors.New("unknown entity field")

func applyForm(fields []field, form url.Values) ([]field, error) {
	var changed []field
	recognized := 0
	for i := range fields {
		f := &fields[i]
		values, ok := form[strconv.Itoa(f.ID)]
		if !ok {
			continue
		}
		recognized++
		// Browser form submission encodes textarea line breaks as CRLF.
		var entered []string
		for _, v := range values {
			if v != "" {
				entered = append(entered, strings.ReplaceAll(v, "\r\n", "\n"))
			}
		}
		if len(entered) > f.Limit {
			if f.Limit == 1 {
				f.Issue = "Enter a single value."
			} else {
				f.Issue = fmt.Sprintf("Enter at most %d values.", f.Limit)
			}
		} else if f.InputKind == "selection" && slices.ContainsFunc(entered, func(v string) bool { return !f.HasOption(v) }) {
			f.Issue = "Choose one of the listed options."
		} else if f.Pattern != "" {
			re, err := regexp.Compile(`\A(?:` + f.Pattern + `)\z`)
			if err != nil {
				return nil, fmt.Errorf("validation expression for %s: %w", f.Name, err)
			}
			for _, v := range entered {
				if !re.MatchString(v) {
					f.Issue = "Expected " + strings.ToLower(f.TypeName) + "."
					break
				}
			}
		}
		if !slices.Equal(f.Values, entered) {
			f.Values = entered
			changed = append(changed, *f)
		}
	}
	if recognized != len(form) {
		return nil, errUnknownField
	}
	return changed, nil
}
