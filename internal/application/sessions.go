package application

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

func recordSecurity(ctx context.Context, tx pgx.Tx, actor, event string) error {
	_, e := tx.Exec(ctx, "INSERT INTO security_events(account,kind) VALUES($1,$2)", actor, event)
	return e
}
func issuePair(ctx context.Context, tx pgx.Tx, actor, family string, fresh, expires time.Time) (M, error) {
	access, refresh := security.Token(), security.Token()
	accessExpires := time.Now().Add(15 * time.Minute)
	if expires.Before(accessExpires) {
		accessExpires = expires
	}
	_, e := tx.Exec(ctx, `INSERT INTO sessions(digest,account,scope,family,expires,fresh)
		VALUES ($1,$2,'active',$3,$4,$5),($6,$2,'refresh',$3,$7,$5)`,
		security.Digest(access), actor, family, accessExpires, fresh, security.Digest(refresh), expires)
	return M{"access_token": access, "refresh_token": refresh, "expires_in": max(0, int(time.Until(accessExpires).Seconds()))}, e
}
func (s *Service) rotate(ctx context.Context, q scope, r Request) (M, func() error, error) {
	var actor, family, stage string
	var fresh, expires time.Time
	e := q.tx.QueryRow(ctx, `SELECT se.account,se.family,se.scope,se.fresh,se.expires FROM sessions se JOIN accounts a ON a.id=se.account WHERE digest=$1 AND se.scope IN ('refresh','spent') AND a.enabled AND se.expires>now() AND se.seen>now()-interval '30 min' FOR UPDATE OF a,se`, security.Digest(r.Bearer)).Scan(&actor, &family, &stage, &fresh, &expires)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil, Unauthorized
	}
	if e != nil {
		return nil, nil, e
	}
	if stage == "spent" {
		if _, e = q.tx.Exec(ctx, "DELETE FROM sessions WHERE family=$1", family); e != nil {
			return nil, nil, e
		}
		if e = recordSecurity(ctx, q.tx, actor, "refresh.replay"); e != nil {
			return nil, nil, e
		}
		return nil, func() error { return Unauthorized }, nil
	}
	if _, e = q.tx.Exec(ctx, "UPDATE sessions SET scope='spent' WHERE digest=$1", security.Digest(r.Bearer)); e != nil {
		return nil, nil, e
	}
	if _, e = q.tx.Exec(ctx, "DELETE FROM sessions WHERE family=$1 AND scope='active'", family); e != nil {
		return nil, nil, e
	}
	out, e := issuePair(ctx, q.tx, actor, family, fresh, expires)
	return out, nil, e
}
func (s *Service) resetStart(ctx context.Context, q scope, email string) (M, func() error, error) {
	email, ok := emailAddress(email)
	if !ok {
		return nil, nil, Bad
	}
	var actor string
	e := q.tx.QueryRow(ctx, "SELECT id FROM accounts WHERE email=$1 AND verified AND enabled AND seed IS NOT NULL", email).Scan(&actor)
	out := M{"verification_pending": true}
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil, nil
	}
	if e != nil {
		return nil, nil, e
	}
	token, e := credential(ctx, q.tx, actor, "reset", 600)
	if e == nil {
		e = recordSecurity(ctx, q.tx, actor, "password.reset_requested")
	}
	return out, s.sendAccountMail(ctx, email, "reset", token), e
}
