package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
)

func workflowAction(t *testing.T, api http.Handler, path, token, action string, version int, fields string, want int) map[string]any {
	t.Helper()
	payload := fmt.Sprintf(`{"version":%d%s}`, version, fields)
	response := request(api, "POST", path+"/actions/"+action, token, action+fmt.Sprint(version)+fieldsKey(fields), payload)
	assertStatus(t, response, want)
	return decodeBody[map[string]any](t, response)
}

func fieldsKey(fields string) string {
	var result uint32
	for _, value := range fields {
		result = result*31 + uint32(value)
	}
	return fmt.Sprint(result)
}

func testEvidence(t *testing.T, api http.Handler, path, token, kind string, version int) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("PUT", path+"/evidence/"+kind, &data)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Order-Version", fmt.Sprint(version))
	r.Header.Set("Idempotency-Key", "photo-"+kind)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	assertStatus(t, w, 200)
}

func TestHandoffWithEvidenceAndEscrow(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	t.Run("configured store", func(t *testing.T) {
		checkHandoffWithEvidenceAndEscrow(t, testAPI(t, func() time.Time { return now }), now)
	})
	t.Run("in memory", func(t *testing.T) {
		checkHandoffWithEvidenceAndEscrow(t, apiWithStore(infrastructure.NewMemoryStore(), func() time.Time { return now }), now)
	})
}

func checkHandoffWithEvidenceAndEscrow(t *testing.T, api http.Handler, now time.Time) {
	t.Helper()
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helper := login(t, api, "helper")
	outsider := login(t, api, "helper-2")
	const orders = "/api/v1/orders"
	payload := strings.Replace(draft(now.Add(time.Hour)), `"window_end":`, `"address":"Зелёный посёлок, Садовая, 7","window_end":`, 1)
	first := request(api, "POST", orders, customer, "new-order", payload)
	assertStatus(t, first, 201)
	if retry := request(api, "POST", orders, customer, "new-order", payload); retry.Body.String() != first.Body.String() {
		t.Fatal("create retry changed the original order")
	}
	path := fund(t, api, customer, decodeBody[orderResult](t, first))
	items := assertOrderCount(t, api, helper, 1)
	far := request(api, "GET", orders+"/nearby?latitude=59.9&longitude=30.3&radius_m=2500", helper, "", "")
	assertStatus(t, far, 200)
	if got := decodeBody[struct {
		Items []any `json:"items"`
	}](t, far); len(got.Items) > 0 {
		t.Fatal("feed returned orders outside the radius")
	}
	for _, key := range []string{"address", "customer_id", "payment_id", "delivery", "events"} {
		if _, ok := items[0][key]; ok {
			t.Fatalf("nearby leaked %s", key)
		}
	}
	assertStatus(t, request(api, "POST", path+"/claim", helper, "take", `{"version":3,"advance_consent":true}`), 200)
	workflowAction(t, api, path, helper, "start-shopping", 4, "", 200)
	assertStatus(t, request(api, "POST", path+"/code", recipient, "", `{}`), 409)
	workflowAction(t, api, path, helper, "receipt", 5, `,"actual":87000,"reference":"DEMO-001"`, 422)
	testEvidence(t, api, path, helper, "receipt", 5)
	workflowAction(t, api, path, helper, "receipt", 6, `,"actual":101000,"reference":"DEMO-001"`, 422)
	workflowAction(t, api, path, helper, "receipt", 6, `,"actual":87000,"reference":"DEMO-001"`, 200)
	workflowAction(t, api, path, helper, "start-delivery", 7, "", 200)
	assertStatus(t, request(api, "GET", path+"/tracking", outsider, "", ""), 404)
	workflowAction(t, api, path, helper, "position", 8, `,"latitude":55.777777,"longitude":37.612345`, 200)
	response := request(api, "GET", path+"/tracking", recipient, "", "")
	assertStatus(t, response, 200)
	if body := decodeBody[map[string]any](t, response); body["position"] == nil || strings.Contains(response.Body.String(), "55.777777") {
		t.Fatalf("unsafe tracking projection: %s", response.Body)
	}
	workflowAction(t, api, path, helper, "delay", 8, "", 200)
	workflowAction(t, api, path, helper, "arrive", 9, "", 200)
	if got := request(api, "GET", path+"/tracking", recipient, "", ""); strings.Contains(got.Body.String(), "position") {
		t.Fatalf("position available after arrival: %s", got.Body)
	}
	testEvidence(t, api, path, helper, "delivery", 10)
	workflowAction(t, api, path, helper, "submit-review", 11, "", 200)
	assertStatus(t, request(api, "GET", path+"/evidence/delivery", outsider, "", ""), 404)
	evidence := request(api, "GET", path+"/evidence/delivery", recipient, "", "")
	assertStatus(t, evidence, 200)
	if evidence.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("photo was not normalized: %v", evidence.Header())
	}
	workflowAction(t, api, path, customer, "accept-review", 12, `,"checks":[0]`, 409)
	workflowAction(t, api, path, recipient, "accept-review", 12, `,"checks":[]`, 422)
	accepted := workflowAction(t, api, path, recipient, "accept-review", 12, `,"checks":[0]`, 200)
	if accepted["delivery"].(map[string]any)["payout"] != float64(0) {
		t.Fatal("settled before code")
	}
	assertStatus(t, request(api, "POST", path+"/code", customer, "", `{}`), 404)
	codeResponse := request(api, "POST", path+"/code", recipient, "", `{}`)
	assertStatus(t, codeResponse, 200)
	var key struct {
		Code string `json:"code"`
	}
	key = decodeBody[struct {
		Code string `json:"code"`
	}](t, codeResponse)
	codeField := fmt.Sprintf(`,"code":%q`, key.Code)
	badCode := "000000"
	if key.Code == badCode {
		badCode = "999999"
	}
	workflowAction(t, api, path, helper, "confirm-delivery", 13, fmt.Sprintf(`,"code":%q`, badCode), 422)
	settled := workflowAction(t, api, path, helper, "confirm-delivery", 13, codeField, 200)
	payment := settled["delivery"].(map[string]any)
	if settled["status"] != "completed" || payment["payout"] != float64(102000) || payment["refund"] != float64(13000) {
		t.Fatalf("unexpected settlement: %v", settled)
	}
	workflowAction(t, api, path, helper, "confirm-delivery", 13, codeField, 200)
	assertStatus(t, request(api, "POST", path+"/replenish", recipient, "", `{"items":[0]}`), 204)
	stock := request(api, "GET", "/api/v1/shelves", recipient, "", "")
	assertStatus(t, stock, 200)
	if !strings.Contains(stock.Body.String(), "in_stock") {
		t.Fatal("accepted groceries did not update stock")
	}
	assertStatus(t, request(api, "POST", path+"/replenish", recipient, "", `{"items":[0]}`), 204)
	if again := request(api, "GET", "/api/v1/shelves", recipient, "", ""); again.Body.String() != stock.Body.String() {
		t.Fatal("retry changed already replenished stock")
	}
}

func TestSelfOrderCancellationAndManualDispute(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helper := login(t, api, "helper")
	moderator := login(t, api, "moderator")
	catalog := demoConfig().Catalog
	self := strings.Replace(draft(now.Add(time.Hour)), catalog.RecipientID.String(), catalog.CustomerID.String(), 1)
	created := request(api, "POST", "/api/v1/orders", customer, "self", self)
	assertStatus(t, created, 201)
	path := fund(t, api, customer, decodeBody[orderResult](t, created))
	assertStatus(t, request(api, "GET", path, recipient, "", ""), 404)
	cancel := workflowAction(t, api, path, customer, "cancel", 3, "", 200)
	if cancel["status"] != "cancelled" || cancel["delivery"].(map[string]any)["refund"] != float64(115000) {
		t.Fatalf("funded cancellation did not refund the reservation: %v", cancel)
	}

	path = fund(t, api, customer, create(t, api, customer, now.Add(time.Hour)))
	assertStatus(t, request(api, "GET", path, moderator, "", ""), 404)
	assertStatus(t, request(api, "POST", path+"/claim", helper, "dispute-claim", `{"version":3,"advance_consent":true}`), 200)
	workflowAction(t, api, path, helper, "start-shopping", 4, "", 200)
	testEvidence(t, api, path, helper, "receipt", 5)
	workflowAction(t, api, path, helper, "receipt", 6, `,"actual":87000,"reference":"DEMO-DISPUTE"`, 200)
	dispute := workflowAction(t, api, path, recipient, "dispute", 7, `,"reason":"Одна позиция не приехала"`, 200)
	if dispute["delivery"].(map[string]any)["payout"] != float64(0) {
		t.Fatal("open dispute released escrow")
	}
	result := workflowAction(t, api, path, moderator, "resolve-refund", 8, "", 200)
	payment := result["delivery"].(map[string]any)
	if result["status"] != "completed" || payment["payout"] != float64(87000) || payment["refund"] != float64(28000) {
		t.Fatalf("manual resolution did not refund remaining advance and reward: %v", result)
	}
	assertStatus(t, request(api, "POST", path+"/replenish", recipient, "", `{"items":[0]}`), 404)
}

func TestShelfScopesAndNoticePrivacy(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helper := login(t, api, "helper")
	catalog := demoConfig().Catalog
	const shelf = "/api/v1/shelves"
	items := shelf + "/" + catalog.RecipientID.String() + "/items"
	secret := `{"name":"Личный запас","category":"medicine","status":"running_low","version":0}`
	assertStatus(t, request(api, "PUT", items, recipient, "", secret), 200)
	assertStatus(t, request(api, "GET", shelf, helper, "", ""), 403)
	assertStatus(t, request(api, "PUT", items, customer, "", secret), 403)
	invite := request(api, "POST", shelf+"/invitations", recipient, "", fmt.Sprintf(`{"member":%q,"food":"view"}`, catalog.CustomerID.String()))
	assertStatus(t, invite, 201)
	accept := shelf + "/invitations/" + decodeBody[map[string]any](t, invite)["id"].(string) + "/accept"
	assertStatus(t, request(api, "POST", accept, helper, "", `{}`), 403)
	assertStatus(t, request(api, "POST", accept, customer, "", `{}`), 204)
	shared := request(api, "GET", shelf, customer, "", "")
	assertStatus(t, shared, 200)
	if strings.Contains(shared.Body.String(), "Личный запас") || !strings.Contains(shared.Body.String(), catalog.RecipientID.String()) {
		t.Fatalf("unexpected section projection: %s", shared.Body)
	}
	assertStatus(t, request(api, "DELETE", shelf+"/shares/"+catalog.CustomerID.String()+"?category=food", recipient, "", ""), 204)
	if got := request(api, "GET", shelf, customer, "", ""); strings.Contains(got.Body.String(), catalog.RecipientID.String()) {
		t.Fatalf("revoked shelf remains visible: %s", got.Body)
	}
	if got := request(api, "GET", "/api/v1/notices", customer, "", ""); strings.Contains(got.Body.String(), "Личный запас") {
		t.Fatalf("private stock leaked to notices: %s", got.Body)
	}
}

func TestPostgresSurvivesReopen(t *testing.T) {
	dsn := testSchema(t)
	now := func() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }
	first := openTestStore(t, dsn)
	api := apiWithStore(first, now)
	token := login(t, api, "customer")
	path := fund(t, api, token, create(t, api, token, now().Add(time.Hour)))
	key := first.CodeKey()
	first.Close()
	next := openTestStore(t, dsn)
	if key != next.CodeKey() {
		t.Fatal("verification key changed after reopening PostgreSQL")
	}
	api = apiWithStore(next, now)
	token = login(t, api, "customer")
	got := request(api, "GET", path, token, "", "")
	assertStatus(t, got, 200)
	if order := decodeBody[orderResult](t, got); order.Status != "open" || order.Version != 3 {
		t.Fatalf("lost order after reopening: %+v", order)
	}
}
