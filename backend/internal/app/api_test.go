package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	orderhttp "github.com/c3n9/viruchi-x5/backend/internal/orders/delivery/http"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

func TestAPIComposition(t *testing.T) {
	if err := fx.ValidateApp(fx.Supply(Config{}), APIModule); err != nil {
		t.Fatal(err)
	}
	app := fxtest.New(t, fx.Supply(Config{Address: "127.0.0.1:0"}), APIModule)
	app.RequireStart().RequireStop()
	if _, err := newServer(nil, Config{Address: "0.0.0.0:8080"}, nil); err == nil {
		t.Fatal("demo server accepted a public bind address")
	}
}

func TestDemoOrderFromDraftToClaim(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helpers := []string{login(t, api, "helper"), login(t, api, "helper-2")}
	const orders = "/api/v1/orders"
	assertStatus(t, request(api, "GET", orders+"/nearby", "", "", ""), 401)
	assertStatus(t, request(api, "GET", orders+"/nearby", customer, "", ""), 403)

	first := create(t, api, customer, now.Add(time.Hour))
	path := orders + "/" + first.ID
	assertStatus(t, request(api, "GET", path, recipient, "", ""), 200)
	assertStatus(t, request(api, "GET", path, helpers[0], "", ""), 404)
	assertOrderCount(t, api, helpers[0], 0)
	claim := `{"version":3,"advance_consent":true}`
	assertStatus(t, request(api, "POST", path+"/claim", helpers[0], "claim-unfunded", claim), 404)
	assertStatus(t, request(api, "POST", path+"/checkout", customer, "", `{"version":1}`), 400)

	checkout := request(api, "POST", path+"/checkout", customer, "checkout", `{"version":1}`)
	assertStatus(t, checkout, 200)
	pending := decodeBody[paymentResult](t, checkout)
	if pending.Order.Status != "awaiting_payment" || pending.Order.Version != 2 || pending.Payment.Status != "pending" ||
		pending.Payment.Amount != 115000 || pending.Payment.Currency != "RUB" || !pending.Payment.Demo {
		t.Fatalf("unexpected pending payment: %+v", pending)
	}
	assertOrderCount(t, api, helpers[0], 0)
	assertStatus(t, request(api, "POST", path+"/checkout", customer, "checkout", `{"version":2}`), 409)
	confirm := "/api/v1/demo/payments/" + pending.Payment.ID + "/confirm"
	assertStatus(t, request(api, "POST", confirm, recipient, "confirm", `{}`), 403)
	funded := request(api, "POST", confirm, customer, "confirm", `{}`)
	assertStatus(t, funded, 200)
	result := decodeBody[paymentResult](t, funded)
	if result.Order.Status != "open" || result.Order.Version != 3 || result.Payment.Status != "funded" {
		t.Fatalf("unexpected funded order: %+v", result)
	}
	if retry := request(api, "POST", confirm, customer, "confirm", `{}`); retry.Body.String() != funded.Body.String() {
		t.Fatal("payment retry changed the original result")
	}
	if retry := request(api, "POST", path+"/checkout", customer, "checkout", `{"version":1}`); retry.Body.String() != checkout.Body.String() {
		t.Fatal("checkout retry changed the original result")
	}

	nearby := assertOrderCount(t, api, helpers[0], 1)
	for _, field := range []string{"address_id", "recipient_id", "helper_id"} {
		if _, ok := nearby[0][field]; ok {
			t.Fatalf("nearby leaked %s", field)
		}
	}
	assertStatus(t, request(api, "POST", path+"/claim", helpers[0], "no-consent", `{"version":3,"advance_consent":false}`), 422)
	assertStatus(t, request(api, "POST", path+"/claim", helpers[0], "stale", `{"version":2,"advance_consent":true}`), 409)

	start := make(chan struct{})
	type claimAttempt struct {
		help     int
		response *httptest.ResponseRecorder
	}
	results := make(chan claimAttempt, len(helpers))
	for i, helper := range helpers {
		go func() {
			<-start
			results <- claimAttempt{i, request(api, "POST", path+"/claim", helper, "race", claim)}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.response.Code != 200 {
		winner, loser = loser, winner
	}
	assertStatus(t, winner.response, 200)
	assertStatus(t, loser.response, 409)
	if body := decodeBody[map[string]any](t, loser.response); body["code"] != "ORDER_ALREADY_CLAIMED" {
		t.Fatalf("unexpected losing response: %v", body)
	}
	if got := decodeBody[orderResult](t, winner.response); got.Status != "claimed" || got.Version != 4 {
		t.Fatalf("unexpected claimed order: %+v", got)
	}
	winnerToken := helpers[winner.help]
	if retry := request(api, "POST", path+"/claim", winnerToken, "race", claim); retry.Body.String() != winner.response.Body.String() {
		t.Fatal("claim retry changed the original result")
	}
	assertOrderCount(t, api, winnerToken, 0)
	assertStatus(t, request(api, "GET", path, winnerToken, "", ""), 200)
	assertStatus(t, request(api, "GET", path, helpers[loser.help], "", ""), 404)

	secondPath := fund(t, api, customer, create(t, api, customer, now.Add(time.Hour)))
	assertOrderCount(t, api, winnerToken, 1)
	now = now.Add(time.Hour)
	assertStatus(t, request(api, "GET", path, customer, "", ""), 401)
	freshHelper := login(t, api, "helper-2")
	assertOrderCount(t, api, freshHelper, 0)
	assertStatus(t, request(api, "POST", secondPath+"/claim", freshHelper, "expired-order", claim), 409)
}

func TestClaimCompatibleOrdersAndCapacity(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	helper := login(t, api, "helper")
	const claim = `{"version":3,"advance_consent":true}`
	prepare := func(start, end time.Time, weight int) string {
		t.Helper()
		payload := strings.Replace(draft(end), `"window_end":`, fmt.Sprintf(`"weight_grams":%d,"window_start":%q,"window_end":`, weight, start.Format(time.RFC3339)), 1)
		resp := request(api, "POST", "/api/v1/orders", customer, "", payload)
		assertStatus(t, resp, 201)
		return fund(t, api, customer, decodeBody[orderResult](t, resp)) + "/claim"
	}
	first := prepare(now, now.Add(time.Hour), 2000)
	assertStatus(t, request(api, "POST", first, helper, "batch", claim), 200)
	otherWindow := prepare(now.Add(time.Hour), now.Add(2*time.Hour), 500)
	assertProblem(t, request(api, "POST", otherWindow, helper, "batch", claim), "HELPER_ROUTE_INCOMPATIBLE")
	second := prepare(now, now.Add(time.Hour), 1500)
	assertStatus(t, request(api, "POST", second, helper, "batch", claim), 200)
	heavy := prepare(now, now.Add(time.Hour), 501)
	assertProblem(t, request(api, "POST", heavy, helper, "batch", claim), "HELPER_BATCH_FULL")
	third := prepare(now, now.Add(time.Hour), 250)
	fourth := prepare(now, now.Add(time.Hour), 250)
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, path := range []string{third, fourth} {
		go func() {
			<-start
			responses <- request(api, "POST", path, helper, "batch", claim)
		}()
	}
	close(start)
	a, b := <-responses, <-responses
	if a.Code != 200 {
		a, b = b, a
	}
	assertStatus(t, a, 200)
	assertProblem(t, b, "HELPER_BATCH_FULL")
}

func TestOrderRequestValidation(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	path := "/api/v1/orders"
	good := draft(now.Add(time.Hour))
	for _, test := range []struct {
		name string
		body string
		want int
	}{
		{"unknown field", strings.Replace(good, `"reward":15000`, `"reward":15000,"payment_status":"funded"`, 1), 400},
		{"trailing body", good + `{}`, 400},
		{"null body", `null`, 400},
		{"other address", strings.Replace(good, "000000000003", "000000000099", 1), 403},
		{"past deadline", draft(now), 422},
		{"price overflow", strings.Replace(good, `"expected_max_price":11000`, `"expected_max_price":9223372036854775807`, 1), 422},
		{"reward overflow", strings.Replace(good, `"reward":15000`, `"reward":9223372036854775807`, 1), 422},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertStatus(t, request(api, "POST", path, customer, "", test.body), test.want)
		})
	}
}

type orderResult struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Version int    `json:"version"`
}

type paymentResult struct {
	Order   orderResult `json:"order"`
	Payment struct {
		ID, Currency, Status string
		Amount               int64
		Demo                 bool
	} `json:"payment"`
}

func apiWithStore(store application.UnitOfWork, now func() time.Time) http.Handler {
	config := demoConfig()
	service := application.NewService(store, config.Catalog, demoBatchLimits(), now, uuid.New)
	roads, err := infrastructure.NewDemoRoads()
	if err != nil {
		panic(err)
	}
	return orderhttp.New(service, config, now, roads).Handler()
}

func testAPI(t *testing.T, now func() time.Time) http.Handler {
	t.Helper()
	if os.Getenv("VYRUCHI_TEST_DATABASE_URL") == "" {
		return apiWithStore(infrastructure.NewMemoryStore(), now)
	}
	return apiWithStore(openTestStore(t, testSchema(t)), now)
}

func testSchema(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("VYRUCHI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set VYRUCHI_TEST_DATABASE_URL to run PostgreSQL tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + "search_path=" + schema
}

func openTestStore(t *testing.T, dsn string) *infrastructure.Postgres {
	t.Helper()
	store, err := infrastructure.OpenPostgres(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	return store
}
func request(handler http.Handler, method, path, token, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status = %d, want %d, response: %s", response.Code, want, response.Body.String())
	}
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, code string) {
	t.Helper()
	assertStatus(t, response, 409)
	if got := decodeBody[map[string]any](t, response)["code"]; got != code {
		t.Fatalf("problem code = %s, want %s", got, code)
	}
}

func decodeBody[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var output T
	if err := json.Unmarshal(response.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	return output
}

func login(t *testing.T, api http.Handler, profile string) string {
	t.Helper()
	response := request(api, "POST", "/api/v1/auth/demo-login", "", "", fmt.Sprintf(`{"profile":%q}`, profile))
	assertStatus(t, response, 200)
	return decodeBody[struct {
		Token string `json:"access_token"`
	}](t, response).Token
}

func create(t *testing.T, api http.Handler, token string, deadline time.Time) orderResult {
	t.Helper()
	response := request(api, "POST", "/api/v1/orders", token, "", draft(deadline))
	assertStatus(t, response, 201)
	order := decodeBody[orderResult](t, response)
	if order.ID == "" || order.Status != "draft" || order.Version != 1 {
		t.Fatalf("unexpected draft: %+v", order)
	}
	return order
}

func fund(t *testing.T, api http.Handler, token string, order orderResult) string {
	t.Helper()
	path := "/api/v1/orders/" + order.ID
	pending := request(api, "POST", path+"/checkout", token, "checkout", `{"version":1}`)
	assertStatus(t, pending, 200)
	id := decodeBody[paymentResult](t, pending).Payment.ID
	assertStatus(t, request(api, "POST", "/api/v1/demo/payments/"+id+"/confirm", token, "confirm", `{}`), 200)
	return path
}

func draft(deadline time.Time) string {
	return fmt.Sprintf(`{
		"recipient_id":"00000000-0000-4000-8000-000000000002",
		"address_id":"00000000-0000-4000-8000-000000000003",
		"store_id":"00000000-0000-4000-8000-000000000004",
		"items":[{"name":"Молоко","quantity":2,"unit":"шт","expected_max_price":11000,"substitutions_allowed":false}],
		"item_budget":100000,"reward":15000,"window_end":%q
	}`, deadline.Format(time.RFC3339))
}

func assertOrderCount(t *testing.T, api http.Handler, helperToken string, count int) []map[string]any {
	t.Helper()
	response := request(api, "GET", "/api/v1/orders/nearby", helperToken, "", "")
	assertStatus(t, response, 200)
	orders := decodeBody[struct {
		Items []map[string]any `json:"items"`
	}](t, response).Items
	if len(orders) != count {
		t.Fatalf("nearby order count = %d, want %d", len(orders), count)
	}
	return orders
}
