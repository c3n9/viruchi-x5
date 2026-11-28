package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/google/uuid"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

func TestConfiguredPushAndReadiness(t *testing.T) {
	config := Config{Address: "127.0.0.1:0", DatabaseURL: testSchema(t), FCMProject: "demo-project"}
	credentials := filepath.Join(t.TempDir(), "test-adc.json")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credentials)
	if err := fx.New(fx.Supply(config), APIModule).Err(); err == nil || !strings.Contains(err.Error(), "FCM application credentials") {
		t.Fatalf("missing Firebase credentials: %v", err)
	}
	// The fixture exercises ADC parsing. A freshly created schema has no
	// subscriptions or orders, so there is no request to Google.
	if err := os.WriteFile(credentials, []byte(`{"type":"authorized_user","client_id":"test","client_secret":"test","refresh_token":"test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var server *http.Server
	var store application.UnitOfWork
	app := fxtest.New(t, fx.Supply(config), APIModule, fx.Populate(&server, &store))
	app.RequireStart()
	t.Cleanup(func() { app.RequireStop() })

	assertStatus(t, request(server.Handler, "GET", "/readyz", "", "", ""), 200)
	token := login(t, server.Handler, "recipient")
	path := "/api/v1/notices/devices/" + uuid.NewString()
	assertStatus(t, request(server.Handler, "PUT", path, token, "", `{"token":"android-registration-fixture"}`), 204)
	store.(*infrastructure.Postgres).Close()
	assertStatus(t, request(server.Handler, "GET", "/readyz", "", "", ""), 503)
	assertStatus(t, request(server.Handler, "GET", "/healthz", "", "", ""), 200)
	assertStatus(t, request(server.Handler, "GET", "/api/v1/orders", token, "", ""), 503)
	assertStatus(t, request(server.Handler, "GET", "/api/v1/notices", token, "", ""), 503)
}

func TestExpirySettlesReservationsAndRemovesStaleLocation(t *testing.T) {
	store := infrastructure.NewMemoryStore()
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	demo := demoConfig()
	orders := application.NewService(store, demo.Catalog, demoBatchLimits(), clock, uuid.New)
	api := apiWithStore(store, clock)
	customer := login(t, api, "customer")
	helper := login(t, api, "helper")
	deadline := now.Add(20 * time.Minute)
	funded := fund(t, api, customer, create(t, api, customer, deadline))
	pending := "/api/v1/orders/" + create(t, api, customer, deadline).ID
	checkout := request(api, "POST", pending+"/checkout", customer, "checkout", `{"version":1}`)
	assertStatus(t, checkout, 200)
	payment := decodeBody[paymentResult](t, checkout).Payment.ID

	ready := fund(t, api, customer, create(t, api, customer, deadline))
	assertStatus(t, request(api, "POST", ready+"/claim", helper, "claim", `{"version":3,"advance_consent":true}`), 200)
	workflowAction(t, api, ready, helper, "start-shopping", 4, "", 200)
	testEvidence(t, api, ready, helper, "receipt", 5)
	workflowAction(t, api, ready, helper, "receipt", 6, `,"actual":87000,"reference":"EXPIRY-01"`, 200)
	workflowAction(t, api, ready, helper, "start-delivery", 7, "", 200)
	workflowAction(t, api, ready, helper, "position", 8, `,"latitude":95,"longitude":37`, 422)
	workflowAction(t, api, ready, helper, "position", 8, `,"latitude":55.41,"longitude":37.38`, 200)
	workflowAction(t, api, ready, helper, "stop-position", 8, "", 200)
	workflowAction(t, api, ready, helper, "position", 8, `,"latitude":55.42,"longitude":37.38`, 200)
	if got := request(api, "GET", ready+"/tracking", customer, "", "").Body.String(); !strings.Contains(got, "position") {
		t.Fatal("active position was not visible")
	}

	now = deadline
	if err := orders.Expire(t.Context()); err != nil {
		t.Fatal(err)
	}
	check := func(path, status string, refund int) {
		t.Helper()
		r := request(api, "GET", path, customer, "", "")
		assertStatus(t, r, 200)
		got := decodeBody[struct {
			Status   string
			Delivery struct{ Refund int }
		}](t, r)
		if got.Status != status || got.Delivery.Refund != refund {
			t.Errorf("status=%s refund=%d; want %s/%d", got.Status, got.Delivery.Refund, status, refund)
		}
	}
	check(funded, "cancelled", 115000)
	check(pending, "cancelled", 0)
	check(ready, "delivering", 0)
	late := request(api, "POST", "/api/v1/demo/payments/"+payment+"/confirm", customer, "late-confirm", "{}")
	assertStatus(t, late, 200)
	if result := decodeBody[paymentResult](t, late); result.Payment.Status != "voided" || result.Order.Status != "cancelled" {
		t.Fatalf("late confirmation restored a cancelled order: %+v", result)
	}
	if got := request(api, "GET", ready+"/tracking", customer, "", "").Body.String(); strings.Contains(got, "position") {
		t.Fatal("stale position remained visible")
	}
	readyID := uuid.MustParse(strings.TrimPrefix(ready, "/api/v1/orders/"))
	if err := store.View(t.Context(), func(tx application.Reader) error {
		order, _ := tx.Order(readyID)
		if order.Delivery.Position != nil {
			return fmt.Errorf("expired coordinates remained in storage")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffCodeLockAndReceiptReuse(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	store := infrastructure.NewMemoryStore()
	api := apiWithStore(store, func() time.Time { return now })
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helper := login(t, api, "helper")
	withReceipt := func(reference string, expected int) string {
		t.Helper()
		payload := strings.Replace(draft(now.Add(time.Hour)), "Молоко", "Яблоки", 1)
		draft := request(api, "POST", "/api/v1/orders", customer, "", payload)
		assertStatus(t, draft, 201)
		path := fund(t, api, customer, decodeBody[orderResult](t, draft))
		assertStatus(t, request(api, "POST", path+"/claim", helper, "claim", `{"version":3,"advance_consent":true}`), 200)
		workflowAction(t, api, path, helper, "start-shopping", 4, "", 200)
		testEvidence(t, api, path, helper, "receipt", 5)
		workflowAction(t, api, path, helper, "receipt", 6, fmt.Sprintf(`,"actual":87000,"reference":%q`, reference), expected)
		return path
	}
	path := withReceipt("ONCE-DEMO", 200)
	withReceipt("once-demo", 409)
	workflowAction(t, api, path, recipient, "start-delivery", 7, "", 409)
	workflowAction(t, api, path, helper, "dispute", 7, `,"reason":" "`, 422)
	workflowAction(t, api, path, helper, "start-delivery", 7, "", 200)
	workflowAction(t, api, path, helper, "arrive", 8, "", 200)
	workflowAction(t, api, path, helper, "submit-review", 9, "", 422)
	testEvidence(t, api, path, helper, "delivery", 9)
	workflowAction(t, api, path, helper, "submit-review", 10, "", 200)
	workflowAction(t, api, path, recipient, "accept-review", 11, `,"checks":[1]`, 422)
	workflowAction(t, api, path, recipient, "accept-review", 11, `,"checks":[0]`, 200)
	code := func(status int) string {
		r := request(api, "POST", path+"/code", recipient, "", "{}")
		assertStatus(t, r, status)
		return decodeBody[struct{ Code string }](t, r).Code
	}
	correct := code(200)
	bad := "000000"
	if correct == bad {
		bad = "111111"
	}
	for i := range 5 {
		r := request(api, "POST", path+"/actions/confirm-delivery", helper, fmt.Sprintf("bad-%d", i), fmt.Sprintf(`{"version":12,"code":%q}`, bad))
		assertStatus(t, r, 422)
	}
	workflowAction(t, api, path, helper, "confirm-delivery", 12, fmt.Sprintf(`,"code":%q`, correct), 429)
	code(429)
	now = now.Add(16 * time.Minute)
	workflowAction(t, api, path, helper, "confirm-delivery", 12, fmt.Sprintf(`,"code":%q`, code(200)), 200)
	for _, payload := range []string{`{"items":[]}`, `{"items":[1]}`} {
		assertStatus(t, request(api, "POST", path+"/replenish", recipient, "", payload), 422)
	}
	assertStatus(t, request(api, "POST", path+"/replenish", recipient, "", `{"items":[0]}`), 204)
	if got := request(api, "GET", "/api/v1/shelves", recipient, "", "").Body.String(); !strings.Contains(got, "Яблоки") {
		t.Fatal("receipt did not create the newly stocked item")
	}
}
