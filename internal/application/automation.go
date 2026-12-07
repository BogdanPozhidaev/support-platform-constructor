package application

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s *Service) automationRule(ctx context.Context, q scope, r Request) (M, error) {
	if q.role != "owner" {
		return nil, Denied
	}
	if r.Op == "automationRules" {
		return list(ctx, q.tx, `SELECT jsonb_build_object('id',id,'trigger',trigger_action,'state',transition_state,
            'enabled',enabled,'version',version) FROM automation_rules WHERE project_id=$1 ORDER BY id LIMIT 100`, q.project)
	}
	in := r.Input
	switch in.Trigger {
	case "ticket.created", "ticket.claimed", "ticket.transition":
	default:
		return nil, Bad
	}
	if in.State != "" && in.Trigger != "ticket.transition" {
		return nil, Bad
	}
	var ref string
	var version int64
	var err error
	if r.Op == "createAutomationRule" {
		err = q.tx.QueryRow(ctx, `INSERT INTO automation_rules(project_id,trigger_action,transition_state,enabled,version)
            SELECT $1,$2,nullif($3,''),$4,1 WHERE (SELECT count(*) FROM automation_rules WHERE project_id=$1)<100
            RETURNING id,version`, q.project, in.Trigger, in.State, in.Enabled).Scan(&ref, &version)
	} else {
		err = q.tx.QueryRow(ctx, `UPDATE automation_rules SET trigger_action=$3,transition_state=nullif($4,''),
            enabled=$5,version=version+1 WHERE project_id=$1 AND id=$2 AND version=$6
            RETURNING id,version`, q.project, r.ID, in.Trigger, in.State, in.Enabled, in.Version).Scan(&ref, &version)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, Conflict
	}
	if err != nil {
		return nil, err
	}
	return M{"id": ref, "version": version}, audit(ctx, q, "automation.rule_published", ref)
}

func applyAutomations(ctx context.Context, q scope, action, ticket string) error {
	switch action {
	case "ticket.created", "ticket.claimed", "ticket.transition":
	default:
		return nil
	}
	// A rule emits at most one notification for a ticket. It never writes
	// ticket state or emits another automation trigger.
	_, err := q.tx.Exec(ctx, `INSERT INTO notifications(project_id,ticket,kind)
        SELECT t.project_id,t.id,'automation:'||r.id::text FROM tickets t
        JOIN automation_rules r ON r.project_id=t.project_id
        WHERE t.project_id=$1 AND t.id=$2 AND r.enabled AND r.trigger_action=$3
        AND (r.transition_state IS NULL OR r.transition_state=t.state)
        ON CONFLICT DO NOTHING`, q.project, ticket, action)
	return err
}
