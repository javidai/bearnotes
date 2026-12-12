package main

import (
"archive/zip"
"bytes"
"crypto/hmac"
"crypto/rand"
"crypto/sha256"
"database/sql"
"embed"
"encoding/hex"
"encoding/json"
"fmt"
"io"
"io/fs"
"log"
"net/http"
"os"
"path/filepath"
"regexp"
"sort"
"strconv"
"strings"
"time"

_ "modernc.org/sqlite"
)

//go:embed dist/*
var embeddedDist embed.FS

var (
db         *sql.DB
uploadsDir string
tagRegex   = regexp.MustCompile(`(?:^|\s)#([a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+(?:/[a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+)*)`)
)

type Space struct {
ID         int64  `json:"id"`
Name       string `json:"name"`
Icon       string `json:"icon"`
IsPersonal bool   `json:"is_personal"`
SortOrder  int    `json:"sort_order"`
}

type Page struct {
ID          int64    `json:"id"`
SpaceID     int64    `json:"space_id"`
ParentID    *int64   `json:"parent_id"`
Title       string   `json:"title"`
Content     string   `json:"content"`
Status      string   `json:"status"`
StartDate   string   `json:"start_date"`
DueDate     string   `json:"due_date"`
Verified    bool     `json:"verified"`
Pinned      bool     `json:"pinned"`
Locked      bool     `json:"locked"`
Tags        []string `json:"tags"`
Attachments string   `json:"attachments_text"`
UpdatedAt   string   `json:"updated_at"`
}

type APIKey struct {
ID        int64  `json:"id"`
Name      string `json:"name"`
KeyPrefix string `json:"key_prefix"`
CreatedAt string `json:"created_at"`
}

type Callback struct {
ID        int64  `json:"id"`
Name      string `json:"name"`
Event     string `json:"event"`
TargetURL string `json:"target_url"`
Secret    string `json:"secret"`
Enabled   bool   `json:"enabled"`
CreatedAt string `json:"created_at"`
}

type CallbackLog struct {
ID         int64  `json:"id"`
CallbackID int64  `json:"callback_id"`
Event      string `json:"event"`
StatusCode int    `json:"status_code"`
Response   string `json:"response"`
CreatedAt  string `json:"created_at"`
}

func main() {
dbPath := os.Getenv("DB_PATH")
if dbPath == "" {
dbPath = "./data/bearnotes.db"
}
uploadsDir = os.Getenv("UPLOADS_DIR")
if uploadsDir == "" {
uploadsDir = "./data/uploads"
}
_ = os.MkdirAll(uploadsDir, 0o755)

initDB(dbPath)
defer db.Close()

mux := http.NewServeMux()

// Espacios y ajustes
mux.HandleFunc("GET /api/spaces", apiKeyMiddleware(handleListSpaces))
mux.HandleFunc("POST /api/spaces", apiKeyMiddleware(handleCreateSpace))
mux.HandleFunc("PUT /api/spaces/{id}", apiKeyMiddleware(handleUpdateSpace))
mux.HandleFunc("DELETE /api/spaces/{id}", apiKeyMiddleware(handleDeleteSpace))
mux.HandleFunc("GET /api/settings", apiKeyMiddleware(handleGetSettings))
mux.HandleFunc("PUT /api/settings", apiKeyMiddleware(handleUpdateSettings))
mux.HandleFunc("GET /api/pasit", apiKeyMiddleware(handleGetPasit))
mux.HandleFunc("PUT /api/pasit", apiKeyMiddleware(handleUpdatePasit))
mux.HandleFunc("GET /api/templates", apiKeyMiddleware(handleGetTemplates))
mux.HandleFunc("PUT /api/templates", apiKeyMiddleware(handleUpdateTemplates))

// Páginas / documentos (con jerarquía, mover y copiar entre espacios)
mux.HandleFunc("GET /api/pages", apiKeyMiddleware(handleListPages))
mux.HandleFunc("POST /api/pages", apiKeyMiddleware(handleCreatePage))
mux.HandleFunc("PUT /api/pages/{id}", apiKeyMiddleware(handleUpdatePage))
mux.HandleFunc("POST /api/pages/{id}/copy", apiKeyMiddleware(handleCopyPage))
mux.HandleFunc("DELETE /api/pages/{id}", apiKeyMiddleware(handleDeletePage))

// Callbacks y logs
mux.HandleFunc("GET /api/callbacks", apiKeyMiddleware(handleListCallbacks))
mux.HandleFunc("POST /api/callbacks", apiKeyMiddleware(handleCreateCallback))
mux.HandleFunc("PUT /api/callbacks/{id}", apiKeyMiddleware(handleUpdateCallback))
mux.HandleFunc("DELETE /api/callbacks/{id}", apiKeyMiddleware(handleDeleteCallback))
mux.HandleFunc("POST /api/callbacks/{id}/test", apiKeyMiddleware(handleTestCallback))
mux.HandleFunc("GET /api/callback-logs", apiKeyMiddleware(handleListCallbackLogs))

// Archivos / importación / exportación
mux.HandleFunc("POST /api/upload", apiKeyMiddleware(handleUploadFile))
mux.HandleFunc("GET /api/uploads/{filename}", handleServeUpload)
mux.HandleFunc("GET /api/export/zip", apiKeyMiddleware(handleExportZip))

// API Keys
mux.HandleFunc("GET /api/keys", apiKeyMiddleware(handleListKeys))
mux.HandleFunc("POST /api/keys", apiKeyMiddleware(handleCreateKey))
mux.HandleFunc("DELETE /api/keys/{id}", apiKeyMiddleware(handleDeleteKey))

// Frontend Vue embebido
distFS, err := fs.Sub(embeddedDist, "dist")
if err != nil {
log.Fatal(err)
}
rawFileServer := http.FileServer(http.FS(distFS))
    fileServer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
            w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
            w.Header().Set("Pragma", "no-cache")
            w.Header().Set("Expires", "0")
        }
        rawFileServer.ServeHTTP(w, r)
    })
mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
path := strings.TrimPrefix(r.URL.Path, "/")
if path != "" {
if _, err := fs.Stat(distFS, path); err == nil {
fileServer.ServeHTTP(w, r)
return
}
}
r.URL.Path = "/"
fileServer.ServeHTTP(w, r)
})

log.Println("BearNotes escuchando en :8080")
log.Fatal(http.ListenAndServe(":8080", mux))
}

func initDB(path string) {
var err error
db, err = sql.Open("sqlite", path)
if err != nil {
log.Fatal(err)
}

schema := `
PRAGMA journal_mode=WAL;

CREATE TABLE IF NOT EXISTS spaces (
id INTEGER PRIMARY KEY AUTOINCREMENT,
name TEXT NOT NULL,
icon TEXT NOT NULL DEFAULT '📁',
is_personal INTEGER NOT NULL DEFAULT 0,
sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS settings (
key TEXT PRIMARY KEY,
value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS pages (
id INTEGER PRIMARY KEY AUTOINCREMENT,
space_id INTEGER NOT NULL DEFAULT 1,
parent_id INTEGER,
title TEXT NOT NULL DEFAULT '',
content TEXT NOT NULL DEFAULT '',
status TEXT NOT NULL DEFAULT 'todo',
start_date TEXT NOT NULL DEFAULT '',
due_date TEXT NOT NULL DEFAULT '',
verified INTEGER NOT NULL DEFAULT 0,
pinned INTEGER NOT NULL DEFAULT 0,
locked INTEGER NOT NULL DEFAULT 0,
tags TEXT NOT NULL DEFAULT '[]',
attachments_text TEXT NOT NULL DEFAULT '',
updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS api_keys (
id INTEGER PRIMARY KEY AUTOINCREMENT,
name TEXT NOT NULL,
key_prefix TEXT NOT NULL,
key_hash TEXT NOT NULL DEFAULT '',
created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS callbacks (
id INTEGER PRIMARY KEY AUTOINCREMENT,
name TEXT NOT NULL,
event TEXT NOT NULL,
target_url TEXT NOT NULL,
secret TEXT NOT NULL DEFAULT '',
enabled INTEGER NOT NULL DEFAULT 1,
created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS callback_logs (
id INTEGER PRIMARY KEY AUTOINCREMENT,
callback_id INTEGER NOT NULL,
event TEXT NOT NULL,
status_code INTEGER NOT NULL DEFAULT 0,
response TEXT NOT NULL DEFAULT '',
created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE VIRTUAL TABLE IF NOT EXISTS pages_fts USING fts5(
title, content, tags, attachments_text, content='pages', content_rowid='id'
);

CREATE TRIGGER IF NOT EXISTS pages_ai AFTER INSERT ON pages BEGIN
INSERT INTO pages_fts(rowid, title, content, tags, attachments_text)
VALUES (new.id, new.title, new.content, new.tags, new.attachments_text);
END;

CREATE TRIGGER IF NOT EXISTS pages_ad AFTER DELETE ON pages BEGIN
INSERT INTO pages_fts(pages_fts, rowid, title, content, tags, attachments_text)
VALUES ('delete', old.id, old.title, old.content, old.tags, old.attachments_text);
END;

CREATE TRIGGER IF NOT EXISTS pages_au AFTER UPDATE ON pages BEGIN
INSERT INTO pages_fts(pages_fts, rowid, title, content, tags, attachments_text)
VALUES ('delete', old.id, old.title, old.content, old.tags, old.attachments_text);
INSERT INTO pages_fts(rowid, title, content, tags, attachments_text)
VALUES (new.id, new.title, new.content, new.tags, new.attachments_text);
END;
`
if _, err := db.Exec(schema); err != nil {
log.Fatal(err)
}

_, _ = db.Exec(`ALTER TABLE api_keys ADD COLUMN key_hash TEXT NOT NULL DEFAULT ''`)

var spaceCount int
_ = db.QueryRow("SELECT COUNT(*) FROM spaces").Scan(&spaceCount)
if spaceCount == 0 {
_, _ = db.Exec("INSERT INTO spaces (name, icon, is_personal, sort_order) VALUES ('General', '📚', 0, 1)")
_, _ = db.Exec("INSERT INTO spaces (name, icon, is_personal, sort_order) VALUES ('Personal Space', '🔒', 1, 2)")
}

_, _ = db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('announcement', '')`)

_, _ = db.Exec(`ALTER TABLE pages ADD COLUMN start_date TEXT NOT NULL DEFAULT ''`)

var pageCount int
_ = db.QueryRow("SELECT COUNT(*) FROM pages").Scan(&pageCount)
if pageCount == 0 {
today := time.Now().Format("2006-01-02")
p1Content := "# Espacio de trabajo BearNotes\n\nBienvenido a tu entorno tipo **Docmost** autohospedado.\n\n- El carácter `/` se escribe tal cual en rutas (como `/srv/DOCKERS`) o etiquetas.\n- Usa `Ctrl+Z` / `Ctrl+Y` para deshacer/rehacer y `Ctrl+S` para guardar.\n- Pega imágenes con `Ctrl+V`, arrastra páginas con `⠿` y copia o mueve páginas entre espacios.\n- Configura **Callbacks** para disparar webhooks en eventos de páginas o espacios.\n\n#docmost/inicio #homelab"
tags1, _ := json.Marshal(extractTags(p1Content))
_, _ = db.Exec(`INSERT INTO pages (space_id, parent_id, title, content, status, due_date, verified, pinned, tags)
VALUES (1, NULL, 'Espacio de trabajo BearNotes', ?, 'doing', ?, 1, 1, ?)`,
p1Content, today, string(tags1))

p2Content := "# Notas privadas\n\nEspacio personal para apuntes rápidos, ideas y recordatorios.\n\n#personal/notas"
tags2, _ := json.Marshal(extractTags(p2Content))
_, _ = db.Exec(`INSERT INTO pages (space_id, parent_id, title, content, status, due_date, verified, pinned, tags)
VALUES (2, NULL, 'Notas privadas', ?, 'todo', ?, 0, 0, ?)`,
p2Content, today, string(tags2))
}
}

func dispatchCallbacks(event string, payload any) {
rows, err := db.Query("SELECT id, name, event, target_url, secret, enabled FROM callbacks WHERE enabled=1 AND (event=? OR event='*')", event)
if err != nil {
return
}
var cbs []Callback
for rows.Next() {
var cb Callback
var en int
if err := rows.Scan(&cb.ID, &cb.Name, &cb.Event, &cb.TargetURL, &cb.Secret, &en); err == nil {
cb.Enabled = en == 1
cbs = append(cbs, cb)
}
}
rows.Close()

for _, cb := range cbs {
go executeSingleCallback(cb, event, payload)
}
}

func executeSingleCallback(cb Callback, event string, payload any) {
envelope := map[string]any{
"event":     event,
"callback":  cb.Name,
"timestamp": time.Now().UTC().Format(time.RFC3339),
"data":      payload,
}
rawBody, _ := json.Marshal(envelope)

statusCode := 0
respText := ""

if strings.HasPrefix(strings.ToLower(strings.TrimSpace(cb.TargetURL)), "http://") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(cb.TargetURL)), "https://") {
req, err := http.NewRequest(http.MethodPost, cb.TargetURL, bytes.NewReader(rawBody))
if err != nil {
respText = "Error construyendo petición: " + err.Error()
} else {
req.Header.Set("Content-Type", "application/json")
req.Header.Set("X-BearNotes-Event", event)
if cb.Secret != "" {
mac := hmac.New(sha256.New, []byte(cb.Secret))
mac.Write(rawBody)
req.Header.Set("X-BearNotes-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}
client := &http.Client{Timeout: 6 * time.Second}
resp, err := client.Do(req)
if err != nil {
respText = "Error HTTP: " + err.Error()
} else {
defer resp.Body.Close()
statusCode = resp.StatusCode
b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
respText = string(b)
if respText == "" {
respText = http.StatusText(resp.StatusCode)
}
}
}
} else {
statusCode = 200
respText = "Callback interno ejecutado: " + string(rawBody)
if len(respText) > 512 {
respText = respText[:512]
}
}

_, _ = db.Exec("INSERT INTO callback_logs (callback_id, event, status_code, response) VALUES (?, ?, ?, ?)",
cb.ID, event, statusCode, respText)
_, _ = db.Exec("DELETE FROM callback_logs WHERE id NOT IN (SELECT id FROM callback_logs ORDER BY id DESC LIMIT 100)")
}

func hashAPIKey(plain string) string {
sum := sha256.Sum256([]byte(plain))
return hex.EncodeToString(sum[:])
}

func apiKeyMiddleware(next http.HandlerFunc) http.HandlerFunc {
return func(w http.ResponseWriter, r *http.Request) {
key := strings.TrimSpace(r.Header.Get("X-API-Key"))
if key == "" {
auth := strings.TrimSpace(r.Header.Get("Authorization"))
if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
cand := strings.TrimSpace(auth[7:])
if strings.HasPrefix(cand, "bn_") {
key = cand
}
}
}

if key != "" {
h := hashAPIKey(key)
var count int
_ = db.QueryRow("SELECT COUNT(*) FROM api_keys WHERE key_hash=?", h).Scan(&count)
if count == 0 {
http.Error(w, "API Key inválida o revocada", http.StatusUnauthorized)
return
}
}
next(w, r)
}
}

func extractTitle(content string) string {
for _, line := range strings.Split(content, "\n") {
trimmed := strings.TrimSpace(line)
if trimmed != "" {
return strings.TrimLeft(trimmed, "# ")
}
}
return "Página sin título"
}

func extractTags(content string) []string {
clean := regexp.MustCompile("(?s)```.*?```").ReplaceAllString(content, "")
matches := tagRegex.FindAllStringSubmatch(clean, -1)
seen := make(map[string]bool)
var tags []string
for _, m := range matches {
t := strings.ToLower(m[1])
if !seen[t] {
seen[t] = true
tags = append(tags, t)
}
}
sort.Strings(tags)
if tags == nil {
return []string{}
}
return tags
}

func extractPlainTextFromUpload(name string, data []byte) string {
ext := strings.ToLower(filepath.Ext(name))
switch ext {
case ".md", ".txt", ".csv", ".json", ".log", ".yaml", ".yml":
return string(data)
default:
var b strings.Builder
var run strings.Builder
for _, ch := range string(data) {
if (ch >= 32 && ch <= 126) || ch == '\n' || ch == '\r' || ch == '\t' || (ch >= 160 && ch <= 255) {
run.WriteRune(ch)
} else {
if run.Len() >= 4 {
b.WriteString(run.String())
b.WriteString(" ")
}
run.Reset()
}
}
if run.Len() >= 4 {
b.WriteString(run.String())
}
out := b.String()
if len(out) > 4000 {
out = out[:4000]
}
return out
}
}

func handleListSpaces(w http.ResponseWriter, r *http.Request) {
rows, err := db.Query("SELECT id, name, icon, is_personal, sort_order FROM spaces ORDER BY sort_order ASC, id ASC")
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

list := []Space{}
for rows.Next() {
var s Space
var pers int
if err := rows.Scan(&s.ID, &s.Name, &s.Icon, &pers, &s.SortOrder); err == nil {
s.IsPersonal = pers == 1
list = append(list, s)
}
}
writeJSON(w, list)
}

func handleCreateSpace(w http.ResponseWriter, r *http.Request) {
var body struct {
Name       string `json:"name"`
Icon       string `json:"icon"`
IsPersonal bool   `json:"is_personal"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
http.Error(w, "Nombre de espacio obligatorio", http.StatusBadRequest)
return
}
icon := strings.TrimSpace(body.Icon)
if icon == "" {
icon = "📁"
}
pers := 0
if body.IsPersonal {
pers = 1
}
res, err := db.Exec("INSERT INTO spaces (name, icon, is_personal, sort_order) VALUES (?, ?, ?, 50)",
strings.TrimSpace(body.Name), icon, pers)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
id, _ := res.LastInsertId()
sp := Space{ID: id, Name: strings.TrimSpace(body.Name), Icon: icon, IsPersonal: body.IsPersonal, SortOrder: 50}
dispatchCallbacks("space.created", sp)
writeJSON(w, sp)
}

func handleUpdateSpace(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var body struct {
Name string `json:"name"`
Icon string `json:"icon"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
http.Error(w, "Bad request", http.StatusBadRequest)
return
}

var curName, curIcon string
var pers, sortOrder int
err = db.QueryRow("SELECT name, icon, is_personal, sort_order FROM spaces WHERE id=?", id).
Scan(&curName, &curIcon, &pers, &sortOrder)
if err != nil {
http.Error(w, "Espacio no encontrado", http.StatusNotFound)
return
}

name := strings.TrimSpace(body.Name)
if name == "" {
name = curName
}
icon := strings.TrimSpace(body.Icon)
if icon == "" {
icon = curIcon
}

_, err = db.Exec("UPDATE spaces SET name=?, icon=? WHERE id=?", name, icon, id)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
writeJSON(w, Space{ID: id, Name: name, Icon: icon, IsPersonal: pers == 1, SortOrder: sortOrder})
}

func handleDeleteSpace(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var totalSpaces int
_ = db.QueryRow("SELECT COUNT(*) FROM spaces").Scan(&totalSpaces)
if totalSpaces <= 1 {
http.Error(w, "Debe quedar al menos un espacio", http.StatusBadRequest)
return
}

var fallbackID int64
err = db.QueryRow("SELECT id FROM spaces WHERE id<>? ORDER BY sort_order ASC, id ASC LIMIT 1", id).Scan(&fallbackID)
if err == nil && fallbackID > 0 {
_, _ = db.Exec("UPDATE pages SET space_id=?, parent_id=NULL WHERE space_id=?", fallbackID, id)
}

_, err = db.Exec("DELETE FROM spaces WHERE id=?", id)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
w.WriteHeader(http.StatusNoContent)
}

func handleGetSettings(w http.ResponseWriter, r *http.Request) {
var announcement string
_ = db.QueryRow("SELECT value FROM settings WHERE key='announcement'").Scan(&announcement)
writeJSON(w, map[string]string{"announcement": announcement})
}

func handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
var body struct {
Announcement string `json:"announcement"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
http.Error(w, "Bad request", http.StatusBadRequest)
return
}
_, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('announcement', ?)
ON CONFLICT(key) DO UPDATE SET value=excluded.value`, body.Announcement)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
writeJSON(w, map[string]string{"announcement": body.Announcement})
}

func handleGetTemplates(w http.ResponseWriter, r *http.Request) {
var rawQuick, rawBase string
_ = db.QueryRow("SELECT value FROM settings WHERE key='quick_templates'").Scan(&rawQuick)
_ = db.QueryRow("SELECT value FROM settings WHERE key='base_quick_templates'").Scan(&rawBase)

var quickParsed any
var baseParsed any
hasQuick := false
hasBase := false

if strings.TrimSpace(rawQuick) != "" {
if err := json.Unmarshal([]byte(rawQuick), &quickParsed); err == nil && quickParsed != nil {
hasQuick = true
}
}
if strings.TrimSpace(rawBase) != "" {
if err := json.Unmarshal([]byte(rawBase), &baseParsed); err == nil && baseParsed != nil {
hasBase = true
}
}

writeJSON(w, map[string]any{
"has_quick": hasQuick,
"has_base":  hasBase,
"quick":     quickParsed,
"base":      baseParsed,
})
}

func handleUpdateTemplates(w http.ResponseWriter, r *http.Request) {
var body struct {
Quick any `json:"quick"`
Base  any `json:"base"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
http.Error(w, "Bad request", http.StatusBadRequest)
return
}
if body.Quick != nil {
bQuick, err := json.Marshal(body.Quick)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('quick_templates', ?)
ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(bQuick)); err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
}
if body.Base != nil {
bBase, err := json.Marshal(body.Base)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ('base_quick_templates', ?)
ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(bBase)); err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
}
handleGetTemplates(w, r)
}

func handleGetPasit(w http.ResponseWriter, r *http.Request) {
	var raw string
	_ = db.QueryRow("SELECT value FROM settings WHERE key='pasit_notes'").Scan(&raw)
	if strings.TrimSpace(raw) == "" {
		raw = "[]"
	}
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		parsed = []any{}
	}
	writeJSON(w, map[string]any{"notes": parsed})
}

func handleUpdatePasit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Notes any `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}
	if body.Notes == nil {
		body.Notes = []any{}
	}
	b, err := json.Marshal(body.Notes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_, err = db.Exec(`INSERT INTO settings (key, value) VALUES ('pasit_notes', ?)
	ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(b))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"notes": body.Notes})
}

func handleListPages(w http.ResponseWriter, r *http.Request) {
q := strings.TrimSpace(r.URL.Query().Get("q"))
spaceParam := strings.TrimSpace(r.URL.Query().Get("space_id"))
tag := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("tag")))

var rows *sql.Rows
var err error

if q != "" {
terms := strings.Fields(q)
for i, t := range terms {
terms[i] = strings.ReplaceAll(t, `"`, "") + "*"
}
ftsQuery := strings.Join(terms, " ")
rows, err = db.Query(`
SELECT p.id, p.space_id, p.parent_id, p.title, p.content, p.status, p.start_date, p.due_date, p.verified, p.pinned, p.locked, p.tags, p.attachments_text, p.updated_at
FROM pages p
JOIN pages_fts f ON p.id = f.rowid
WHERE pages_fts MATCH ?
ORDER BY p.pinned DESC, p.updated_at DESC
`, ftsQuery)
} else {
rows, err = db.Query(`
SELECT id, space_id, parent_id, title, content, status, start_date, due_date, verified, pinned, locked, tags, attachments_text, updated_at
FROM pages
ORDER BY pinned DESC, updated_at DESC
`)
}
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

pages := []Page{}
for rows.Next() {
var p Page
var parentNull sql.NullInt64
var verInt, pinInt, lockInt int
var tagsRaw string
if err := rows.Scan(&p.ID, &p.SpaceID, &parentNull, &p.Title, &p.Content, &p.Status, &p.StartDate, &p.DueDate, &verInt, &pinInt, &lockInt, &tagsRaw, &p.Attachments, &p.UpdatedAt); err != nil {
continue
}
if parentNull.Valid {
val := parentNull.Int64
p.ParentID = &val
}
p.Verified = verInt == 1
p.Pinned = pinInt == 1
p.Locked = lockInt == 1
_ = json.Unmarshal([]byte(tagsRaw), &p.Tags)
if p.Tags == nil {
p.Tags = []string{}
}
if p.Status == "" {
p.Status = "todo"
}

if spaceParam != "" && spaceParam != "all" {
sid, err := strconv.ParseInt(spaceParam, 10, 64)
if err == nil && p.SpaceID != sid {
continue
}
}

if tag != "" {
matched := false
for _, t := range p.Tags {
if t == tag || strings.HasPrefix(t, tag+"/") {
matched = true
break
}
}
if !matched {
continue
}
}
pages = append(pages, p)
}
writeJSON(w, pages)
}

func handleCreatePage(w http.ResponseWriter, r *http.Request) {
var body struct {
SpaceID  int64  `json:"space_id"`
ParentID *int64 `json:"parent_id"`
Content   string `json:"content"`
Status    string `json:"status"`
StartDate string `json:"start_date"`
DueDate   string `json:"due_date"`
}
_ = json.NewDecoder(r.Body).Decode(&body)
if body.SpaceID == 0 {
body.SpaceID = 1
}
if strings.TrimSpace(body.Content) == "" {
body.Content = "# Nueva página\n\n"
}
if body.Status == "" {
body.Status = "todo"
}
if body.StartDate == "" {
body.StartDate = body.DueDate
}
if body.DueDate == "" {
body.DueDate = time.Now().Format("2006-01-02")
}
if body.StartDate == "" {
body.StartDate = body.DueDate
}
title := extractTitle(body.Content)
tags := extractTags(body.Content)
tagsJSON, _ := json.Marshal(tags)

var parentVal any
if body.ParentID != nil && *body.ParentID > 0 {
parentVal = *body.ParentID
}

res, err := db.Exec(`INSERT INTO pages (space_id, parent_id, title, content, status, start_date, due_date, verified, pinned, locked, tags, attachments_text, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, 0, ?, '', CURRENT_TIMESTAMP)`,
body.SpaceID, parentVal, title, body.Content, body.Status, body.StartDate, body.DueDate, string(tagsJSON))
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
id, _ := res.LastInsertId()

var outParent *int64
if parentVal != nil {
v := parentVal.(int64)
outParent = &v
}

created := Page{
ID:        id,
SpaceID:   body.SpaceID,
ParentID:  outParent,
Title:     title,
Content:   body.Content,
Status:    body.Status,
StartDate: body.StartDate,
DueDate:   body.DueDate,
Verified:  false,
Pinned:    false,
Tags:      tags,
UpdatedAt: time.Now().UTC().Format("2006-01-02 15:04:05"),
}
dispatchCallbacks("page.created", created)
writeJSON(w, created)
}

func handleUpdatePage(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var body struct {
SpaceID     *int64 `json:"space_id"`
ParentID    *int64 `json:"parent_id"`
ClearParent bool   `json:"clear_parent"`
Content     string `json:"content"`
Status      string `json:"status"`
StartDate   string `json:"start_date"`
DueDate     string `json:"due_date"`
Verified    bool   `json:"verified"`
Pinned      bool   `json:"pinned"`
Locked      *bool  `json:"locked"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
http.Error(w, "Bad request", http.StatusBadRequest)
return
}

var curSpace int64
var curParent sql.NullInt64
var curLocked int
var curContent, curStatus, curStart, curDue, curAtt string
_ = db.QueryRow("SELECT space_id, parent_id, content, status, start_date, due_date, locked, attachments_text FROM pages WHERE id=?", id).
Scan(&curSpace, &curParent, &curContent, &curStatus, &curStart, &curDue, &curLocked, &curAtt)

spaceID := curSpace
movedSpace := false
if body.SpaceID != nil && *body.SpaceID > 0 && *body.SpaceID != curSpace {
spaceID = *body.SpaceID
movedSpace = true
}

content := body.Content
if content == "" && curContent != "" && !strings.Contains(r.URL.RawQuery, "allow_empty") {
content = curContent
}

var parentVal any
var outParent *int64
if body.ClearParent || movedSpace {
parentVal = nil
outParent = nil
} else if body.ParentID != nil && *body.ParentID > 0 && *body.ParentID != id {
parentVal = *body.ParentID
v := *body.ParentID
outParent = &v
} else if curParent.Valid {
parentVal = curParent.Int64
v := curParent.Int64
outParent = &v
}

status := body.Status
if status == "" {
status = curStatus
}
startDate := body.StartDate
if startDate == "" {
startDate = curStart
}
dueDate := body.DueDate
if dueDate == "" {
dueDate = curDue
}

title := extractTitle(content)
tags := extractTags(content)
tagsJSON, _ := json.Marshal(tags)
verInt := 0
if body.Verified {
verInt = 1
}
pinInt := 0
if body.Pinned {
pinInt = 1
}
lockInt := curLocked
if body.Locked != nil {
if *body.Locked {
lockInt = 1
} else {
lockInt = 0
}
}

_, err = db.Exec(`UPDATE pages
SET space_id=?, parent_id=?, title=?, content=?, status=?, start_date=?, due_date=?, verified=?, pinned=?, locked=?, tags=?, updated_at=CURRENT_TIMESTAMP
WHERE id=?`,
spaceID, parentVal, title, content, status, startDate, dueDate, verInt, pinInt, lockInt, string(tagsJSON), id)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}

updated := Page{
ID:          id,
SpaceID:     spaceID,
ParentID:    outParent,
Title:       title,
Content:     content,
Status:      status,
StartDate:   startDate,
DueDate:     dueDate,
Verified:    body.Verified,
Locked:      lockInt == 1,
Pinned:      body.Pinned,
Tags:        tags,
Attachments: curAtt,
UpdatedAt:   time.Now().UTC().Format("2006-01-02 15:04:05"),
}
if movedSpace {
dispatchCallbacks("page.moved", map[string]any{"from_space_id": curSpace, "page": updated})
} else {
dispatchCallbacks("page.updated", updated)
}
go cleanupOrphanUploads()
	writeJSON(w, updated)
}

func handleCopyPage(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var body struct {
TargetSpaceID int64 `json:"target_space_id"`
}
_ = json.NewDecoder(r.Body).Decode(&body)

var orig Page
var tagsRaw string
err = db.QueryRow("SELECT space_id, title, content, status, start_date, due_date, verified, pinned, tags, attachments_text FROM pages WHERE id=?", id).
Scan(&orig.SpaceID, &orig.Title, &orig.Content, &orig.Status, &orig.StartDate, &orig.DueDate, &orig.Verified, &orig.Pinned, &tagsRaw, &orig.Attachments)
if err != nil {
http.Error(w, "Página no encontrada", http.StatusNotFound)
return
}

targetSpace := body.TargetSpaceID
if targetSpace == 0 {
targetSpace = orig.SpaceID
}

res, err := db.Exec(`INSERT INTO pages (space_id, parent_id, title, content, status, start_date, due_date, verified, pinned, tags, attachments_text, updated_at)
VALUES (?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
targetSpace, orig.Title, orig.Content, orig.Status, orig.StartDate, orig.DueDate, boolToInt(orig.Verified), boolToInt(orig.Pinned), tagsRaw, orig.Attachments)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
newID, _ := res.LastInsertId()
var tags []string
_ = json.Unmarshal([]byte(tagsRaw), &tags)
if tags == nil {
tags = []string{}
}

copied := Page{
ID:          newID,
SpaceID:     targetSpace,
ParentID:    nil,
Title:       orig.Title,
Content:     orig.Content,
Status:      orig.Status,
StartDate:   orig.StartDate,
DueDate:     orig.DueDate,
Verified:    orig.Verified,
Pinned:      orig.Pinned,
Tags:        tags,
Attachments: orig.Attachments,
UpdatedAt:   time.Now().UTC().Format("2006-01-02 15:04:05"),
}
dispatchCallbacks("page.copied", map[string]any{"source_page_id": id, "copied_page": copied})
writeJSON(w, copied)
}

func boolToInt(b bool) int {
if b {
return 1
}
return 0
}

func collectDescendantPageIDs(rootID int64) ([]int64, bool, error) {
    allIDs := []int64{rootID}
    seen := map[int64]bool{rootID: true}
    queue := []int64{rootID}
    hasLocked := false

    var rootLocked int
    if err := db.QueryRow("SELECT COALESCE(locked, 0) FROM pages WHERE id=?", rootID).Scan(&rootLocked); err == nil && rootLocked == 1 {
        hasLocked = true
    }

    for len(queue) > 0 {
        cur := queue[0]
        queue = queue[1:]
        rows, err := db.Query("SELECT id, COALESCE(locked, 0) FROM pages WHERE parent_id=?", cur)
        if err != nil {
            return nil, hasLocked, err
        }
        for rows.Next() {
            var childID int64
            var childLocked int
            if err := rows.Scan(&childID, &childLocked); err == nil && !seen[childID] {
                seen[childID] = true
                allIDs = append(allIDs, childID)
                queue = append(queue, childID)
                if childLocked == 1 {
                    hasLocked = true
                }
            }
        }
        rows.Close()
    }
    return allIDs, hasLocked, nil
}

func handleDeletePage(w http.ResponseWriter, r *http.Request) {
    id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
    if err != nil {
        http.Error(w, "ID invalido", http.StatusBadRequest)
        return
    }
    idsToDelete, hasLocked, err := collectDescendantPageIDs(id)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    if hasLocked {
        http.Error(w, "El nodo o alguno de sus descendientes tiene el candado cerrado", http.StatusLocked)
        return
    }
    for i := len(idsToDelete) - 1; i >= 0; i-- {
        if _, err := db.Exec("DELETE FROM pages WHERE id=?", idsToDelete[i]); err != nil {
            http.Error(w, err.Error(), http.StatusInternalServerError)
            return
        }
    }
    go cleanupOrphanUploads()
    for _, delID := range idsToDelete {
        dispatchCallbacks("page.deleted", map[string]any{"id": delID})
    }
    w.WriteHeader(http.StatusNoContent)
}

func handleListCallbacks(w http.ResponseWriter, r *http.Request) {
rows, err := db.Query("SELECT id, name, event, target_url, secret, enabled, created_at FROM callbacks ORDER BY id DESC")
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

list := []Callback{}
for rows.Next() {
var cb Callback
var en int
if err := rows.Scan(&cb.ID, &cb.Name, &cb.Event, &cb.TargetURL, &cb.Secret, &en, &cb.CreatedAt); err == nil {
cb.Enabled = en == 1
list = append(list, cb)
}
}
writeJSON(w, list)
}

func handleCreateCallback(w http.ResponseWriter, r *http.Request) {
var body struct {
Name      string `json:"name"`
Event     string `json:"event"`
TargetURL string `json:"target_url"`
Secret    string `json:"secret"`
Enabled   bool   `json:"enabled"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
http.Error(w, "Nombre de callback obligatorio", http.StatusBadRequest)
return
}
ev := strings.TrimSpace(body.Event)
if ev == "" {
ev = "page.updated"
}
target := strings.TrimSpace(body.TargetURL)
if target == "" {
target = "internal://log"
}
res, err := db.Exec("INSERT INTO callbacks (name, event, target_url, secret, enabled) VALUES (?, ?, ?, ?, ?)",
strings.TrimSpace(body.Name), ev, target, strings.TrimSpace(body.Secret), boolToInt(body.Enabled))
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
id, _ := res.LastInsertId()
writeJSON(w, Callback{
ID: id, Name: strings.TrimSpace(body.Name), Event: ev, TargetURL: target,
Secret: strings.TrimSpace(body.Secret), Enabled: body.Enabled, CreatedAt: time.Now().UTC().Format("2006-01-02 15:04:05"),
})
}

func handleUpdateCallback(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var body struct {
Enabled bool `json:"enabled"`
}
if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
http.Error(w, "Bad request", http.StatusBadRequest)
return
}
_, err = db.Exec("UPDATE callbacks SET enabled=? WHERE id=?", boolToInt(body.Enabled), id)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
writeJSON(w, map[string]any{"id": id, "enabled": body.Enabled})
}

func handleDeleteCallback(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
_, _ = db.Exec("DELETE FROM callbacks WHERE id=?", id)
_, _ = db.Exec("DELETE FROM callback_logs WHERE callback_id=?", id)
w.WriteHeader(http.StatusNoContent)
}

func handleTestCallback(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
var cb Callback
var en int
err = db.QueryRow("SELECT id, name, event, target_url, secret, enabled, created_at FROM callbacks WHERE id=?", id).
Scan(&cb.ID, &cb.Name, &cb.Event, &cb.TargetURL, &cb.Secret, &en, &cb.CreatedAt)
if err != nil {
http.Error(w, "Callback no encontrado", http.StatusNotFound)
return
}
cb.Enabled = en == 1
executeSingleCallback(cb, "callback.test", map[string]any{"message": "Prueba manual desde BearNotes"})
writeJSON(w, map[string]string{"status": "ok"})
}

func handleListCallbackLogs(w http.ResponseWriter, r *http.Request) {
rows, err := db.Query("SELECT id, callback_id, event, status_code, response, created_at FROM callback_logs ORDER BY id DESC LIMIT 30")
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

logs := []CallbackLog{}
for rows.Next() {
var l CallbackLog
if err := rows.Scan(&l.ID, &l.CallbackID, &l.Event, &l.StatusCode, &l.Response, &l.CreatedAt); err == nil {
logs = append(logs, l)
}
}
writeJSON(w, logs)
}

func cleanupOrphanUploads() {
	if uploadsDir == "" || db == nil {
		return
	}
	entries, err := os.ReadDir(uploadsDir)
	if err != nil || len(entries) == 0 {
		return
	}

	rows, err := db.Query("SELECT COALESCE(content, ''), COALESCE(attachments_text, '') FROM pages")
	if err != nil {
		return
	}
	defer rows.Close()

	var b strings.Builder
	for rows.Next() {
		var c, a string
		if err := rows.Scan(&c, &a); err == nil {
			b.WriteString(c)
			b.WriteString("\n")
			b.WriteString(a)
			b.WriteString("\n")
		}
	}
	raw := b.String()
	decoded := strings.ReplaceAll(raw, "%20", " ")

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fname := entry.Name()
		if fname == "" || strings.HasPrefix(fname, ".") {
			continue
		}
		encName := strings.ReplaceAll(fname, " ", "%20")
		inUse := strings.Contains(raw, fname) ||
			strings.Contains(raw, encName) ||
			strings.Contains(decoded, fname) ||
			strings.Contains(decoded, "/api/uploads/"+fname) ||
			strings.Contains(raw, "/api/uploads/"+encName)
		if !inUse {
			_ = os.Remove(filepath.Join(uploadsDir, fname))
		}
	}
}

func handleUploadFile(w http.ResponseWriter, r *http.Request) {
if err := r.ParseMultipartForm(32 << 20); err != nil {
http.Error(w, "Archivo demasiado grande o inválido", http.StatusBadRequest)
return
}
file, header, err := r.FormFile("file")
if err != nil {
http.Error(w, "Falta campo file", http.StatusBadRequest)
return
}
defer file.Close()

data, err := io.ReadAll(file)
if err != nil {
http.Error(w, "Error leyendo archivo", http.StatusInternalServerError)
return
}

randBytes := make([]byte, 6)
_, _ = rand.Read(randBytes)
cleanOrig := filepath.Base(header.Filename)
if cleanOrig == "" || cleanOrig == "." {
cleanOrig = "imagen.png"
}
safeName := hex.EncodeToString(randBytes) + "_" + cleanOrig
fullPath := filepath.Join(uploadsDir, safeName)
if err := os.WriteFile(fullPath, data, 0o644); err != nil {
http.Error(w, "Error guardando archivo", http.StatusInternalServerError)
return
}

extracted := extractPlainTextFromUpload(cleanOrig, data)
if pageIDStr := r.FormValue("page_id"); pageIDStr != "" {
if pid, err := strconv.ParseInt(pageIDStr, 10, 64); err == nil && extracted != "" {
var existing string
_ = db.QueryRow("SELECT attachments_text FROM pages WHERE id=?", pid).Scan(&existing)
combined := strings.TrimSpace(existing + "\n" + cleanOrig + ": " + extracted)
if len(combined) > 8000 {
combined = combined[:8000]
}
_, _ = db.Exec("UPDATE pages SET attachments_text=? WHERE id=?", combined, pid)
}
}

ext := strings.ToLower(filepath.Ext(cleanOrig))
isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp"

writeJSON(w, map[string]any{
"filename": safeName,
"original": cleanOrig,
"url":      "/api/uploads/" + safeName,
"is_image": isImage,
})
}

func handleServeUpload(w http.ResponseWriter, r *http.Request) {
name := filepath.Base(r.PathValue("filename"))
fullPath := filepath.Join(uploadsDir, name)
if _, err := os.Stat(fullPath); err != nil {
http.NotFound(w, r)
return
}
http.ServeFile(w, r, fullPath)
}

func handleExportZip(w http.ResponseWriter, r *http.Request) {
rows, err := db.Query("SELECT id, title, content FROM pages ORDER BY id ASC")
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

var buf bytes.Buffer
zw := zip.NewWriter(&buf)

for rows.Next() {
var id int64
var title, content string
if err := rows.Scan(&id, &title, &content); err == nil {
cleanName := reSafeFilename.ReplaceAllString(title, "_")
cleanName = strings.Trim(cleanName, "_")
if cleanName == "" {
cleanName = "pagina"
}
f, err := zw.Create(fmt.Sprintf("%03d_%s.md", id, cleanName))
if err == nil {
_, _ = f.Write([]byte(content))
}
}
}
_ = zw.Close()

w.Header().Set("Content-Type", "application/zip")
w.Header().Set("Content-Disposition", `attachment; filename="bearnotes-export.zip"`)
_, _ = w.Write(buf.Bytes())
}

func handleListKeys(w http.ResponseWriter, r *http.Request) {
rows, err := db.Query("SELECT id, name, key_prefix, created_at FROM api_keys ORDER BY id DESC")
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
defer rows.Close()

keys := []APIKey{}
for rows.Next() {
var k APIKey
if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.CreatedAt); err == nil {
keys = append(keys, k)
}
}
writeJSON(w, keys)
}

func handleCreateKey(w http.ResponseWriter, r *http.Request) {
var body struct {
Name string `json:"name"`
}
_ = json.NewDecoder(r.Body).Decode(&body)
if strings.TrimSpace(body.Name) == "" {
body.Name = "Personal Key"
}
raw := make([]byte, 16)
_, _ = rand.Read(raw)
fullKey := "bn_" + hex.EncodeToString(raw)
prefix := fullKey[:10] + "..."
keyHash := hashAPIKey(fullKey)

res, err := db.Exec("INSERT INTO api_keys (name, key_prefix, key_hash) VALUES (?, ?, ?)",
strings.TrimSpace(body.Name), prefix, keyHash)
if err != nil {
http.Error(w, err.Error(), http.StatusInternalServerError)
return
}
id, _ := res.LastInsertId()
writeJSON(w, map[string]any{
"id":         id,
"name":       strings.TrimSpace(body.Name),
"key_prefix": prefix,
"secret_key": fullKey,
})
}

func handleDeleteKey(w http.ResponseWriter, r *http.Request) {
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
if err != nil {
http.Error(w, "ID inválido", http.StatusBadRequest)
return
}
_, _ = db.Exec("DELETE FROM api_keys WHERE id=?", id)
w.WriteHeader(http.StatusNoContent)
}

var reSafeFilename = regexp.MustCompile(`[^a-zA-Z0-9áéíóúÁÉÍÓÚñÑ_-]+`)

func writeJSON(w http.ResponseWriter, data any) {
w.Header().Set("Content-Type", "application/json")
_ = json.NewEncoder(w).Encode(data)
}
