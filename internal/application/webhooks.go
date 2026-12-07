package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

const hookProjection = `jsonb_build_object('id',id,'destination',destination,'active',active,'version',version,'revoked_at',revoked_at)`

func (s *Service) webhook(ctx context.Context, q scope, r Request) (M, error) {
	if q.role != "owner" {
		return nil, Denied
	}
	tx, in := q.tx, r.Input
	switch r.Op {
	case "webhooks":
		if r.Cursor != "" {
			if _, err := uuid.Parse(r.Cursor); err != nil {
				return nil, Bad
			}
		}
		out, err := list(ctx, tx, "SELECT "+hookProjection+" FROM hooks WHERE project_id=$1 AND ($2='' OR id>nullif($2,'')::uuid) ORDER BY id LIMIT 51", q.project, r.Cursor)
		if err != nil {
			return nil, err
		}
		return ticketPage(out), nil
	case "webhook":
		if !s.allowedHook(in.Destination) {
			return nil, Bad
		}
		ref, err := id(ctx, tx)
		if err != nil {
			return nil, err
		}
		proof, encrypted, err := s.hookSecret(q.project, ref)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO hooks(project_id,id,destination,secret) VALUES($1,$2,$3,$4)", q.project, ref, in.Destination, encrypted); err != nil {
			return nil, err
		}
		return M{"subscription_ref": ref, "signing_secret": proof}, audit(ctx, q, "webhook", ref)
	case "webhookDetail":
		var details M
		err := tx.QueryRow(ctx, "SELECT "+hookProjection+" FROM hooks WHERE project_id=$1 AND id=$2", q.project, r.ID).Scan(&details)
		return details, err
	}

	var destination string
	var active bool
	var revoked *time.Time
	var version int64
	err := tx.QueryRow(ctx, "SELECT destination,active,revoked_at,version FROM hooks WHERE project_id=$1 AND id=$2", q.project, r.ID).Scan(&destination, &active, &revoked, &version)
	if errors.Is(err, pgx.ErrNoRows) && r.Op == "disableWebhook" {
		return nil, Conflict
	}
	if err != nil {
		return nil, err
	}
	if r.Op == "webhookDeliveries" {
		return list(ctx, tx, `SELECT jsonb_build_object('event_id',event_id,'kind',kind,'state',state,
			'attempt',attempt,'next_attempt_at',CASE WHEN state='queued' THEN available END)
			FROM hook_jobs WHERE project_id=$1 AND hook=$2 ORDER BY available DESC,event_id LIMIT 100`, q.project, r.ID)
	}
	if r.Op == "disableWebhook" {
		if revoked == nil {
			if _, err = tx.Exec(ctx, "UPDATE hooks SET active=false,revoked_at=now(),version=version+1 WHERE project_id=$1 AND id=$2", q.project, r.ID); err != nil {
				return nil, err
			}
			if err = cancelHookJobs(ctx, q, r.ID); err != nil {
				return nil, err
			}
			err = audit(ctx, q, "disableWebhook", r.ID)
		}
		return M{"active": false}, err
	}
	if version != in.Version || revoked != nil {
		return nil, Conflict
	}

	var proof string
	var encrypted []byte
	rotate := r.Op == "rotateWebhook"
	if r.Op == "editWebhook" {
		rotate = destination != in.Destination
		if (rotate || in.Enabled) && !s.allowedHook(in.Destination) {
			return nil, Bad
		}
		destination, active = in.Destination, in.Enabled
	}
	if rotate {
		proof, encrypted, err = s.hookSecret(q.project, r.ID)
		if err != nil {
			return nil, err
		}
	}
	if r.Op == "editWebhook" && (!active || rotate) {
		if err = cancelHookJobs(ctx, q, r.ID); err != nil {
			return nil, err
		}
	}
	var result M
	err = tx.QueryRow(ctx, `UPDATE hooks SET destination=$3,active=$4,secret=coalesce($5,secret),version=version+1
		WHERE project_id=$1 AND id=$2 RETURNING `+hookProjection, q.project, r.ID, destination, active, encrypted).Scan(&result)
	if err != nil {
		return nil, err
	}
	if rotate {
		result["signing_secret"] = proof
	}
	return result, audit(ctx, q, r.Op, r.ID)
}

func (s *Service) allowedHook(destination string) bool {
	return len(destination) <= 2048 && s.Events != nil && s.Events.Allowed(destination)
}

func (s *Service) hookSecret(project, hook string) (string, []byte, error) {
	proof := security.Token()
	encrypted, err := security.Seal(s.Key, project+"/"+hook+"/hook", proof)
	return proof, encrypted, err
}

func cancelHookJobs(ctx context.Context, q scope, hook string) error {
	_, err := q.tx.Exec(ctx, "UPDATE hook_jobs SET state='cancelled' WHERE project_id=$1 AND ($2='' OR hook=nullif($2,'')::uuid) AND state='queued'", q.project, hook)
	return err
}
