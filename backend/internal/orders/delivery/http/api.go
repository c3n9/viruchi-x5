package orderhttp

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type DemoConfig struct {
	Profiles map[string]application.Actor
	Catalog  application.DemoCatalog
}

type session struct {
	actor     application.Actor
	expiresAt time.Time
}

type API struct {
	orders *application.Service
	demo   DemoConfig
	now    func() time.Time
	mu     sync.Mutex
	tokens map[string]session
}

func New(orders *application.Service, demo DemoConfig, now func() time.Time) *API {
	return &API{orders: orders, demo: demo, now: now, tokens: make(map[string]session)}
}

func (a *API) Handler() http.Handler {
	mux := chi.NewRouter()
	mux.Get("/healthz", health)
	mux.Get("/readyz", health)
	mux.Post("/api/v1/auth/demo-login", a.login)
	mux.Get("/api/v1/me", a.requireActor(a.me))
	mux.Post("/api/v1/orders", a.requireActor(a.create))
	mux.Get("/api/v1/orders/nearby", a.requireActor(a.nearby))
	mux.Get("/api/v1/orders/{id}", a.requireActor(a.get))
	mux.Post("/api/v1/orders/{id}/checkout", a.requireActor(a.checkout))
	mux.Post("/api/v1/demo/payments/{id}/confirm", a.requireActor(a.confirm))
	mux.Post("/api/v1/orders/{id}/claim", a.requireActor(a.claim))
	return http.NewCrossOriginProtection().Handler(mux)
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Profile string `json:"profile"`
	}
	if !decode(w, r, &input) {
		return
	}
	actor, ok := a.demo.Profiles[input.Profile]
	if !ok {
		writeProblem(w, 422, "unknown-demo-profile", "Неизвестный демо-профиль")
		return
	}
	const ttl = time.Hour
	token, now := rand.Text(), a.now()
	a.mu.Lock()
	for key, value := range a.tokens {
		if !value.expiresAt.After(now) {
			delete(a.tokens, key)
		}
	}
	a.tokens[token] = session{actor: actor, expiresAt: now.Add(ttl)}
	a.mu.Unlock()
	writeJSON(w, 200, struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}{token, "Bearer", int(ttl.Seconds())})
}

type actorHandler func(http.ResponseWriter, *http.Request, application.Actor)

func (a *API) requireActor(next actorHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		a.mu.Lock()
		s, ok := a.tokens[token]
		a.mu.Unlock()
		if !strings.EqualFold(scheme, "Bearer") || !ok || !s.expiresAt.After(a.now()) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeProblem(w, 401, "unauthorized", "Нужна действующая сессия")
			return
		}
		next(w, r, s.actor)
	}
}

func (a *API) me(w http.ResponseWriter, _ *http.Request, actor application.Actor) {
	response := profile{ID: actor.ID, Role: actor.Role}
	if actor.Role == application.Customer {
		response.RecipientID = &a.demo.Catalog.RecipientID
		response.AddressID = &a.demo.Catalog.AddressID
		response.StoreID = &a.demo.Catalog.StoreID
	}
	writeJSON(w, 200, response)
}

func (a *API) create(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input createOrder
	if !decode(w, r, &input) {
		return
	}
	order, err := a.orders.Create(r.Context(), actor, input.details())
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/orders/"+order.ID.String())
	writeJSON(w, 201, orderResponse(order, true))
}

func (a *API) get(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if !ok {
		return
	}
	order, err := a.orders.Get(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, orderResponse(order, true))
}

func (a *API) nearby(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	orders, err := a.orders.Nearby(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]orderView, 0, len(orders))
	for _, order := range orders {
		items = append(items, orderResponse(order, false))
	}
	writeJSON(w, 200, struct {
		Items []orderView `json:"items"`
	}{items})
}

func (a *API) checkout(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input struct {
		Version int `json:"version"`
	}
	id, key, ok := mutation(w, r, &input)
	if !ok || !validVersion(w, input.Version) {
		return
	}
	result, err := a.orders.Checkout(r.Context(), actor, id, input.Version, key)
	writeResult(w, result, err)
}

func (a *API) confirm(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, key, ok := mutation(w, r, &struct{}{})
	if !ok {
		return
	}
	result, err := a.orders.ConfirmDemoPayment(r.Context(), actor, id, key)
	writeResult(w, result, err)
}

func (a *API) claim(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input struct {
		Version        int  `json:"version"`
		AdvanceConsent bool `json:"advance_consent"`
	}
	id, key, ok := mutation(w, r, &input)
	if !ok || !validVersion(w, input.Version) {
		return
	}
	result, err := a.orders.Claim(r.Context(), actor, id, input.Version, input.AdvanceConsent, key)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, orderResponse(result.Order, true))
}

func mutation(w http.ResponseWriter, r *http.Request, input any) (uuid.UUID, string, bool) {
	id, ok := resourceID(w, r)
	if !ok {
		return id, "", false
	}
	values := r.Header.Values("Idempotency-Key")
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(values) != 1 || key == "" || len(key) > 128 || strings.ContainsAny(key, ", \t") {
		writeProblem(w, 400, "invalid-idempotency-key", "Нужен один Idempotency-Key длиной до 128 символов")
		return id, "", false
	}
	return id, key, decode(w, r, input)
}

func validVersion(w http.ResponseWriter, version int) bool {
	if version > 0 {
		return true
	}
	writeProblem(w, 400, "invalid-version", "Укажите положительную версию заказа")
	return false
}

func resourceID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	value := chi.URLParam(r, "id")
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || len(value) != 36 {
		writeProblem(w, 400, "invalid-id", "Некорректный идентификатор")
		return id, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		writeProblem(w, 415, "unsupported-media-type", "Ожидается application/json")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	var raw json.RawMessage
	err := decoder.Decode(&raw)
	if err == nil {
		if len(raw) == 0 || raw[0] != '{' {
			writeProblem(w, 400, "invalid-json", "Ожидается один JSON-объект")
			return false
		}
		var extra json.RawMessage
		err = decoder.Decode(&extra)
		if err == nil {
			writeProblem(w, 400, "invalid-json", "Ожидается один JSON-объект")
			return false
		}
		if err == io.EOF {
			object := json.NewDecoder(bytes.NewReader(raw))
			object.DisallowUnknownFields()
			err = object.Decode(dst)
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeProblem(w, 413, "body-too-large", "Тело запроса превышает 32 КиБ")
		return false
	}
	if err != nil {
		writeProblem(w, 400, "invalid-json", "Некорректные поля JSON")
		return false
	}
	return true
}

func writeResult(w http.ResponseWriter, result application.Result, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, struct {
		Order   orderView   `json:"order"`
		Payment paymentView `json:"payment"`
	}{orderResponse(result.Order, true), paymentResponse(result.Payment)})
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, application.ErrForbidden):
		writeProblem(w, 403, "forbidden", err.Error())
	case errors.Is(err, application.ErrNotFound):
		writeProblem(w, 404, "not-found", err.Error())
	case errors.Is(err, domain.ErrInvalidOrder):
		writeProblem(w, 422, "invalid-order", err.Error())
	case errors.Is(err, application.ErrNeedsConsent):
		writeProblem(w, 422, "advance-consent-required", err.Error())
	case errors.Is(err, domain.ErrClaimed):
		writeProblem(w, 409, "order-already-claimed", err.Error())
	case errors.Is(err, domain.ErrExpired):
		writeProblem(w, 409, "order-expired", err.Error())
	case errors.Is(err, domain.ErrConflict):
		writeProblem(w, 409, "order-conflict", err.Error())
	case errors.Is(err, application.ErrKeyConflict):
		writeProblem(w, 409, "idempotency-conflict", err.Error())
	case errors.Is(err, application.ErrBatchFull):
		writeProblem(w, 409, "helper-batch-full", err.Error())
	case errors.Is(err, application.ErrIncompatible):
		writeProblem(w, 409, "helper-route-incompatible", err.Error())
	default:
		writeProblem(w, 503, "unavailable", "Сервис временно недоступен")
	}
}

func writeProblem(w http.ResponseWriter, status int, code, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	writeJSON(w, status, struct {
		Type    string `json:"type"`
		Title   string `json:"title"`
		Status  int    `json:"status"`
		Code    string `json:"code"`
		TraceID string `json:"trace_id"`
	}{"urn:vyruchi:" + code, title, status, strings.ToUpper(strings.ReplaceAll(code, "-", "_")), uuid.NewString()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
