package infrastructure

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/c3n9/viruchi-x5/backend/internal/orders/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const orderFields = `o.id, o.customer_id, COALESCE(o.helper_id,'00000000-0000-0000-0000-000000000000'),
	o.status, o.version, COALESCE(o.payment_id,'00000000-0000-0000-0000-000000000000'), o.details, o.delivery,
	COALESCE((SELECT jsonb_agg(jsonb_build_object('version',e.version,'action',e.action,'status',e.status,'at',e.at)
		ORDER BY e.version) FROM order_events e WHERE e.order_id=o.id), '[]')`

type scanner interface{ Scan(...any) error }

func scanOrder(row scanner) (domain.Order, error) {
	var o domain.Order
	var details, delivery, events []byte
	var receipt, photo bool
	err := row.Scan(&o.ID, &o.CustomerID, &o.HelperID, &o.Status, &o.Version, &o.PaymentID, &details, &delivery, &events, &receipt, &photo, &o.Details.Area.Latitude, &o.Details.Area.Longitude)
	if err != nil {
		return o, err
	}
	area := o.Details.Area
	if err = json.Unmarshal(details, &o.Details); err != nil {
		return o, err
	}
	o.Details.Area = area
	if err = json.Unmarshal(delivery, &o.Delivery); err != nil {
		return o, err
	}
	if err = json.Unmarshal(events, &o.Events); err != nil {
		return o, err
	}
	if receipt {
		o.Delivery.ReceiptPhoto = []byte{1}
	}
	if photo {
		o.Delivery.Photo = []byte{1}
	}
	return o, nil
}

const photoFlags = `, EXISTS(SELECT 1 FROM order_evidence p WHERE p.order_id=o.id AND kind='receipt'),
	EXISTS(SELECT 1 FROM order_evidence p WHERE p.order_id=o.id AND kind='delivery'),
	public.ST_Y(o.delivery_area::public.geometry), public.ST_X(o.delivery_area::public.geometry)`

func (p *postgresTx) Order(id uuid.UUID) (domain.Order, bool) {
	if p.err != nil {
		return domain.Order{}, false
	}
	o, err := scanOrder(p.tx.QueryRow(p.ctx, "SELECT "+orderFields+photoFlags+" FROM orders o WHERE o.id=$1", id))
	if !p.found(err) {
		return o, false
	}
	type evidence struct {
		kind    string
		payload []byte
	}
	if len(o.Delivery.ReceiptPhoto) > 0 || len(o.Delivery.Photo) > 0 {
		photos := scanRows(p, "SELECT kind, photo FROM order_evidence WHERE order_id=$1", func(row pgx.CollectableRow) (evidence, error) {
			var e evidence
			err := row.Scan(&e.kind, &e.payload)
			return e, err
		}, id)
		for _, photo := range photos {
			if photo.kind == "receipt" {
				o.Delivery.ReceiptPhoto = photo.payload
			} else {
				o.Delivery.Photo = photo.payload
			}
		}
	}
	if o.Status == domain.Delivering && p.err == nil {
		var pos domain.Location
		err := p.tx.QueryRow(p.ctx, "SELECT latitude,longitude,at FROM order_locations WHERE order_id=$1", id).
			Scan(&pos.Latitude, &pos.Longitude, &pos.At)
		if p.found(err) {
			o.Delivery.Position = &pos
		}
	}
	return o, p.err == nil
}

func (p *postgresTx) Orders(q application.OrderQuery) []domain.Order {
	var args []any
	var clauses []string
	param := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if q.Participant != uuid.Nil {
		ref := param(q.Participant)
		clauses = append(clauses, "(customer_id="+ref+" OR recipient_id="+ref+" OR helper_id="+ref+")")
	}
	if q.Helper != uuid.Nil {
		clauses = append(clauses, "helper_id="+param(q.Helper))
	}
	if len(q.Statuses) > 0 {
		statuses := make([]string, len(q.Statuses))
		for i, status := range q.Statuses {
			statuses[i] = string(status)
		}
		clauses = append(clauses, "status=ANY("+param(statuses)+"::text[])")
	}
	if q.Area != nil {
		lon, lat, radius := param(q.Area.Longitude), param(q.Area.Latitude), param(q.Radius)
		clauses = append(clauses, "public.ST_DWithin(o.delivery_area, public.ST_SetSRID(public.ST_MakePoint("+lon+","+lat+"),4326)::public.geography,"+radius+")")
	}
	query := "SELECT " + orderFields + photoFlags + " FROM orders o"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	return scanRows(p, query, func(row pgx.CollectableRow) (domain.Order, error) { return scanOrder(row) }, args...)
}

func optionalID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func (p *postgresTx) PutOrder(o domain.Order) {
	delivery := o.Delivery
	delivery.ReceiptPhoto, delivery.Photo, delivery.Position = nil, nil, nil
	var reference any
	if delivery.ReceiptReference != "" {
		reference = delivery.ReceiptReference
	}
	p.exec(`INSERT INTO orders (id,customer_id,recipient_id,helper_id,store_id,status,version,window_end,payment_id,receipt_reference,details,delivery,delivery_area)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,public.ST_SetSRID(public.ST_MakePoint($13,$14),4326)::public.geography)
		ON CONFLICT (id) DO UPDATE SET helper_id=excluded.helper_id,status=excluded.status,version=excluded.version,
			payment_id=excluded.payment_id, receipt_reference=excluded.receipt_reference,delivery=excluded.delivery`,
		o.ID, o.CustomerID, o.Details.RecipientID, optionalID(o.HelperID), o.Details.StoreID, string(o.Status), o.Version, o.Details.WindowEnd,
		optionalID(o.PaymentID), reference, o.Details, delivery, o.Details.Area.Longitude, o.Details.Area.Latitude)
	for _, event := range o.Events {
		p.exec(`INSERT INTO order_events (order_id,version,action,status,at) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT DO NOTHING`, o.ID, event.Version, event.Action, string(event.Status), event.At)
	}
	for _, e := range []struct {
		kind  string
		photo []byte
	}{{"receipt", o.Delivery.ReceiptPhoto}, {"delivery", o.Delivery.Photo}} {
		if len(e.photo) > 1 {
			p.exec(`INSERT INTO order_evidence (order_id,kind,photo) VALUES ($1,$2,$3)
				ON CONFLICT (order_id,kind) DO UPDATE SET photo=excluded.photo WHERE order_evidence.photo IS DISTINCT FROM excluded.photo`,
				o.ID, e.kind, e.photo)
		}
	}
	switch pos := o.Delivery.Position; {
	case pos != nil && o.Status == domain.Delivering:
		p.exec(`INSERT INTO order_locations (order_id,latitude,longitude,at) VALUES ($1,$2,$3,$4)
			ON CONFLICT (order_id) DO UPDATE SET latitude=excluded.latitude,longitude=excluded.longitude,at=excluded.at`,
			o.ID, pos.Latitude, pos.Longitude, pos.At)
	default:
		p.exec("DELETE FROM order_locations WHERE order_id=$1", o.ID)
	}
}

func (p *postgresTx) ReceiptUsed(reference string, ignore uuid.UUID) bool {
	if p.err != nil {
		return false
	}
	var used bool
	p.err = p.tx.QueryRow(p.ctx, `SELECT EXISTS (SELECT 1 FROM orders
		WHERE lower(receipt_reference)=lower($1) AND id<>$2)`, reference, ignore).Scan(&used)
	return used
}

func (p *postgresTx) ClearExpiredLocations(cutoff time.Time) {
	p.exec("DELETE FROM order_locations WHERE at<=$1", cutoff)
}

func (p *postgresTx) Payment(id uuid.UUID) (application.Payment, bool) {
	var payment application.Payment
	if p.err != nil {
		return payment, false
	}
	var status string
	err := p.tx.QueryRow(p.ctx, "SELECT id,order_id,amount,currency,status FROM payments WHERE id=$1", id).
		Scan(&payment.ID, &payment.OrderID, &payment.Amount, &payment.Currency, &status)
	payment.Status = application.PaymentStatus(status)
	return payment, p.found(err)
}

func (p *postgresTx) PutPayment(payment application.Payment) {
	p.exec(`INSERT INTO payments (id,order_id,amount,currency,status) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (id) DO UPDATE SET status=excluded.status`, payment.ID, payment.OrderID, payment.Amount, payment.Currency, string(payment.Status))
}

func (p *postgresTx) Mutation(key application.Mutation) (application.RecordedMutation, bool) {
	var value application.RecordedMutation
	if p.err != nil {
		return value, false
	}
	err := p.tx.QueryRow(p.ctx, "SELECT result FROM request_log WHERE actor_id=$1 AND resource_id=$2 AND action=$3 AND key=$4",
		key.ActorID, key.Resource, key.Action, key.Key).Scan(&value)
	return value, p.found(err)
}

func (p *postgresTx) PutMutation(key application.Mutation, value application.RecordedMutation) {
	p.exec("INSERT INTO request_log (actor_id,resource_id,action,key,result) VALUES ($1,$2,$3,$4,$5)",
		key.ActorID, key.Resource, key.Action, key.Key, value)
}
