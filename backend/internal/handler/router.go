package handler

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/closeai/backend/internal/config"
	. "github.com/closeai/backend/internal/domain"
	"github.com/closeai/backend/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	"strconv"
	"strings"
	"time"
)

func New(s *service.Service, logs service.LogStoreReader, c config.Config, l *zap.SugaredLogger) (http.Handler, error) {
	auth, e := service.NewAuth(s.DB, c)
	if e != nil {
		return nil, e
	}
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
				data, err = auth.Handle(ctx, op, in)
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
