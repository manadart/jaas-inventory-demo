package main

import (
	"encoding/xml"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestSchemaTab(t *testing.T) {
	db, err := openInventory("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := routes(db)
	page := httptest.NewRecorder()
	app.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `href="#schema"`) {
		t.Fatal("editor has no schema tab")
	}
	_, section, _ := strings.Cut(page.Body.String(), `id="ddl-heading"`)
	_, after, ok := strings.Cut(section, "<code>")
	ddl, _, end := strings.Cut(after, "</code>")
	if !ok || !end || html.UnescapeString(ddl) != schema {
		t.Fatal("displayed SQL differs from the embedded initialization file")
	}
	if !strings.Contains(page.Body.String(), `src="/schema.svg"`) {
		t.Fatal("schema tab does not reference the diagram")
	}
	image := httptest.NewRecorder()
	app.ServeHTTP(image, httptest.NewRequest(http.MethodGet, "/schema.svg", nil))
	if image.Code != http.StatusOK || !strings.HasPrefix(image.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("diagram response: %d %v", image.Code, image.Header())
	}
	var svg struct {
		XMLName xml.Name `xml:"svg"`
		Edges   []struct {
			Class string `xml:"class,attr"`
			Title string `xml:"title"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal(image.Body.Bytes(), &svg); err != nil {
		t.Fatal(err)
	}
	drawn := make(map[string]bool)
	for _, edge := range svg.Edges {
		if edge.Class == "fk" {
			drawn[edge.Title] = true
		}
	}
	rows, err := db.Query(`SELECT s.name || '.' || fk."from" || ' → ' || fk."table" || '.' || fk."to"
		FROM sqlite_master AS s JOIN pragma_foreign_key_list(s.name) AS fk WHERE s.type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		if !drawn[key] {
			t.Errorf("missing foreign key %s in diagram", key)
		}
		delete(drawn, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(drawn) != 0 {
		t.Errorf("foreign keys only present in the diagram: %v", drawn)
	}
}

func TestSchemaDrivesEditor(t *testing.T) {
	db, err := openInventory("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := routes(db)
	model := "/entities/10000000-0000-4000-8000-000000000001"
	application := "/entities/20000000-0000-4000-8000-000000000001"

	request := func(path string, form url.Values, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if form != nil {
			req = httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d\n%s", req.Method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}

	page := request("/", nil, 200)
	if strings.Count(page, `name="12"`) != 2 || strings.Contains(page, "<legend>Criticality (0-9)</legend>") {
		t.Fatal("model should offer two cost centres")
	}
	_, after, ok := strings.Cut(page, `<select id="field-13-0" name="13"`)
	environment, _, end := strings.Cut(after, "</select>")
	if !ok || !end {
		t.Fatal("model has no Environment dropdown")
	}
	for _, option := range []string{
		`<option value="">Select an option</option>`,
		`<option value="development">development</option>`,
		`<option value="testing">testing</option>`,
		`<option value="staging">staging</option>`,
		`<option value="production" selected>production</option>`,
	} {
		_, environment, ok = strings.Cut(environment, option)
		if !ok {
			t.Fatalf("missing or out-of-order Environment option %s", option)
		}
	}
	page = request(application, nil, 200)
	if !strings.Contains(page, "<legend>Criticality (0-9)</legend>") || strings.Contains(page, "<legend>Cost centre</legend>") || strings.Contains(page, "<legend>Environment</legend>") {
		t.Fatal("application should offer criticality")
	}
	request(application, url.Values{"13": {"testing"}}, 400)
	request(model, url.Values{"13": {"testing"}}, 303)
	request(model, url.Values{"13": {"invalid"}, "4": {"New owner"}}, 422)
	if !strings.Contains(request(model, nil, 200), `<option value="testing" selected>`) {
		t.Fatal("valid selection did not persist across a rejected edit")
	}
	// A choice added to a different field cannot be submitted for Environment.
	if _, err := db.Exec(`INSERT INTO inv_field (id, display_name, field_type_id) VALUES (98, 'Release channel', 6);
		INSERT INTO inv_field_option VALUES (98, 1, 'canary')`); err != nil {
		t.Fatal(err)
	}
	request(model, url.Values{"13": {"canary"}}, 422)
	if _, err := db.Exec(`INSERT INTO inv_field_option VALUES (5, 5, 'preview')`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request(model, nil, 200), `<option value="preview">preview</option>`) {
		t.Fatal("dropdown did not pick up a new configured choice")
	}
	request(model, url.Values{"13": {"preview"}}, 303)
	request(model, url.Values{"13": {""}}, 303)
	if strings.Contains(request(model, nil, 200), `<option value="preview" selected>`) {
		t.Fatal("cleared Environment still selected")
	}
	request(model, url.Values{"11": {"4"}}, 400)
	request(model, url.Values{"4": {"New owner"}, "12": {"001", "002", "003"}}, 422)
	request(model, url.Values{"12": {"12345678901"}}, 422)
	request(application, url.Values{"11": {"10"}}, 422)
	page = request(model, nil, 200)
	if !strings.Contains(page, "Platform engineering") || !strings.Contains(page, "0042") {
		t.Fatal("rejected form changed stored metadata")
	}
	request(model, url.Values{"12": {"001", "002"}}, 303)
	page = request(model, nil, 200)
	if !strings.Contains(page, `value="001"`) || !strings.Contains(page, `value="002"`) {
		t.Fatal("model lost repeated values or leading zeros")
	}
	request(model, url.Values{"12": {"", ""}}, 303)
	if strings.Contains(request(model, nil, 200), `value="001"`) {
		t.Fatal("cleared value still present")
	}
	request("/entities/unknown", nil, 404)

	// A new definition and assignment must take effect in both directions
	// without restarting the server or adding a Go field.
	_, err = db.Exec(`
		INSERT INTO inv_field_type VALUES (99, 'Ticket', 'OPS-[0-9]+', 'text');
		INSERT INTO inv_field VALUES (99, 'Change ticket', 99, NULL);
		INSERT INTO inv_entity_field VALUES (99, 4, 99, 1);`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request(model, nil, 200), "Change ticket") {
		t.Fatal("new model field missing")
	}
	request(model, url.Values{"99": {"xOPS-42"}}, 422)
	request(model, url.Values{"99": {"OPS-42"}}, 303)
	if !strings.Contains(request(model, nil, 200), `value="OPS-42"`) {
		t.Fatal("new model field failed to round-trip")
	}
	page = request("/entities/10000000-0000-4000-8000-000000000002", nil, 200)
	if !strings.Contains(page, "Change ticket") || strings.Contains(page, `value="OPS-42"`) {
		t.Fatal("model field or value has the wrong scope")
	}
	request(application, url.Values{"99": {"OPS-99"}}, 400)
}

func TestReopenInventory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inventory.db")
	db, err := openInventory(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE inv_entity_metadata SET value = 'SRE' WHERE entity_field_id = 4"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openInventory(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow("SELECT value FROM inv_entity_metadata WHERE entity_field_id = 4").Scan(&value); err != nil || value != "SRE" {
		t.Fatalf("reopened owner = %q, err = %v", value, err)
	}
}
