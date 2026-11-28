package orderhttp

import (
	"bytes"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (a *API) list(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	orders, err := a.orders.List(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]orderView, 0, len(orders))
	for _, order := range orders {
		view := orderResponse(order, true)
		if order.CustomerID != actor.ID {
			view.PaymentID = nil
		}
		items = append(items, view)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *API) action(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input application.Command
	id, key, ok := mutation(w, r, &input)
	if !ok || !validVersion(w, input.Version) {
		return
	}
	action := chi.URLParam(r, "action")
	if action == "receipt-photo" || action == "delivery-photo" {
		writeError(w, application.ErrNotFound)
		return
	}
	order, err := a.orders.Act(r.Context(), actor, id, action, key, input)
	if err != nil {
		writeError(w, err)
		return
	}
	view := orderResponse(order, true)
	if order.CustomerID != actor.ID {
		view.PaymentID = nil
	}
	writeJSON(w, 200, view)
}

func (a *API) issueCode(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if !ok || !decode(w, r, &struct{}{}) {
		return
	}
	code, err := a.orders.IssueCode(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"code": code, "expires_in": 900})
}

func (a *API) tracking(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if !ok {
		return
	}
	order, err := a.orders.Get(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !order.Participant(actor.ID) {
		writeError(w, application.ErrNotFound)
		return
	}
	out := map[string]any{"status": order.Status, "delayed": order.Delivery.Delayed}
	if order.HelperID != uuid.Nil {
		out["route"] = a.routeProjection([]domain.Order{order})
	}
	pos := order.Delivery.Position
	if order.Status == domain.Delivering && pos != nil && a.now().Sub(pos.At) < 2*time.Minute {
		const grid = 300.0
		out["position"] = map[string]any{"latitude": math.Round(pos.Latitude*grid) / grid, "longitude": math.Round(pos.Longitude*grid) / grid, "at": pos.At}
	}
	writeJSON(w, 200, out)
}

type roadStop struct {
	OrderID uuid.UUID  `json:"order_id"`
	Point   [2]float64 `json:"point"`
}

type routeProjection struct {
	Store [2]float64       `json:"store"`
	Stops []roadStop       `json:"stops"`
	Path  *domain.RoadPath `json:"path,omitempty"`
	Demo  bool             `json:"demo"`
}

func (a *API) routeProjection(orders []domain.Order) routeProjection {
	store := domain.DemoStorePoint()
	out := routeProjection{Store: [2]float64{store.Latitude, store.Longitude}, Stops: make([]roadStop, 0, len(orders)), Demo: true}
	points := make([]domain.Point, 0, len(orders))
	for _, order := range orders {
		point := a.roads.Stop(order.Details.Area)
		out.Stops = append(out.Stops, roadStop{OrderID: order.ID, Point: [2]float64{point.Latitude, point.Longitude}})
		points = append(points, point)
	}
	if path, ok := a.roads.Route(points); ok {
		out.Path = &path
	}
	return out
}

func (a *API) activeRoute(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	orders, err := a.orders.RouteOrders(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, a.routeProjection(orders))
}

func (a *API) uploadEvidence(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, key, ok := mutationHeaders(w, r)
	if !ok {
		return
	}
	kind := chi.URLParam(r, "kind")
	if kind != "receipt" && kind != "delivery" {
		writeError(w, application.ErrNotFound)
		return
	}
	version, _ := strconv.Atoi(r.Header.Get("X-Order-Version"))
	if !validVersion(w, version) {
		return
	}
	const limit = 2 << 20
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		writeProblem(w, 413, "photo-too-large", "Фото должно быть меньше 2 МиБ")
		return
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || (format != "jpeg" && format != "png") || config.Width > 3000 || config.Height > 3000 {
		writeProblem(w, 422, "invalid-photo", "Нужно фото JPEG или PNG до 3000 × 3000")
		return
	}
	photo, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		writeProblem(w, 422, "invalid-photo", "Не удалось прочитать фото")
		return
	}
	var clean bytes.Buffer
	if err := jpeg.Encode(&clean, photo, &jpeg.Options{Quality: 82}); err != nil || clean.Len() > limit {
		writeProblem(w, 422, "invalid-photo", "Не удалось обработать фото")
		return
	}
	order, err := a.orders.Act(r.Context(), actor, id, kind+"-photo", key, application.Command{Version: version, Photo: clean.Bytes()})
	if err != nil {
		writeError(w, err)
		return
	}
	view := orderResponse(order, true)
	view.PaymentID = nil
	writeJSON(w, 200, view)
}

func (a *API) evidence(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if !ok {
		return
	}
	order, err := a.orders.Get(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	var data []byte
	switch chi.URLParam(r, "kind") {
	case "receipt":
		data = order.Delivery.ReceiptPhoto
	case "delivery":
		data = order.Delivery.Photo
	}
	if len(data) == 0 {
		writeError(w, application.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func (a *API) notices(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	items, err := a.orders.Notices(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *API) readNotices(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	if decode(w, r, &struct{}{}) {
		noContent(w, a.orders.ReadNotices(r.Context(), actor))
	}
}

func (a *API) shelves(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	result, err := a.orders.Shelves(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func (a *API) changeStock(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input application.StockChange
	id, ok := resourceID(w, r)
	if !ok || !decode(w, r, &input) {
		return
	}
	item, err := a.orders.ChangeStock(r.Context(), actor, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, item)
}

func (a *API) invite(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input application.ShelfAccess
	if !decode(w, r, &input) {
		return
	}
	item, err := a.orders.Invite(r.Context(), actor, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, item)
}

func (a *API) acceptInvite(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if ok && decode(w, r, &struct{}{}) {
		noContent(w, a.orders.AcceptInvite(r.Context(), actor, id))
	}
}

func (a *API) revoke(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	id, ok := resourceID(w, r)
	if ok {
		noContent(w, a.orders.Revoke(r.Context(), actor, id, r.URL.Query().Get("category")))
	}
}

func (a *API) replenish(w http.ResponseWriter, r *http.Request, actor application.Actor) {
	var input struct {
		Items []int `json:"items"`
	}
	id, ok := resourceID(w, r)
	if ok && decode(w, r, &input) {
		noContent(w, a.orders.Replenish(r.Context(), actor, id, input.Items))
	}
}

func noContent(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
