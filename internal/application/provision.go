package application

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

// Provision retries the same registration after a crash. Only a committed registration accepts ingress.
func (s *Service) Provision(ctx context.Context, p, requested string) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, p); e != nil {
		return e
	}
	var ref string
	var token, setup []byte
	e = tx.QueryRow(ctx, `SELECT c.id,c.token,c.setup FROM channels c JOIN projects p ON p.id=c.project_id WHERE c.project_id=$1 AND NOT p.archived AND c.setup IS NOT NULL AND ($2='' OR c.id=nullif($2,'')::uuid) AND (c.next_setup<=now() OR $2<>'') ORDER BY c.next_setup LIMIT 1 FOR UPDATE OF c SKIP LOCKED`, p, requested).Scan(&ref, &token, &setup)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	aad := p + "/" + ref
	bot, e := security.Open(s.Key, aad, token)
	if e != nil {
		return e
	}
	proof, e := security.Open(s.Key, aad+"/setup", setup)
	if e != nil {
		return e
	}
	if e = s.Telegram.Configure(ctx, bot, aad, proof); e != nil {
		_, mark := tx.Exec(ctx, "UPDATE channels SET next_setup=now()+interval '1 minute' WHERE project_id=$1 AND id=$2", p, ref)
		if mark != nil {
			return mark
		}
		if mark = tx.Commit(ctx); mark != nil {
			return mark
		}
		return &Fault{503, "webhook_configuration_failed"}
	}
	_, e = tx.Exec(ctx, "UPDATE channels SET active=true,setup=NULL WHERE project_id=$1 AND id=$2", p, ref)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
