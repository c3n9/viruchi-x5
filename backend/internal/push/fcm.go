package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2/google"
)

const channel = "vyruchi-order-events"

type FCM struct {
	client   *http.Client
	endpoint string
}

func NewFCM(ctx context.Context, project string) (*FCM, error) {
	client, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		return nil, fmt.Errorf("FCM application credentials: %w", err)
	}
	return &FCM{client: client, endpoint: "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(project) + "/messages:send"}, nil
}

func (f *FCM) Send(ctx context.Context, token string, ttl time.Duration) error {
	payload := map[string]any{"message": map[string]any{
		"token":        token,
		"data":         map[string]string{"open_inbox": "true"},
		"notification": map[string]string{"title": "Выручи", "body": "В приложении новое событие"},
		"android": map[string]any{
			"priority": "HIGH",
			"ttl":      fmt.Sprintf("%ds", int64(ttl.Round(time.Second)/time.Second)),
			"notification": map[string]string{
				"tag": channel, "channel_id": channel, "visibility": "PRIVATE",
				"icon": "ic_notice",
			},
		},
	}}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := f.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var details struct {
		Error struct {
			Details []struct {
				Code string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&details)
	for _, detail := range details.Error.Details {
		if detail.Code == "UNREGISTERED" || detail.Code == "SENDER_ID_MISMATCH" {
			return ErrUnregistered
		}
	}
	return fmt.Errorf("FCM returned HTTP %d", response.StatusCode)
}
