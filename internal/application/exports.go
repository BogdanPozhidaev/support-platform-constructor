package application

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s *Service) export(ctx context.Context, q scope, r Request) (M, error) {
	ref := r.Input.Ticket
	var state string
	var maxSeq *int64
	if r.Op == "exportResult" {
		e := q.tx.QueryRow(ctx, "SELECT ticket,status,snapshot_seq FROM exports WHERE project_id=$1 AND id=$2 AND actor=$3 AND expires>now()", q.project, r.ID, q.actor).Scan(&ref, &state, &maxSeq)
		if e != nil {
			return nil, e
		}
	}
	t, e := loadTicket(ctx, q, ref)
	if e != nil {
		return nil, e
	}
	if q.role != "moderator" && t.Assignee != q.actor {
		return nil, Denied
	}
	if r.Op == "exportStart" {
		var job string
		e = q.tx.QueryRow(ctx, "INSERT INTO exports(project_id,actor,ticket) VALUES($1,$2,$3) RETURNING id", q.project, q.actor, ref).Scan(&job)
		if e == nil {
			e = audit(ctx, q, "export.requested", ref)
		}
		return M{"job_ref": job, "status": "queued"}, e
	}
	if state != "ready" {
		return M{"status": state}, nil
	}
	out, e := list(ctx, q.tx, `SELECT jsonb_build_object('seq',seq,'kind',kind,'text',body) FROM messages WHERE project_id=$1 AND ticket=$2 AND seq<=$3 ORDER BY seq LIMIT 501`, q.project, ref, maxSeq)
	if e != nil {
		return nil, e
	}
	if len(out["items"].([]M)) > 500 {
		return nil, &Fault{422, "export_too_large"}
	}
	out["status"] = "ready"
	return out, audit(ctx, q, "export.read", ref)
}
func (s *Service) prepareExport(ctx context.Context, p string) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, p); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "UPDATE exports SET status='expired' WHERE project_id=$1 AND expires<=now() AND status<>'expired'", p)
	if e != nil {
		return e
	}
	var job string
	e = tx.QueryRow(ctx, `SELECT id FROM exports WHERE project_id=$1 AND status='queued' ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`, p).Scan(&job)
	if errors.Is(e, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE exports x SET
		snapshot_seq=CASE WHEN permitted.allowed THEN permitted.seq END,
		status=CASE WHEN permitted.allowed THEN 'ready' ELSE 'failed' END
		FROM (
			SELECT x.id,t.seq,t.seq<=500 AND NOT p.archived AND EXISTS (
				SELECT 1 FROM memberships m JOIN accounts a ON a.id=m.account
				WHERE m.project_id=p.id AND m.account=x.actor AND m.active AND a.enabled
				AND (m.account=t.assignee OR m.role='moderator' AND m.account<>p.owner)
				AND (m.account=p.owner OR NOT EXISTS (
					SELECT 1 FROM role_permissions rp WHERE rp.project_id=m.project_id AND rp.role=m.role
					AND NOT ('exports.create'=ANY(rp.allowed))
				))
			) AS allowed
			FROM exports x JOIN tickets t ON (t.project_id,t.id)=(x.project_id,x.ticket)
			JOIN projects p ON p.id=x.project_id WHERE x.project_id=$1 AND x.id=$2
		) permitted WHERE x.project_id=$1 AND x.id=permitted.id`, p, job)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
