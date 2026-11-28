package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/google/uuid"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

func TestFamilySharingPreservesIndependentPermissions(t *testing.T) {
	store := infrastructure.NewMemoryStore()
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := apiWithStore(store, func() time.Time { return now })
	owner := login(t, api, "recipient")
	member := login(t, api, "customer")
	helper := login(t, api, "helper")
	catalog := demoConfig().Catalog
	const shelves = "/api/v1/shelves"
	path := shelves + "/" + catalog.RecipientID.String() + "/items"
	shares := shelves + "/shares/" + catalog.CustomerID.String()

	for _, tc := range []struct {
		name, method, path, token, body string
		status                          int
	}{
		{"uncreated shelf", "PUT", path, member, `{"name":"Яблоки","category":"food","status":"unknown"}`, 404},
		{"unknown category", "PUT", path, owner, `{"name":"Яблоки","category":"other","status":"unknown"}`, 422},
		{"unknown state", "PUT", path, owner, `{"name":"Яблоки","category":"food","status":"other"}`, 422},
		{"blank name", "PUT", path, owner, `{"name":"  ","category":"food","status":"unknown"}`, 422},
		{"duplicate default stock", "PUT", path, owner, `{"name":" молоко ","category":"food","status":"unknown"}`, 409},
		{"unknown item", "PUT", path, owner, fmt.Sprintf(`{"id":%q,"category":"food","status":"unknown","version":1}`, uuid.NewString()), 404},
		{"invite by helper", "POST", shelves + "/invitations", helper, `{}`, 403},
		{"invite oneself", "POST", shelves + "/invitations", owner, fmt.Sprintf(`{"member":%q,"food":"edit"}`, catalog.RecipientID), 422},
		{"invalid scope", "POST", shelves + "/invitations", owner, fmt.Sprintf(`{"member":%q,"food":"admin"}`, catalog.CustomerID), 422},
		{"unknown revoke", "DELETE", shares, owner, "", 404},
		{"revoke by helper", "DELETE", shares, helper, "", 403},
		{"revoke invalid section", "DELETE", shares + "?category=other", owner, "", 422},
		{"unrelated replenish", "POST", "/api/v1/orders/" + uuid.NewString() + "/replenish", helper, `{"items":[0]}`, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertStatus(t, request(api, tc.method, tc.path, tc.token, "", tc.body), tc.status)
		})
	}

	invite := func(scope string) string {
		t.Helper()
		r := request(api, "POST", shelves+"/invitations", owner, "", fmt.Sprintf(`{"member":%q,%s}`, catalog.CustomerID, scope))
		assertStatus(t, r, 201)
		return shelves + "/invitations/" + decodeBody[struct{ ID string }](t, r).ID + "/accept"
	}
	accept := func(path string, want int) {
		t.Helper()
		assertStatus(t, request(api, "POST", path, member, "", `{}`), want)
	}
	first := invite(`"food":"view"`)
	second := invite(`"medicine":"view"`)
	accept(first, 404)
	if got := request(api, "GET", shelves, member, "", "").Body.String(); !strings.Contains(got, `"medicine":"view"`) {
		t.Fatal("invitee cannot see current invitation")
	}
	const notices = "/api/v1/notices"
	if got := request(api, "GET", notices, member, "", "").Body.String(); !strings.Contains(got, "Приглашение к семейной полке") {
		t.Fatal("invitee has no invitation notice")
	}
	accept(second, 204)
	accept(invite(`"food":"edit"`), 204)
	accept(invite(`"medicine":"edit"`), 204)

	created := request(api, "PUT", path, member, "", `{"name":" Яблоки ","category":"food","status":"running_low"}`)
	assertStatus(t, created, 200)
	id := decodeBody[struct{ ID string }](t, created).ID
	edit := func(category string, version, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"id":%q,"category":%q,"status":"in_stock","version":%d}`, id, category, version)
		assertStatus(t, request(api, "PUT", path, owner, "", body), want)
	}
	edit("food", 1, 200)
	edit("food", 1, 409)
	edit("medicine", 2, 409)

	unread := request(api, "GET", notices, member, "", "").Body.String()
	if !strings.Contains(unread, "Обновились запасы продуктов") || !strings.Contains(unread, `"read":false`) {
		t.Fatal("product update did not create an unread notice")
	}
	for range 2 {
		assertStatus(t, request(api, "POST", notices+"/read", member, "", `{}`), 204)
	}
	read := request(api, "GET", notices, member, "", "").Body.String()
	if !strings.Contains(read, `"read":true`) || strings.Contains(read, `"read":false`) {
		t.Fatal("read state did not survive a repeat")
	}

	pending := invite(`"food":"view","medicine":"view"`)
	assertStatus(t, request(api, "DELETE", shares+"?category=food", owner, "", ""), 204)
	if got := request(api, "GET", shelves, member, "", "").Body.String(); strings.Contains(got, "Яблоки") || !strings.Contains(got, `"medicine":"edit"`) {
		t.Fatal("food revoke removed or exposed the wrong section")
	}
	if got := request(api, "GET", notices, member, "", "").Body.String(); strings.Contains(got, "Обновились запасы продуктов") {
		t.Fatal("revoked items leaked through notices")
	}
	assertStatus(t, request(api, "DELETE", shares+"?category=medicine", owner, "", ""), 204)
	accept(pending, 404)
	expiring := invite(`"food":"view"`)
	now = now.Add(24 * time.Hour)
	member = login(t, api, "customer")
	owner = login(t, api, "recipient")
	accept(expiring, 404)
	assertStatus(t, request(api, "DELETE", shares, owner, "", ""), 204)
}

func TestHTTPRejectsInvalidPayloadAndEvidence(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := apiWithStore(infrastructure.NewMemoryStore(), func() time.Time { return now })
	customer := login(t, api, "customer")
	helper := login(t, api, "helper")
	recipient := login(t, api, "recipient")
	path := fund(t, api, customer, create(t, api, customer, now.Add(time.Hour)))
	const loginPath = "/api/v1/auth/demo-login"
	for _, tc := range []struct {
		name, method, path, token, key, body string
		status                               int
	}{
		{"media type", "POST", loginPath, "", "", "", 415},
		{"unknown profile", "POST", loginPath, "", "", `{"profile":"unknown"}`, 422},
		{"trailing JSON", "POST", loginPath, "", "", `{}{}`, 400},
		{"large body", "POST", loginPath, "", "", `{"profile":"` + strings.Repeat("x", 34000) + `"}`, 413},
		{"bad ID", "GET", "/api/v1/orders/no-id", customer, "", "", 400},
		{"bad latitude", "GET", "/api/v1/orders/nearby?latitude=bad&longitude=37", helper, "", "", 422},
		{"bad radius", "GET", "/api/v1/orders/nearby?radius_m=bad", helper, "", "", 422},
		{"empty version", "POST", path + "/claim", helper, "claim", `{"advance_consent":true}`, 400},
		{"photo must use upload", "POST", path + "/actions/receipt-photo", helper, "photo", `{"version":3}`, 404},
		{"missing receipt", "GET", path + "/evidence/receipt", recipient, "", "", 404},
		{"only helper gets active route", "GET", "/api/v1/routes/active", recipient, "", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertStatus(t, request(api, tc.method, tc.path, tc.token, tc.key, tc.body), tc.status)
		})
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	valid := imageData.Bytes()
	for _, tc := range []struct {
		name, kind, version, key string
		data                     []byte
		status                   int
	}{
		{"missing key", "receipt", "3", "", valid, 400},
		{"unsupported kind", "unknown", "3", "photo", valid, 404},
		{"missing version", "receipt", "", "photo", valid, 400},
		{"over limit", "receipt", "3", "photo", make([]byte, (2<<20)+1), 413},
		{"invalid image", "receipt", "3", "photo", []byte("not an image"), 422},
		{"truncated image", "receipt", "3", "photo", valid[:33], 422},
		{"unassigned upload", "receipt", "3", "photo", valid, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("PUT", path+"/evidence/"+tc.kind, bytes.NewReader(tc.data))
			req.Header.Set("Authorization", "Bearer "+helper)
			req.Header.Set("Idempotency-Key", tc.key)
			req.Header.Set("X-Order-Version", tc.version)
			r := httptest.NewRecorder()
			api.ServeHTTP(r, req)
			assertStatus(t, r, tc.status)
		})
	}
}

func TestHTTPServerStaticRootAndReadiness(t *testing.T) {
	store := infrastructure.NewMemoryStore()
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("Vyruchi Web"), 0600); err != nil {
		t.Fatal(err)
	}
	config := Config{Address: "127.0.0.1:0", WebDir: dir}
	var server *http.Server
	app := fxtest.New(t, fx.Supply(config), APIModule, fx.Populate(&server))
	app.RequireStart().RequireStop()
	for _, tc := range []struct{ path, fragment string }{{"/", "Vyruchi Web"}, {"/readyz", "ok"}, {"/healthz", "ok"}} {
		response := request(server.Handler, "GET", tc.path, "", "", "")
		assertStatus(t, response, 200)
		if !strings.Contains(response.Body.String(), tc.fragment) {
			t.Errorf("%s returned %s", tc.path, response.Body)
		}
	}
	for _, tc := range []struct {
		name   string
		config Config
	}{
		{"missing web build", Config{WebDir: filepath.Join(dir, "missing")}},
		{"invalid postgres URL", Config{DatabaseURL: ":// broken"}},
		{"FCM without durable store", Config{FCMProject: "demo-project"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := fx.New(fx.Supply(tc.config), APIModule).Err(); err == nil {
				t.Fatal("expected configuration to fail")
			}
		})
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	busy := fx.New(fx.Supply(Config{Address: listener.Addr().String()}), APIModule)
	if err := busy.Start(ctx); err == nil {
		t.Fatal("server bound an occupied address")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.View(cancelled, nil); err != context.Canceled {
		t.Fatalf("cancelled read returned %v", err)
	}
	if err := store.Within(cancelled, nil); err != context.Canceled {
		t.Fatalf("cancelled transaction returned %v", err)
	}
}
