package orderhttp

import (
	"errors"
	"net/http"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/push"
)

func (a *API) EnablePush(service *push.Service) { a.push = service }

func (a *API) pushDevice(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	if a.push == nil {
		writeProblem(w, http.StatusServiceUnavailable, "push-disabled", "Фоновые уведомления не настроены на сервере")
		return
	}
	id, ok := resourceID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		noContent(w, a.push.Unregister(r.Context(), id, actor.ID))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &input) {
		return
	}
	err := a.push.Register(r.Context(), id, actor.ID, input.Token)
	if errors.Is(err, push.ErrInvalidDevice) {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-push-device", "Не удалось зарегистрировать устройство Android")
		return
	}
	noContent(w, err)
}
