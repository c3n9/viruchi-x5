package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFCMNotificationPayload(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Message struct {
				Token        string
				Data         map[string]string
				Notification map[string]string
				Android      struct {
					TTL          string
					Notification map[string]string
				}
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		message := payload.Message
		if r.Method != http.MethodPost || message.Token != "test-token" ||
			len(message.Data) != 1 || message.Data["open_inbox"] != "true" ||
			message.Notification["title"] != "Выручи" || message.Notification["body"] != "В приложении новое событие" ||
			message.Android.TTL != "60s" || message.Android.Notification["visibility"] != "PRIVATE" ||
			message.Android.Notification["channel_id"] != channel {
			t.Errorf("unexpected FCM payload: %+v", message)
		}
		code := int(status.Load())
		w.WriteHeader(code)
		if code == http.StatusNotFound {
			fmt.Fprint(w, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`)
		}
	}))
	defer server.Close()
	sender := FCM{client: server.Client(), endpoint: server.URL}
	send := func() error { return sender.Send(context.Background(), "test-token", time.Minute) }
	if err := send(); err != nil {
		t.Fatal(err)
	}
	status.Store(http.StatusNotFound)
	if err := send(); !errors.Is(err, ErrUnregistered) {
		t.Fatalf("expected unregistered: %v", err)
	}
	status.Store(http.StatusServiceUnavailable)
	if err := send(); err == nil || errors.Is(err, ErrUnregistered) {
		t.Fatalf("expected retryable provider error: %v", err)
	}
}
