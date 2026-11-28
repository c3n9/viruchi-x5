package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	orderhttp "github.com/c3n9/viruchi-x5/backend/internal/orders/delivery/http"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/infrastructure"
	"github.com/c3n9/viruchi-x5/backend/internal/push"
	"github.com/google/uuid"
)

type recordingPush struct {
	mu     sync.Mutex
	tokens []string
	err    error
}

func (r *recordingPush) Send(_ context.Context, token string, _ time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens = append(r.tokens, token)
	return r.err
}

func TestAndroidPushDeviceLifecycle(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t, testSchema(t))
	demo := demoConfig()
	orders := application.NewService(store, demo.Catalog, demoBatchLimits(), time.Now, uuid.New)
	roads, err := infrastructure.NewDemoRoads()
	if err != nil {
		t.Fatal(err)
	}
	api := orderhttp.New(orders, demo, time.Now, roads)
	handler := api.Handler()
	customer := login(t, handler, "customer")
	recipient := login(t, handler, "recipient")
	helper := login(t, handler, "helper")
	const token = "registration-token-from-android"
	device := "/api/v1/notices/devices/" + uuid.NewString()
	body := fmt.Sprintf(`{"token":%q}`, token)

	assertStatus(t, request(handler, http.MethodPut, device, customer, "", body), 503)
	sender := &recordingPush{}
	service := push.New(store, orders, sender, demo.Profiles)
	api.EnablePush(service)

	assertStatus(t, request(handler, http.MethodPut, device, "", "", body), 401)
	assertStatus(t, request(handler, http.MethodPut, device, customer, "", `{"token":"short"}`), 422)
	path := fund(t, handler, customer, create(t, handler, customer, time.Now().Add(time.Hour)))
	assertStatus(t, request(handler, http.MethodPut, device, recipient, "", body), 204)
	dispatch := func() {
		t.Helper()
		if err := service.Dispatch(ctx); err != nil {
			t.Fatal(err)
		}
	}
	dispatch()
	if len(sender.tokens) != 0 {
		t.Fatal("registration replayed historical events")
	}

	assertStatus(t, request(handler, http.MethodPost, path+"/claim", helper, "push-take", `{"version":3,"advance_consent":true}`), 200)
	workflowAction(t, handler, path, helper, "start-shopping", 4, "", 200)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- service.Dispatch(ctx) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if len(sender.tokens) != 1 || sender.tokens[0] != token {
		t.Fatalf("expected one delivery of the latest order event, got %d", len(sender.tokens))
	}

	assertStatus(t, request(handler, http.MethodPut, device, recipient, "", body), 204)
	dispatch()
	if len(sender.tokens) != 1 {
		t.Fatal("registration refresh replayed a delivered event")
	}
	assertStatus(t, request(handler, http.MethodDelete, device, customer, "", ""), 204)
	devices, err := store.PushDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].ActorID != demo.Catalog.RecipientID {
		t.Fatalf("another actor removed the device: count=%d err=%v", len(devices), err)
	}

	assertStatus(t, request(handler, http.MethodPut, device, customer, "", body), 204)
	dispatch()
	if len(sender.tokens) != 1 {
		t.Fatal("switching profiles replayed historical notices")
	}

	sender.err = errors.New("temporary delivery failure")
	path = fund(t, handler, customer, create(t, handler, customer, time.Now().Add(time.Hour)))
	dispatch()
	dispatch()
	if len(sender.tokens) != 2 {
		t.Fatalf("retry ignored backoff: got %d sends", len(sender.tokens))
	}
	sender.err = push.ErrUnregistered
	assertStatus(t, request(handler, http.MethodPost, path+"/claim", helper, "next-claim", `{"version":3,"advance_consent":true}`), 200)
	dispatch()
	devices, err = store.PushDevices(ctx)
	if err != nil || len(devices) != 0 {
		t.Fatalf("invalid FCM registration was retained: count=%d err=%v", len(devices), err)
	}
}

func TestPushCompletionRespectsCurrentLease(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t, testSchema(t))
	id := uuid.New()
	if err := store.SavePushDevice(ctx, id, demoConfig().Catalog.CustomerID, "registration-token-fixture"); err != nil {
		t.Fatal(err)
	}
	devices, err := store.PushDevices(ctx)
	if err != nil || len(devices) != 1 {
		t.Fatalf("expected a device: count=%d err=%v", len(devices), err)
	}
	device := devices[0]
	notice := application.Notice{ID: "delivery-lease", At: time.Now()}
	claim := func(want int) {
		t.Helper()
		if got, err := store.ClaimPush(ctx, device, notice); got != want || err != nil {
			t.Fatalf("claim = %d, %v; want %d", got, err, want)
		}
	}
	finish := func(attempt int, sent bool) {
		t.Helper()
		if err := store.FinishPush(ctx, device, notice.ID, attempt, sent, 0); err != nil {
			t.Fatal(err)
		}
	}
	claim(1)
	finish(1, false)
	claim(2)
	finish(1, false)
	claim(0)
	finish(2, true)
	claim(0)
}
