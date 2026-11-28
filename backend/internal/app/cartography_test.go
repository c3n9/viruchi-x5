package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
)

type testRoute struct {
	Store [2]float64      `json:"store"`
	Path  domain.RoadPath `json:"path"`
	Stops []struct {
		Order string     `json:"order_id"`
		Point [2]float64 `json:"point"`
	} `json:"stops"`
}

func TestRoadRoutesKeepStopsPrivate(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	api := testAPI(t, func() time.Time { return now })
	customer := login(t, api, "customer")
	recipient := login(t, api, "recipient")
	helper := login(t, api, "helper")
	otherHelper := login(t, api, "helper-2")
	const active = "/api/v1/routes/active"
	assertStatus(t, request(api, "GET", active, "", "", ""), 401)
	assertStatus(t, request(api, "GET", active, recipient, "", ""), 403)

	var orders []string
	areas := make(map[domain.Point]bool)
	for house := 1; len(orders) < 3 && house <= 30; house++ {
		address := fmt.Sprintf("Зелёный посёлок, Демо-улица, %d", house)
		area := domain.DemoDeliveryArea(address)
		if areas[area] {
			continue
		}
		areas[area] = true
		body := draft(now.Add(time.Hour + time.Duration(house)*time.Minute))
		body = strings.Replace(body, `"window_end":`, fmt.Sprintf(`"address":%q,"window_end":`, address), 1)
		created := request(api, "POST", "/api/v1/orders", customer, "", body)
		assertStatus(t, created, 201)
		order := decodeBody[orderResult](t, created)
		path := fund(t, api, customer, order)
		orders = append(orders, order.ID)
		assertStatus(t, request(api, "POST", path+"/claim", helper, "route", `{"version":3,"advance_consent":true}`), 200)
	}
	if len(orders) != 3 {
		t.Fatal("test addresses did not cover all demo road stops")
	}

	got := request(api, "GET", active, helper, "", "")
	assertStatus(t, got, 200)
	plan := decodeBody[testRoute](t, got)
	if len(plan.Stops) != len(orders) || len(plan.Path.Geometry) <= len(orders)+1 ||
		plan.Path.DistanceMeters <= 0 || plan.Path.DurationSeconds <= 0 || plan.Path.Geometry[0] != plan.Store {
		t.Fatalf("missing road geometry or stops: %+v", plan)
	}
	for i, stop := range plan.Stops {
		if stop.Order != orders[i] {
			t.Fatalf("unexpected delivery order: %v", plan.Stops)
		}
	}
	if plan.Path.Geometry[len(plan.Path.Geometry)-1] != plan.Stops[2].Point {
		t.Fatal("combined road geometry ends at the wrong stop")
	}
	other := request(api, "GET", active, otherHelper, "", "")
	assertStatus(t, other, 200)
	if len(decodeBody[testRoute](t, other).Stops) != 0 {
		t.Fatal("another helper obtained assigned stops")
	}

	tracking := "/api/v1/orders/" + orders[1] + "/tracking"
	assertStatus(t, request(api, "GET", tracking, otherHelper, "", ""), 404)
	view := request(api, "GET", tracking, recipient, "", "")
	assertStatus(t, view, 200)
	single := decodeBody[struct {
		Route testRoute `json:"route"`
	}](t, view).Route
	if len(single.Stops) != 1 || single.Stops[0] != plan.Stops[1] || len(single.Path.Geometry) < 3 {
		t.Fatalf("recipient received an unexpected route: %+v", single)
	}
	for _, unrelated := range []int{0, 2} {
		if strings.Contains(view.Body.String(), orders[unrelated]) {
			t.Fatal("recipient obtained another order's route ID")
		}
		point, _ := json.Marshal(plan.Stops[unrelated].Point)
		if strings.Contains(view.Body.String(), `"point":`+string(point)) {
			t.Fatal("recipient obtained another order's marker")
		}
	}

	path := strings.TrimSuffix(tracking, "/tracking")
	workflowAction(t, api, path, helper, "start-shopping", 4, "", 200)
	testEvidence(t, api, path, helper, "receipt", 5)
	workflowAction(t, api, path, helper, "receipt", 6, `,"actual":87000,"reference":"MAP-RECEIPT"`, 200)
	workflowAction(t, api, path, helper, "start-delivery", 7, "", 200)
	workflowAction(t, api, path, helper, "arrive", 8, "", 200)
	remaining := request(api, "GET", active, helper, "", "")
	assertStatus(t, remaining, 200)
	route := decodeBody[testRoute](t, remaining)
	if len(route.Stops) != 2 || route.Stops[0].Order != orders[0] || route.Stops[1].Order != orders[2] {
		t.Fatalf("arrived visit stayed in the active route: %+v", route.Stops)
	}
}
