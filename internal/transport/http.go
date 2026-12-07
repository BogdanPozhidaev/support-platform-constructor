package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"

	"supportplatform/api"
	"supportplatform/internal/application"
	"supportplatform/internal/security"
)

type API struct {
	App                   *application.Service
	Origin                string
	TrustLoopbackClientIP bool
}

type responseStatus struct {
	http.ResponseWriter
	status int
}

func (w *responseStatus) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *responseStatus) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func failure(w http.ResponseWriter, id string, err error) {
	status := 500
	code := "internal_error"
	var f *application.Fault
	if errors.As(err, &f) {
		status = f.Status
		code = f.Code
	}
	if status == 429 {
		w.Header().Set("Retry-After", "60")
	}
	write(w, status, map[string]any{"code": code, "request_id": id})
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(api.Schema)
	})
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]bool{"alive": true}) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.App.DB.Ping(ctx) != nil {
			write(w, 503, map[string]bool{"ready": false})
			return
		}
		write(w, 200, map[string]bool{"ready": true})
	})
	for _, rt := range routes {
		mux.HandleFunc(rt.method+" "+rt.path, func(w http.ResponseWriter, r *http.Request) {
			ctx, span := otel.Tracer("support/api").Start(r.Context(), rt.operation)
			defer span.End()
			start := time.Now()
			result := &responseStatus{ResponseWriter: w}
			a.execute(rt, result, r.WithContext(ctx))
			slog.InfoContext(ctx, "http request",
				"operation", rt.operation,
				"status", result.status,
				"request_id", w.Header().Get("X-Request-ID"),
				"elapsed_ms", time.Since(start).Milliseconds())
		})
	}
	mux.HandleFunc("POST /ingress/telegram/{project}/{id}", a.ingress)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := security.Token()
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" {
			if origin != a.Origin {
				failure(w, id, application.Denied)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			if r.Method == "OPTIONS" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-File-Extension")
				w.WriteHeader(204)
				return
			}
		}
		if !strings.HasPrefix(r.URL.Path, "/health/") {
			ip, ok := a.clientIP(r)
			if !ok {
				failure(w, id, application.Bad)
				return
			}
			if e := a.App.Limit(r.Context(), "ip:"+ip, 240); e != nil {
				failure(w, id, e)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func (a API) clientIP(r *http.Request) (string, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", false
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "", false
	}
	if !a.TrustLoopbackClientIP {
		return peer.Unmap().String(), true
	}
	values := r.Header.Values("X-Real-IP")
	if !peer.Unmap().IsLoopback() || len(values) != 1 {
		return "", false
	}
	client, err := netip.ParseAddr(values[0])
	client = client.Unmap()
	if err != nil || client.Zone() != "" || client.IsUnspecified() || client.IsMulticast() {
		return "", false
	}
	return client.String(), true
}
func (a API) execute(rt route, w http.ResponseWriter, r *http.Request) {
	req := application.Request{Op: rt.operation, Project: r.PathValue("project"), ID: r.PathValue("id"), Key: r.Header.Get("Idempotency-Key"), Cursor: r.URL.Query().Get("cursor"), Filter: r.URL.Query().Get("state"), Query: r.URL.Query().Get("q")}
	if rt.operation == "tickets" {
		req.Priority = r.URL.Query().Get("priority")
		req.Assignee = r.URL.Query().Get("assignee")
		req.Sort = r.URL.Query().Get("sort")
		if req.Assignee != "" && req.Assignee != "unassigned" {
			parsed, err := uuid.Parse(req.Assignee)
			if err != nil {
				failure(w, w.Header().Get("X-Request-ID"), application.Bad)
				return
			}
			req.Assignee = parsed.String()
		}
	}
	if rt.operation == "analytics" {
		query := r.URL.Query()
		req.From, req.To, req.Zone, req.Bucket = query.Get("from"), query.Get("to"), query.Get("timezone"), query.Get("bucket")
	}
	id := w.Header().Get("X-Request-ID")
	for _, v := range []*string{&req.Project, &req.ID} {
		if *v != "" {
			parsed, e := uuid.Parse(*v)
			if e != nil {
				failure(w, id, application.Bad)
				return
			}
			*v = parsed.String()
		}
	}
	if len(req.Query) > 128 || len(req.Cursor) > 64 {
		failure(w, id, application.Bad)
		return
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		req.Bearer = strings.TrimPrefix(auth, "Bearer ")
	}
	if len(rt.fields) > 0 {
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			failure(w, id, &application.Fault{Status: 415, Code: "json_required"})
			return
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		var raw map[string]json.RawMessage
		if e := d.Decode(&raw); e != nil {
			failure(w, id, bodyError(e))
			return
		}
		if raw == nil || d.Decode(&struct{}{}) != io.EOF {
			failure(w, id, application.Bad)
			return
		}
		allowed := map[string]bool{}
		for _, k := range rt.fields {
			allowed[k] = true
		}
		for _, field := range rt.fields {
			value, ok := raw[field]
			optional := field == "attachment_ref" || ((rt.operation == "createTicket" || rt.operation == "editTicket") &&
				(field == "subject" || field == "priority"))
			if optional && !ok {
				continue
			}
			if field == "attachment_ref" {
				continue
			}
			if !ok || string(value) == "null" {
				failure(w, id, application.Bad)
				return
			}
		}
		for k := range raw {
			if !allowed[k] {
				failure(w, id, application.Bad)
				return
			}
		}
		payload, _ := json.Marshal(raw)
		if json.Unmarshal(payload, &req.Input) != nil {
			failure(w, id, application.Bad)
			return
		}
	} else if rt.operation == "uploadFile" {
		var e error
		req.Data, e = io.ReadAll(http.MaxBytesReader(w, r.Body, application.MaxFile))
		if e != nil {
			failure(w, id, bodyError(e))
			return
		}
		req.Mime = r.Header.Get("Content-Type")
		req.Extension = r.Header.Get("X-File-Extension")
	} else if r.ContentLength != 0 {
		failure(w, id, application.Bad)
		return
	}
	if rt.operation == "publishPermissions" {
		req.Input.Role = r.PathValue("role")
	}
	out, e := a.App.Run(r.Context(), req)
	if e != nil {
		failure(w, id, e)
		return
	}
	if rt.operation == "downloadFile" {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Disposition", "attachment; filename=image.jpg")
		w.Write(out["bytes"].([]byte))
		return
	}
	write(w, rt.status, out)
}
func bodyError(e error) error {
	var limit *http.MaxBytesError
	if errors.As(e, &limit) {
		return &application.Fault{Status: 413, Code: "too_large"}
	}
	return application.Bad
}
func (a API) ingress(w http.ResponseWriter, r *http.Request) {
	var u struct {
		Update  *int64 `json:"update_id"`
		Message struct {
			Caption string `json:"caption"`
			Photo   []struct {
				File string `json:"file_id"`
				Size int    `json:"file_size"`
			} `json:"photo"`
			Text string `json:"text"`
			Chat struct {
				Type string
				ID   int64
			}
			From struct{ ID int64 }
		}
	}
	id := w.Header().Get("X-Request-ID")
	if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&u); e != nil || u.Update == nil {
		failure(w, id, application.Bad)
		return
	}
	v := application.Incoming{Event: *u.Update}
	if u.Message.Chat.Type == "private" && u.Message.Chat.ID > 0 && u.Message.From.ID == u.Message.Chat.ID {
		v.Address = strconv.FormatInt(u.Message.Chat.ID, 10)
		v.Text = u.Message.Text
		for _, p := range u.Message.Photo {
			if p.Size >= 0 && p.Size <= application.MaxFile {
				v.Photo = p.File
				v.Text = u.Message.Caption
			}
		}
	}
	e := a.App.Ingest(r.Context(), r.PathValue("project"), r.PathValue("id"), r.Header.Get("X-Telegram-Bot-Api-Secret-Token"), v)
	if e != nil {
		failure(w, id, e)
		return
	}
	write(w, 200, map[string]bool{"accepted": true})
}
