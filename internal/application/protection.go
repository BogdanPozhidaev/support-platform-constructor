package application

import (
	"context"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

func (s *Service) authFailure(ctx context.Context, r Request) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	email, _ := emailAddress(r.Input.Email)
	var actor *string
	if e = tx.QueryRow(ctx, `SELECT coalesce((SELECT id FROM accounts WHERE email=$1),(SELECT account FROM sessions WHERE digest=$2))`, email, security.Digest(r.Bearer)).Scan(&actor); e != nil {
		return e
	}
	if actor != nil && (r.Op == "login" || r.Op == "totp" || r.Op == "recover" || r.Op == "resetFinish") {
		_, e = tx.Exec(ctx, `INSERT INTO auth_failures(account,failures) VALUES($1,1) ON CONFLICT(account) DO UPDATE SET failures=CASE WHEN auth_failures.last_at<now()-interval '10 minutes' THEN 1 ELSE least(auth_failures.failures+1,20) END,last_at=now(),locked_until=CASE WHEN auth_failures.failures>=4 AND auth_failures.last_at>=now()-interval '10 minutes' THEN greatest(auth_failures.locked_until,now()+interval '2 minutes') ELSE now() END`, *actor)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, "INSERT INTO security_events(account,kind) VALUES($1,$2)", actor, "auth.denied."+r.Op)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) Janitor(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for _, sql := range []string{"DELETE FROM limits WHERE until_at<now()-interval '1 hour'", "DELETE FROM sessions WHERE expires<now()", "DELETE FROM auth_failures WHERE last_at<now()-interval '1 day'"} {
			if _, e := tx.Exec(ctx, sql); e != nil {
				return e
			}
		}
		return nil
	})
}
