package application

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"

	"supportplatform/internal/security"
)

func credential(ctx context.Context, tx pgx.Tx, actor, scope string, ttl int) (string, error) {
	token := security.Token()
	_, e := tx.Exec(ctx, "INSERT INTO sessions(digest,account,scope,expires) VALUES($1,$2,$3,now()+make_interval(secs=>$4))", security.Digest(token), actor, scope, ttl)
	return token, e
}
func emailAddress(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	v, e := mail.ParseAddress(s)
	return s, e == nil && v.Address == s && len(s) <= 254
}
func (s *Service) sendAccountMail(ctx context.Context, address, purpose, proof string) func() error {
	return func() error {
		if s.Mail.Send(ctx, address, purpose, proof) != nil {
			slog.WarnContext(ctx, "account mail delivery failed", "purpose", purpose)
		}
		return nil
	}
}
func (s *Service) auth(ctx context.Context, q scope, r Request) (M, func() error, error) {
	in := r.Input
	tx := q.tx
	if r.Op == "refresh" {
		return s.rotate(ctx, q, r)
	}
	if r.Op == "resetStart" {
		return s.resetStart(ctx, q, in.Email)
	}
	if r.Op == "register" || r.Op == "login" {
		email, ok := emailAddress(in.Email)
		if !ok {
			return nil, nil, Bad
		}
		if r.Op == "register" {
			hash, e := security.Password(in.Password)
			if e != nil {
				return nil, nil, Bad
			}
			var actor string
			e = tx.QueryRow(ctx, `INSERT INTO accounts(email,password_hash) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING id`, email, hash).Scan(&actor)
			if errors.Is(e, pgx.ErrNoRows) {
				e = tx.QueryRow(ctx, "SELECT id FROM accounts WHERE email=$1 AND NOT verified AND enabled FOR UPDATE", email).Scan(&actor)
				if errors.Is(e, pgx.ErrNoRows) {
					return M{"verification_pending": true}, nil, nil
				}
			}
			if e != nil {
				return nil, nil, e
			}
			proof, e := credential(ctx, tx, actor, "verify", 900)
			if e == nil {
				_, e = tx.Exec(ctx, "UPDATE sessions SET registration_hash=$2 WHERE digest=$1", security.Digest(proof), hash)
			}
			return M{"verification_pending": true}, s.sendAccountMail(ctx, email, "verify", proof), e
		}
		var actor, hash string
		var seeded bool
		e := tx.QueryRow(ctx, "SELECT id,password_hash,seed IS NOT NULL FROM accounts WHERE email=$1 AND verified AND enabled AND NOT EXISTS(SELECT 1 FROM auth_failures f WHERE f.account=accounts.id AND f.locked_until>now()) FOR UPDATE", email).Scan(&actor, &hash, &seeded)
		if errors.Is(e, pgx.ErrNoRows) {
			_, _ = security.Password(strings.Repeat("x", 20))
			return nil, nil, Unauthorized
		}
		if e != nil {
			return nil, nil, e
		}
		if !security.Matches(hash, in.Password) {
			return nil, nil, Unauthorized
		}
		stage := "enroll"
		if seeded {
			stage = "login"
		}
		token, e := credential(ctx, tx, actor, stage, 300)
		return M{"challenge": token, "next": stage}, nil, e
	}
	proof := r.Bearer
	if r.Op == "verify" {
		proof = in.Proof
	}
	var actor, scope, email, hash string
	var seed, pending []byte
	var last int64
	e := tx.QueryRow(ctx, `SELECT a.id,s.scope,a.email,a.password_hash,a.seed,s.pending_seed,a.last_step FROM sessions s JOIN accounts a ON a.id=s.account WHERE s.digest=$1 AND s.expires>now() AND s.seen>now()-interval '30 min' AND a.enabled FOR UPDATE OF a,s`, security.Digest(proof)).Scan(&actor, &scope, &email, &hash, &seed, &pending, &last)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil, Unauthorized
	}
	if e != nil {
		return nil, nil, e
	}
	switch r.Op {
	case "totp", "recover", "resetFinish":
		var locked bool
		e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM auth_failures WHERE account=$1 AND locked_until>now())", actor).Scan(&locked)
		if e != nil {
			return nil, nil, e
		}
		if locked {
			return nil, nil, &Fault{429, "rate_limited"}
		}
	}
	consume := func() error {
		_, e := tx.Exec(ctx, "DELETE FROM sessions WHERE digest=$1", security.Digest(proof))
		return e
	}
	switch r.Op {
	case "verify":
		if scope != "verify" {
			return nil, nil, Unauthorized
		}
		var registrationHash *string
		e = tx.QueryRow(ctx, "SELECT registration_hash FROM sessions WHERE digest=$1", security.Digest(proof)).Scan(&registrationHash)
		if e != nil {
			return nil, nil, e
		}
		if registrationHash == nil || !security.Matches(*registrationHash, in.Password) {
			return nil, nil, Unauthorized
		}
		tag, e := tx.Exec(ctx, "UPDATE accounts SET verified=true,password_hash=$2 WHERE id=$1 AND NOT verified", actor, *registrationHash)
		if e != nil {
			return nil, nil, e
		}
		if tag.RowsAffected() == 0 {
			return nil, nil, Unauthorized
		}
		_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1 AND scope='verify'", actor)
		return M{"verified": true}, nil, e
	case "logout":
		_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE family=(SELECT family FROM sessions WHERE digest=$1)", security.Digest(proof))
		if e == nil {
			e = recordSecurity(ctx, tx, actor, "session.logout")
		}
		return M{"revoked": true}, nil, e
	case "enroll":
		if scope != "recover_enroll" && ((scope != "enroll" && scope != "activate") || len(seed) > 0) {
			return nil, nil, Denied
		}
		k, e := totp.Generate(totp.GenerateOpts{Issuer: "Support Platform", AccountName: email})
		if e != nil {
			return nil, nil, e
		}
		v, e := security.Seal(s.Key, "totp:"+actor, k.Secret())
		if e == nil {
			_, e = tx.Exec(ctx, "UPDATE sessions SET pending_seed=$2 WHERE digest=$1", security.Digest(proof), v)
		}
		return M{"provisioning_uri": k.URL()}, nil, e
	case "recover":
		if scope != "login" {
			return nil, nil, Denied
		}
		tag, e := tx.Exec(ctx, "DELETE FROM recovery WHERE digest=$1 AND account=$2", security.Digest(in.Code), actor)
		if e != nil {
			return nil, nil, e
		}
		if tag.RowsAffected() != 1 {
			return nil, nil, Unauthorized
		}
		if e = recordSecurity(ctx, tx, actor, "factor.recovery"); e != nil {
			return nil, nil, e
		}
		for _, table := range []string{"sessions", "recovery"} {
			if _, e = tx.Exec(ctx, "DELETE FROM "+table+" WHERE account=$1", actor); e != nil {
				return nil, nil, e
			}
		}
		token, e := credential(ctx, tx, actor, "recover_enroll", 300)
		return M{"challenge": token, "next": "enroll"}, nil, e
	case "activation", "totp":
		enrolling := scope == "recover_enroll" || (scope == "enroll" || scope == "activate") && len(seed) == 0
		if !enrolling && scope != "login" && scope != "activate" {
			return nil, nil, Denied
		}
		if enrolling {
			seed = pending
			last = -1
		}
		secret, e := security.Open(s.Key, "totp:"+actor, seed)
		if e != nil {
			return nil, nil, Unauthorized
		}
		step, ok := security.Step(secret, in.Code, time.Now(), last)
		if !ok {
			return nil, nil, Unauthorized
		}
		if _, e = tx.Exec(ctx, "UPDATE accounts SET seed=$2,last_step=$3 WHERE id=$1", actor, seed, step); e != nil {
			return nil, nil, e
		}
		out := M{}
		if enrolling {
			if scope == "recover_enroll" {
				if _, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1 AND digest<>$2", actor, security.Digest(proof)); e != nil {
					return nil, nil, e
				}
				if _, e = tx.Exec(ctx, "DELETE FROM recovery WHERE account=$1", actor); e != nil {
					return nil, nil, e
				}
			}
			codes := []string{}
			for range 8 {
				code := security.Token()
				if _, e = tx.Exec(ctx, "INSERT INTO recovery VALUES($1,$2)", security.Digest(code), actor); e != nil {
					return nil, nil, e
				}
				codes = append(codes, code)
			}
			out["recovery_codes"] = codes
		}
		if scope == "activate" {
			var project string
			e = tx.QueryRow(ctx, "UPDATE sessions SET scope='change_password' WHERE digest=$1 RETURNING activation_project", security.Digest(proof)).Scan(&project)
			if e != nil {
				return nil, nil, e
			}
			token := security.Token()
			_, e = tx.Exec(ctx, "UPDATE sessions SET digest=$2 WHERE digest=$1", security.Digest(proof), security.Digest(token))
			out["challenge"] = token
			out["next"] = "password"
			return out, nil, e
		}
		if e = consume(); e != nil {
			return nil, nil, e
		}
		if _, e = tx.Exec(ctx, "DELETE FROM auth_failures WHERE account=$1", actor); e != nil {
			return nil, nil, e
		}
		family, e := id(ctx, tx)
		if e != nil {
			return nil, nil, e
		}
		pair, e := issuePair(ctx, tx, actor, family, time.Now(), time.Now().Add(8*time.Hour))
		if e == nil {
			e = recordSecurity(ctx, tx, actor, "session.login")
		}
		for k, v := range pair {
			out[k] = v
		}
		return out, nil, e
	case "resetFinish":
		if scope != "reset" {
			return nil, nil, Denied
		}
		secret, e := security.Open(s.Key, "totp:"+actor, seed)
		if e != nil {
			return nil, nil, Unauthorized
		}
		step, ok := security.Step(secret, in.Code, time.Now(), last)
		if !ok {
			return nil, nil, Unauthorized
		}
		next, e := security.Password(in.NewPassword)
		if e != nil {
			return nil, nil, Bad
		}
		if _, e = tx.Exec(ctx, "UPDATE accounts SET password_hash=$2,last_step=$3 WHERE id=$1", actor, next, step); e != nil {
			return nil, nil, e
		}
		if _, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1", actor); e != nil {
			return nil, nil, e
		}
		return M{"login_required": true}, nil, recordSecurity(ctx, tx, actor, "password.reset")
	case "sessionList":
		if scope != "active" {
			return nil, nil, Denied
		}
		out, e := list(ctx, tx, "SELECT jsonb_build_object('id',family,'expires',expires) FROM sessions WHERE account=$1 AND scope='refresh' AND expires>now()", actor)
		return out, nil, e
	case "sessionRevoke":
		if scope != "active" {
			return nil, nil, Denied
		}
		_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE family=$1 AND account=$2", r.ID, actor)
		if e == nil {
			e = recordSecurity(ctx, tx, actor, "session.revoked")
		}
		return M{"revoked": true}, nil, e
	case "password":
		if scope != "active" && scope != "change_password" {
			return nil, nil, Denied
		}
		if !security.Matches(hash, in.Password) {
			return nil, nil, Unauthorized
		}
		next, e := security.Password(in.NewPassword)
		if e != nil {
			return nil, nil, Bad
		}
		if scope == "change_password" {
			var project string
			if e = tx.QueryRow(ctx, "SELECT activation_project FROM sessions WHERE digest=$1", security.Digest(proof)).Scan(&project); e != nil {
				return nil, nil, e
			}
			if e = Scope(ctx, tx, project); e != nil {
				return nil, nil, e
			}
			var linked string
			e = tx.QueryRow(ctx, `UPDATE memberships m SET active=true
				WHERE m.project_id=$1 AND m.account=$2 AND NOT m.active
				AND EXISTS(SELECT 1 FROM projects p JOIN invites i ON i.project_id=p.id
				WHERE p.id=m.project_id AND NOT p.archived AND p.owner=i.issuer
				AND i.id=m.invite_id AND i.state='used' AND i.expires>now()) RETURNING m.account`, project, actor).Scan(&linked)
			if e != nil {
				return nil, nil, e
			}
			q.project = project
			q.actor = actor
			if e = audit(ctx, q, "membership.activated", actor); e != nil {
				return nil, nil, e
			}
		}
		if _, e = tx.Exec(ctx, "UPDATE accounts SET password_hash=$2 WHERE id=$1", actor, next); e != nil {
			return nil, nil, e
		}
		_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1", actor)
		if e == nil {
			e = recordSecurity(ctx, tx, actor, "password.changed")
		}
		return M{"login_required": true}, nil, e
	}
	return nil, nil, Bad
}
