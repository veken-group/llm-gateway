package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/llm-gateway/backend/internal/config"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/llm-gateway/backend/internal/service"
	"github.com/ronannnn/infra/components/i18n"
	"github.com/ronannnn/infra/data/validation"
	ih "github.com/ronannnn/infra/http"
	"github.com/ronannnn/infra/http/middleware"
	"github.com/ronannnn/infra/http/server"
	"github.com/ronannnn/infra/msg"
	"github.com/ronannnn/infra/security/authn"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func New(s *service.Service, logs service.LogStoreReader, c config.Config, l *zap.SugaredLogger) (http.Handler, error) {
	auth, e := service.NewAuth(s.DB, c)
	if e != nil {
		return nil, e
	}
	stepUp := service.NewStepUp(s.DB, c.Access.AccessTokenSecret)
	tr, e := i18n.New(&i18n.Cfg{BundleDir: "."})
	if e != nil {
		return nil, e
	}
	validator, e := validation.New(tr)
	if e != nil {
		return nil, e
	}
	h := ih.NewHttpHandler(l, tr, validator)
	m := middleware.ProvideMiddleware(l)
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recover(h, l), m.Lang, m.Ua, m.ShowType)
	ih.RegisterRouteErrors(r, h)
	pool, e := s.DB.DB()
	if e != nil {
		return nil, e
	}
	ready, e := server.Readiness(2*time.Second, pool.PingContext)
	if e != nil {
		return nil, e
	}
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok"}`)
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		ready(rec, r)
		w.Header().Set("Content-Type", "application/json")
		if rec.Code != 204 {
			w.WriteHeader(503)
			io.WriteString(w, `{"status":"unavailable","db":"error"}`)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		state := "ok"
		if logs.Ping(ctx) != nil {
			state = "unavailable"
		}
		json.NewEncoder(w).Encode(M{"status": "ready", "db": "ok", "bifrostLogsDb": state})
	})

	writeDiscoveryError := func(w http.ResponseWriter, status int, errType, code, message string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(M{
			"error": M{
				"message": message,
				"type":    errType,
				"code":    code,
			},
		})
	}
	extractVirtualKeys := func(r *http.Request) ([]string, []string) {
		seen := map[string]bool{}
		out := []string{}
		hdrNames := []string{}
		add := func(v string) {
			v = strings.TrimSpace(v)
			// Strip accidental surrounding quotes (e.g. copied from JSON/YAML/shell)
			v = strings.Trim(v, `"'`)
			v = strings.TrimSpace(v)
			// Strip repeated scheme prefixes (e.g. "Bearer Bearer sk-bf-..." or "Token sk-bf-...")
			for {
				lower := strings.ToLower(v)
				switch {
				case strings.HasPrefix(lower, "bearer "):
					v = strings.TrimSpace(v[7:])
				case strings.HasPrefix(lower, "token "):
					v = strings.TrimSpace(v[6:])
				case strings.HasPrefix(lower, "api-key "):
					v = strings.TrimSpace(v[8:])
				default:
					goto done
				}
				v = strings.Trim(v, `"'`)
				v = strings.TrimSpace(v)
			}
		done:
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		if v := r.Header.Get("x-bf-vk"); strings.TrimSpace(v) != "" {
			hdrNames = append(hdrNames, "x-bf-vk")
			add(v)
		}
		if authz := r.Header.Get("Authorization"); strings.TrimSpace(authz) != "" {
			hdrNames = append(hdrNames, "Authorization")
			add(authz)
		}
		for _, hdr := range []string{"x-api-key", "api-key", "x-goog-api-key"} {
			if v := r.Header.Get(hdr); strings.TrimSpace(v) != "" {
				hdrNames = append(hdrNames, hdr)
				add(v)
			}
		}
		for _, qk := range []string{"key", "api_key"} {
			if v := r.URL.Query().Get(qk); strings.TrimSpace(v) != "" {
				hdrNames = append(hdrNames, "query:"+qk)
				add(v)
			}
		}
		return out, hdrNames
	}
	modelDiscovery := func(anthropic, single bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			candidates, hdrNames := extractVirtualKeys(r)
			if len(candidates) == 0 {
				l.Warnw("model discovery 401: missing virtual key", "path", r.URL.Path, "ua", r.UserAgent())
				writeDiscoveryError(w, http.StatusUnauthorized, "authentication_error", "invalid_api_key", "Missing Virtual Key. Provide it via Authorization: Bearer <key>, x-api-key, or x-bf-vk.")
				return
			}
			var discovered []service.DiscoveredModel
			var lastErr error = service.ErrInvalidVirtualKey
			hasMasked := false
			for _, rawKey := range candidates {
				if strings.Contains(rawKey, "...") {
					hasMasked = true
					continue
				}
				models, err := s.DiscoverModelsByKey(r.Context(), rawKey)
				if err == nil {
					discovered = models
					lastErr = nil
					break
				}
				lastErr = err
				if !errors.Is(err, service.ErrInvalidVirtualKey) {
					break
				}
			}
			if lastErr != nil {
				if errors.Is(lastErr, service.ErrInvalidVirtualKey) {
					hints := make([]string, 0, len(candidates))
					for _, c := range candidates {
						hints = append(hints, fmt.Sprintf("len=%d,mask=%s", len(c), crypto.Mask(c)))
					}
					l.Warnw("model discovery 401: invalid virtual key", "path", r.URL.Path, "ua", r.UserAgent(), "headers", hdrNames, "candidates", hints)
					if hasMasked {
						writeDiscoveryError(w, http.StatusUnauthorized, "authentication_error", "invalid_api_key", "Provided key appears to be a masked prefix (contains '...'). Use the full plaintext Virtual Key shown once at creation or rotation.")
						return
					}
					writeDiscoveryError(w, http.StatusUnauthorized, "authentication_error", "invalid_api_key", "Invalid, disabled, or revoked Virtual Key.")
					return
				}
				writeDiscoveryError(w, http.StatusInternalServerError, "server_error", "internal_error", "Failed to load authorized models.")
				return
			}
			formatItem := func(m service.DiscoveredModel) M {
				if anthropic {
					return M{
						"id":           m.FullModelName,
						"type":         "model",
						"display_name": m.DisplayName,
						"created_at":   m.CreatedAt.UTC().Format(time.RFC3339),
					}
				}
				return M{
					"id":             m.FullModelName,
					"object":         "model",
					"created":        m.CreatedAt.Unix(),
					"owned_by":       m.ProviderName,
					"display_name":   m.DisplayName,
					"context_window": m.ContextWindow,
				}
			}
			if single {
				target := strings.TrimPrefix(chi.URLParam(r, "*"), "/")
				if decoded, e := url.PathUnescape(target); e == nil && decoded != "" {
					target = decoded
				}
				if target != "" {
					for _, m := range discovered {
						if m.FullModelName == target {
							w.Header().Set("Content-Type", "application/json")
							_ = json.NewEncoder(w).Encode(formatItem(m))
							return
						}
					}
					writeDiscoveryError(w, http.StatusNotFound, "invalid_request_error", "model_not_found", "Model not found or not authorized for this Virtual Key.")
					return
				}
			}
			data := make([]M, 0, len(discovered))
			for _, m := range discovered {
				data = append(data, formatItem(m))
			}
			w.Header().Set("Content-Type", "application/json")
			if anthropic {
				var firstID, lastID any
				if len(discovered) > 0 {
					firstID = discovered[0].FullModelName
					lastID = discovered[len(discovered)-1].FullModelName
				}
				_ = json.NewEncoder(w).Encode(M{
					"data":     data,
					"has_more": false,
					"first_id": firstID,
					"last_id":  lastID,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(M{
				"object": "list",
				"data":   data,
			})
		}
	}
	selfBudget := func(envelope bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			keys, _ := extractVirtualKeys(r)
			for _, key := range keys {
				data, err := logs.SelfBudget(r.Context(), key)
				if errors.Is(err, service.ErrInvalidVirtualKey) {
					continue
				}
				if err != nil {
					if envelope {
						h.Fail(w, r, errors.New("failed to load budget"), nil)
					} else {
						writeDiscoveryError(w, 500, "server_error", "internal_error", "Failed to load budget.")
					}
					return
				}
				if envelope {
					h.SuccessSilently(w, r, nil, data)
				} else {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(data)
				}
				return
			}
			const message = "Missing or invalid Virtual Key."
			if envelope {
				h.Fail(w, r, msg.NewFailure(msg.Unauthenticated, "key.invalid", message), nil)
			} else {
				writeDiscoveryError(w, 401, "authentication_error", "invalid_api_key", message)
			}
		}
	}
	r.Get("/v1/self/budget", selfBudget(false))
	r.Get("/v1/models", modelDiscovery(false, false))
	r.Get("/v1/models/*", modelDiscovery(false, true))
	r.Get("/anthropic/v1/models", modelDiscovery(true, false))
	r.Get("/anthropic/v1/models/*", modelDiscovery(true, true))
	endpoint := func(kind, op string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			in := M{}
			if r.Method == "POST" || r.Method == "PUT" {
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
				dec.UseNumber()
				if e := dec.Decode(&in); e != nil && e != io.EOF || dec.Decode(new(any)) != io.EOF || in == nil {
					h.Fail(w, r, msg.NewError(msg.RequestFormatError), nil)
					return
				}
			}
			ctx := r.Context()
			var data any
			var err error
			switch kind {
			case "auth":
				if op == "logout" {
					stepUp.Revoke(int64(authn.UserID(ctx)))
				}
				data, err = auth.Handle(ctx, op, in)
			case "stepup":
				clientIP := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0])
				if clientIP == "" {
					clientIP = strings.TrimSpace(r.Header.Get("X-Real-IP"))
				}
				if clientIP == "" {
					clientIP = r.RemoteAddr
				}
				uid := int64(authn.UserID(ctx))
				w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
				w.Header().Set("Pragma", "no-cache")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				switch op {
				case "verify":
					pw, _ := in["password"].(string)
					purpose, _ := in["purpose"].(string)
					data, err = stepUp.VerifyAndIssue(ctx, uid, pw, purpose, clientIP, r.UserAgent())
				case "revoke":
					stepUp.Revoke(uid)
					data = M{"revoked": true}
				case "reveal":
					rawID := chi.URLParam(r, "id")
					keyID, convErr := strconv.ParseInt(rawID, 10, 64)
					if convErr != nil || keyID <= 0 {
						h.Fail(w, r, msg.NewError(msg.RequestFormatError), nil)
						return
					}
					reason, _ := in["reason"].(string)
					stepToken := r.Header.Get("X-LLM-Gateway-Step-Up-Token")
					if stepToken == "" {
						stepToken = r.Header.Get("X-CloseAI-Step-Up-Token")
					}
					data, err = stepUp.RevealVirtualKey(ctx, s, uid, keyID, stepToken, reason, clientIP, r.UserAgent())
				case "audits":
					data, err = stepUp.ListRevealAudits(ctx, r.URL.Query())
				}
			case "audit":
				action := op
				if op == "detail" {
					action = "detail/" + chi.URLParam(r, "id")
				}
				data, err = logs.Read(ctx, action, r.URL.Query(), w)
				if op == "export" && err == nil {
					return
				}
			default:
				var id, model int64
				for name, target := range map[string]*int64{"id": &id, "modelId": &model} {
					if raw := chi.URLParam(r, name); raw != "" {
						n, e := strconv.ParseInt(raw, 10, 64)
						if e != nil || n <= 0 {
							h.Fail(w, r, msg.NewError(msg.RequestFormatError), nil)
							return
						}
						*target = n
					}
				}
				data, err = s.Do(ctx, kind, r.Method, id, op, model, in, r.URL.Query())
			}
			if err != nil {
				var pg *pgconn.PgError
				switch {
				case errors.Is(err, gorm.ErrRecordNotFound):
					err = msg.NewFailure(msg.NotFound, "resource.not_found", "资源不存在")
				case errors.As(err, &pg) && strings.HasPrefix(pg.Code, "23") || strings.Contains(err.Error(), "constraint failed"):
					if kind == "keys" && strings.Contains(err.Error(), "alias") {
						err = msg.NewFailure(msg.ValidationFailed, "key.alias_exists", "Virtual key alias already exists")
					} else {
						err = msg.NewFailure(msg.Conflict, "resource.conflict", "数据冲突或关联记录不存在")
					}
				}
				if op == "refresh" {
					h.FailWithCode(w, r, err, nil, ih.RefreshTokenErrorCode)
				} else {
					h.Fail(w, r, err, nil)
				}
				return
			}
			if data == nil {
				data = json.RawMessage("null")
			}
			h.SuccessSilently(w, r, nil, data)
		}
	}
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/self/budget", selfBudget(true))
		api.Post("/auth/login", endpoint("auth", "login"))
		api.Post("/auth/refresh", endpoint("auth", "refresh"))
		api.Group(func(p chi.Router) {
			p.Use(middleware.NewJWTMiddleware(&c.Access, auth.Access, h).AuthHandlers()...)
			p.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var n int64
					if e := s.DB.WithContext(r.Context()).Table("admin_users").Where("id=? AND is_active", authn.UserID(r.Context())).Count(&n).Error; e != nil {
						h.Fail(w, r, e, nil)
						return
					}
					if n != 1 {
						h.FailWithCode(w, r, msg.NewError(msg.UnauthorizedError), nil, ih.AccessTokenErrorCode)
						return
					}
					next.ServeHTTP(w, r)
				})
			})
			p.Post("/auth/logout", endpoint("auth", "logout"))
			p.Get("/auth/me", endpoint("auth", "me"))
			p.Post("/auth/step-up", endpoint("stepup", "verify"))
			p.Post("/auth/step-up/revoke", endpoint("stepup", "revoke"))
			p.Post("/keys/{id}/reveal", endpoint("stepup", "reveal"))
			p.Get("/audit/key-reveals", endpoint("stepup", "audits"))
			for k := range service.Tables {
				path := "/" + k
				f := endpoint(k, "")
				p.Get(path, f)
				if k == "sync-tasks" {
					continue
				}
				p.Post(path, f)
				p.Get(path+"/{id}", f)
				p.Put(path+"/{id}", f)
				if k != "keys" {
					p.Delete(path+"/{id}", f)
				}
			}
			for k, actions := range map[string]string{"nodes": "health-check reconcile", "providers": "sync", "packages": "preview-impact", "teams": "preview-packages", "keys": "rotate revoke sync", "sync-tasks": "retry"} {
				for _, op := range strings.Fields(actions) {
					p.Post("/"+k+"/{id}/"+op, endpoint(k, op))
				}
			}
			for k, op := range map[string]string{"packages": "models", "teams": "packages", "keys": "extra-models"} {
				p.Put("/"+k+"/{id}/"+op, endpoint(k, op))
			}
			for _, method := range []string{"POST", "DELETE"} {
				p.MethodFunc(method, "/keys/{id}/extra-models/{modelId}", endpoint("keys", "extra-models"))
			}
			for _, op := range []string{"overview", "timeseries", "breakdown"} {
				p.Get("/usage/"+op, endpoint("audit", op))
			}
			p.Get("/logs", endpoint("audit", "logs"))
			p.Get("/logs/export", endpoint("audit", "export"))
			p.Get("/logs/{id}", endpoint("audit", "detail"))
		})
	})
	return r, nil
}
