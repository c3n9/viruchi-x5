package infrastructure

import (
	"github.com/c3n9/viruchi-x5/backend/internal/orders/application"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (p *postgresTx) Shelf(owner uuid.UUID) (application.Shelf, bool) {
	var shelf application.Shelf
	if p.err != nil {
		return shelf, false
	}
	err := p.tx.QueryRow(p.ctx, "SELECT owner_id FROM shelves WHERE owner_id=$1", owner).Scan(&shelf.Owner)
	if !p.found(err) {
		return shelf, false
	}
	shelf.Items = scanRows(p, `SELECT id,name,category,status,version,updated_at,author_id FROM shelf_items WHERE shelf_id=$1 ORDER BY category,name`,
		func(row pgx.CollectableRow) (application.StockItem, error) {
			var i application.StockItem
			err := row.Scan(&i.ID, &i.Name, &i.Category, &i.Status, &i.Version, &i.UpdatedAt, &i.Author)
			return i, err
		}, owner)
	shelf.Shares = scanRows(p, "SELECT member_id,food,medicine FROM shelf_shares WHERE shelf_id=$1 ORDER BY member_id",
		func(row pgx.CollectableRow) (application.ShelfAccess, error) {
			var a application.ShelfAccess
			err := row.Scan(&a.Member, &a.Food, &a.Medicine)
			return a, err
		}, owner)
	shelf.Pending = scanRows(p, "SELECT id,member_id,food,medicine,expires_at FROM shelf_invitations WHERE shelf_id=$1 ORDER BY expires_at",
		func(row pgx.CollectableRow) (application.Invitation, error) {
			i := application.Invitation{Owner: owner}
			err := row.Scan(&i.ID, &i.Access.Member, &i.Access.Food, &i.Access.Medicine, &i.ExpiresAt)
			return i, err
		}, owner)
	return shelf, p.err == nil
}

func (p *postgresTx) PutShelf(shelf application.Shelf) {
	p.exec("INSERT INTO shelves (owner_id) VALUES ($1) ON CONFLICT DO NOTHING", shelf.Owner)
	for _, item := range shelf.Items {
		p.exec(`INSERT INTO shelf_items (shelf_id,id,name,category,status,version,updated_at,author_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (shelf_id,id) DO UPDATE SET status=excluded.status,version=excluded.version,
				updated_at=excluded.updated_at,author_id=excluded.author_id WHERE shelf_items.version<>excluded.version`,
			shelf.Owner, item.ID, item.Name, item.Category, item.Status, item.Version, item.UpdatedAt, item.Author)
	}
	p.exec("DELETE FROM shelf_shares WHERE shelf_id=$1", shelf.Owner)
	for _, access := range shelf.Shares {
		p.exec("INSERT INTO shelf_shares (shelf_id,member_id,food,medicine) VALUES ($1,$2,$3,$4)",
			shelf.Owner, access.Member, access.Food, access.Medicine)
	}
	p.exec("DELETE FROM shelf_invitations WHERE shelf_id=$1", shelf.Owner)
	for _, inv := range shelf.Pending {
		p.exec("INSERT INTO shelf_invitations (id,shelf_id,member_id,food,medicine,expires_at) VALUES ($1,$2,$3,$4,$5,$6)",
			inv.ID, shelf.Owner, inv.Access.Member, inv.Access.Food, inv.Access.Medicine, inv.ExpiresAt)
	}
}

func (p *postgresTx) NoticeReads(actor uuid.UUID) map[string]bool {
	ids := scanRows(p, "SELECT notice_id FROM notice_reads WHERE actor_id=$1", func(row pgx.CollectableRow) (string, error) {
		var id string
		err := row.Scan(&id)
		return id, err
	}, actor)
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func (p *postgresTx) MarkNotices(actor uuid.UUID, ids []string) {
	p.exec("INSERT INTO notice_reads (actor_id,notice_id) SELECT $1,unnest($2::text[]) ON CONFLICT DO NOTHING", actor, ids)
}
