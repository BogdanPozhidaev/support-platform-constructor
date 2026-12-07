package application

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/domain"
	"supportplatform/internal/security"
)

func (s *Service) global(ctx context.Context, q scope, r Request) (M, error) {
	switch r.Op {
	case "me":
		var email string
		e := q.tx.QueryRow(ctx, "SELECT email FROM accounts WHERE id=$1", q.actor).Scan(&email)
		return M{"id": q.actor, "email": email}, e
	case "projects":
		if _, e := q.tx.Exec(ctx, "SELECT set_config('app.actor',$1,true)", q.actor); e != nil {
			return nil, e
		}
		return list(ctx, q.tx, "SELECT jsonb_build_object('id',project_id) FROM memberships WHERE account=$1 AND active ORDER BY project_id", q.actor)
	case "createProject":
		name := strings.TrimSpace(r.Input.Name)
		if name == "" || len(name) > 120 {
			return nil, Bad
		}
		p, e := id(ctx, q.tx)
		if e != nil {
			return nil, e
		}
		q.project = p
		if e = Scope(ctx, q.tx, p); e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(ctx, "INSERT INTO projects(id,owner,name) VALUES($1,$2,$3)", p, q.actor, name); e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(ctx, "INSERT INTO memberships(project_id,account,role) VALUES($1,$2,'moderator')", p, q.actor); e != nil {
			return nil, e
		}
		if _, e = q.tx.Exec(ctx, "INSERT INTO configs VALUES($1,1,'anonymous',1440,false)", p); e != nil {
			return nil, e
		}
		return M{"id": p, "version": 1}, audit(ctx, q, "project.created", p)
	}
	return nil, Missing
}
func (s *Service) redeem(ctx context.Context, q scope, r Request) (M, error) {
	var role string
	var invite string
	e := q.tx.QueryRow(ctx, `UPDATE invites i SET state='used',redeemed_by=$3 FROM projects p,accounts a WHERE i.project_id=$1 AND i.digest=$2 AND p.id=i.project_id AND NOT p.archived AND p.owner=i.issuer AND a.id=$3 AND a.verified AND a.email=i.email AND i.expires>now() AND i.state='issued' RETURNING i.role,i.id`, q.project, security.Digest(r.Input.Proof), q.actor).Scan(&role, &invite)
	if e != nil {
		return nil, e
	}
	if _, e = q.tx.Exec(ctx, "INSERT INTO memberships(project_id,account,role,active,invite_id) VALUES($1,$2,$3,false,$4)", q.project, q.actor, role, invite); e != nil {
		return nil, e
	}
	token, e := credential(ctx, q.tx, q.actor, "activate", 600)
	if e != nil {
		return nil, e
	}
	if _, e = q.tx.Exec(ctx, "UPDATE sessions SET activation_project=$2 WHERE digest=$1", security.Digest(token), q.project); e != nil {
		return nil, e
	}
	return M{"temporary_credential": token, "next": "totp"}, audit(ctx, q, "invite.redeemed", invite)
}
func (s *Service) project(ctx context.Context, q scope, r Request) (M, func() error, error) {
	in := r.Input
	tx := q.tx
	var out M
	var e error
	switch r.Op {
	case "analytics":
		out, e = analytics(ctx, q, r)
	case "invites":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		out, e = list(ctx, tx, "SELECT jsonb_build_object('id',id,'role',role,'expires',expires,'state',CASE WHEN state='issued' AND expires<=now() THEN 'expired' ELSE state END) FROM invites WHERE project_id=$1 ORDER BY expires DESC LIMIT 100", q.project)
	case "channels":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		out, e = list(ctx, tx, "SELECT jsonb_build_object('id',id,'type','telegram','state',CASE WHEN setup IS NOT NULL THEN 'configuring' WHEN active THEN 'active' ELSE 'disabled' END) FROM channels WHERE project_id=$1 ORDER BY id LIMIT 100", q.project)
	case "exportStart", "exportResult":
		out, e = s.export(ctx, q, r)
	case "customer":
		var obj M
		e = tx.QueryRow(ctx, `SELECT jsonb_build_object('public_ref',pseudonym,'display_label','Клиент '||left(pseudonym::text,12)) FROM tickets WHERE project_id=$1 AND pseudonym=$2 AND (assignee=$3 OR $4)`, q.project, r.ID, q.actor, q.role == "moderator").Scan(&obj)
		out = obj
	case "publishPermissions":
		out, e = publishPermissions(ctx, q, r)
	case "roles":
		return M{"items": []string{"owner", "moderator", "operator"}, "delegable": []string{"moderator", "operator"}}, nil, nil
	case "deliveries":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		out, e = list(ctx, tx, "SELECT jsonb_build_object('message_ref',message_id,'state',state,'attempt',attempt) FROM deliveries WHERE project_id=$1 ORDER BY available DESC LIMIT 100", q.project)
	case "diagnostics":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		e = tx.QueryRow(ctx, `SELECT jsonb_build_object(
			'delivery_pending',(SELECT count(*) FROM deliveries WHERE project_id=$1 AND state IN ('queued','retry','sending')),
			'delivery_unknown',(SELECT count(*) FROM deliveries WHERE project_id=$1 AND state='unknown'),
			'webhook_failed',(SELECT count(*) FROM hook_jobs WHERE project_id=$1 AND state='failed'),
			'file_quarantine',(SELECT count(*) FROM attachments WHERE project_id=$1 AND state='quarantine'),
			'file_cleanup_pending',(SELECT count(*) FROM attachments WHERE project_id=$1 AND cleanup_pending)
		)`, q.project).Scan(&out)
	case "resolveDelivery":
		if q.role != "owner" || time.Since(q.fresh) > 5*time.Minute {
			return nil, nil, Denied
		}
		if in.State != "failed" && in.State != "delivered" {
			return nil, nil, Bad
		}
		var mid string
		e = tx.QueryRow(ctx, "UPDATE deliveries SET state=$3 WHERE project_id=$1 AND message_id=$2 AND state='unknown' RETURNING message_id", q.project, r.ID, in.State).Scan(&mid)
		if e == nil {
			e = audit(ctx, q, "delivery.reconciled."+in.State, mid)
		}
		out = M{"state": in.State}
	case "project", "permissions":
		var name string
		e = tx.QueryRow(ctx, "SELECT name FROM projects WHERE id=$1", q.project).Scan(&name)
		out = M{"id": q.project, "name": name, "role": q.role, "version": q.version, "can_manage_members": q.role == "owner", "can_read_audit": q.role == "owner"}
		if r.Op == "permissions" && e == nil {
			out["permissions"], e = permissions(ctx, q)
		}
	case "editProject", "archive":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		if in.Version != q.version {
			return nil, nil, Conflict
		}
		if r.Op == "archive" {
			_, e = tx.Exec(ctx, "UPDATE projects SET archived=true,version=version+1 WHERE id=$1", q.project)
		} else {
			_, e = tx.Exec(ctx, "UPDATE projects SET name=$2,version=version+1 WHERE id=$1", q.project, in.Name)
		}
		out = M{"version": q.version + 1}
	case "members":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		out, e = list(ctx, tx, "SELECT jsonb_build_object('membership',account,'active',active,'role',CASE WHEN account=$2 THEN 'owner' ELSE role END) FROM memberships WHERE project_id=$1 ORDER BY account", q.project, q.owner)
	case "remove", "role":
		if q.role != "owner" || r.ID == q.owner {
			return nil, nil, Denied
		}
		if in.Version != q.version {
			return nil, nil, Conflict
		}
		if r.Op == "remove" {
			if _, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1 AND activation_project=$2", r.ID, q.project); e != nil {
				return nil, nil, e
			}
			var got string
			e = tx.QueryRow(ctx, "DELETE FROM memberships WHERE project_id=$1 AND account=$2 RETURNING account", q.project, r.ID).Scan(&got)
			if e == nil {
				_, e = tx.Exec(ctx, "UPDATE tickets SET assignee=NULL,state=CASE WHEN state IN ('closed','paused') THEN state ELSE 'created' END,version=version+1 WHERE project_id=$1 AND assignee=$2", q.project, r.ID)
			}
		} else {
			if in.Role != "operator" && in.Role != "moderator" {
				return nil, nil, Bad
			}
			var got string
			e = tx.QueryRow(ctx, "UPDATE memberships SET role=$3 WHERE project_id=$1 AND account=$2 RETURNING account", q.project, r.ID, in.Role).Scan(&got)
		}
		if e == nil {
			_, e = tx.Exec(ctx, "UPDATE projects SET version=version+1 WHERE id=$1", q.project)
		}
		out = M{"version": q.version + 1}
	case "invite":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		email, ok := emailAddress(in.Email)
		if !ok || (in.Role != "moderator" && in.Role != "operator") {
			return nil, nil, Bad
		}
		token := security.Token()
		var ref string
		// A consumed invitation remains tied to its pending membership. A new
		// invitation may replace it after the activation credential expires.
		_, e = tx.Exec(ctx, `DELETE FROM memberships m USING accounts a
			WHERE m.project_id=$1 AND m.account=a.id AND a.email=$2 AND NOT m.active
			AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.account=m.account
			AND s.activation_project=m.project_id AND s.expires>now()
			AND s.scope IN ('activate','change_password'))`, q.project, email)
		if e != nil {
			return nil, nil, e
		}
		if _, e = tx.Exec(ctx, "UPDATE invites SET state='revoked' WHERE project_id=$1 AND email=$2 AND state='issued'", q.project, email); e != nil {
			return nil, nil, e
		}
		e = tx.QueryRow(ctx, "INSERT INTO invites(project_id,issuer,email,role,digest,expires) VALUES($1,$2,$3,$4,$5,now()+interval '1 day') RETURNING id", q.project, q.actor, email, in.Role, security.Digest(token)).Scan(&ref)
		if e == nil {
			e = audit(ctx, q, "invite.issued", ref)
		}
		return M{"id": ref}, func() error { return s.Mail.Send(ctx, email, "invite", q.project+" "+token) }, e
	case "revokeInvite":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		var redeemed *string
		e = tx.QueryRow(ctx, "UPDATE invites SET state='revoked' WHERE project_id=$1 AND id=$2 AND (state='issued' OR (state='used' AND EXISTS(SELECT 1 FROM memberships m WHERE m.project_id=invites.project_id AND m.account=invites.redeemed_by AND m.invite_id=invites.id AND NOT m.active))) RETURNING redeemed_by", q.project, r.ID).Scan(&redeemed)
		if e == nil && redeemed != nil {
			_, e = tx.Exec(ctx, "DELETE FROM memberships WHERE project_id=$1 AND account=$2 AND NOT active", q.project, *redeemed)
			if e == nil {
				_, e = tx.Exec(ctx, "DELETE FROM sessions WHERE account=$1 AND activation_project=$2", *redeemed, q.project)
			}
		}
		out = M{"revoked": true}
	case "offer", "accept", "cancel":
		out, e = s.ownership(ctx, q, r)
		if e == nil {
			e = audit(ctx, q, "ownership."+r.Op, out["transfer_ref"].(string))
		}
	case "transfers":
		out, e = list(ctx, tx, `SELECT jsonb_build_object('transfer_ref',id,'expected_version',expected,
			'expires',expires,'state',CASE WHEN state='pending' AND expires<=now() THEN 'expired' ELSE state END,
			'direction',CASE WHEN recipient=$2 THEN 'incoming' ELSE 'outgoing' END)
			FROM transfers WHERE project_id=$1 AND (issuer=$2 OR recipient=$2) ORDER BY expires DESC LIMIT 100`, q.project, q.actor)
	case "config":
		out, e = config(ctx, q)
	case "presets":
		return M{"items": []string{"anonymous", "standard", "custom"}}, nil, nil
	case "publish":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		if !domain.ValidPreset(in.Preset) || in.Minutes < 1 || in.Minutes > 43200 {
			return nil, nil, Bad
		}
		var version int64
		e = tx.QueryRow(ctx, `INSERT INTO configs SELECT $1,max(version)+1,$3,$4,$5 FROM configs WHERE project_id=$1 HAVING max(version)=$2 RETURNING version`, q.project, in.Version, in.Preset, in.Minutes, in.Notify).Scan(&version)
		if e == pgx.ErrNoRows {
			return nil, nil, Conflict
		}
		out = M{"version": version}
	case "audit":
		if q.role != "owner" {
			return nil, nil, Denied
		}
		out, e = list(ctx, tx, "SELECT jsonb_build_object('action',action,'object_ref',object_ref,'time',at) FROM audit WHERE project_id=$1 ORDER BY at DESC LIMIT 100", q.project)
	case "channel", "disableChannel", "rotateChannel":
		out, e = s.channel(ctx, q, r)
		if e == nil && r.Op != "disableChannel" {
			ref := out["integration_ref"].(string)
			if e = audit(ctx, q, r.Op, ref); e != nil {
				return nil, nil, e
			}
			return out, func() error { return s.Provision(ctx, q.project, ref) }, nil
		}
	case "reserveFile", "fileStatus", "deleteFile", "uploadFile", "downloadFile":
		out, e = s.file(ctx, q, r)
	case "webhook", "webhooks", "webhookDetail", "editWebhook", "rotateWebhook", "disableWebhook", "webhookDeliveries":
		out, e = s.webhook(ctx, q, r)
	case "workflow", "setWorkflow", "automation", "retention", "settings", "preference", "draft", "publishDraft", "sla":
		out, e = s.policy(ctx, q, r)
	case "automationRules", "createAutomationRule", "publishAutomationRule":
		out, e = s.automationRule(ctx, q, r)
	default:
		out, e = s.conversation(ctx, q, r)
		return out, nil, e
	}
	if e == nil {
		switch r.Op {
		case "editProject", "archive", "remove", "role", "revokeInvite", "publish", "disableChannel", "deleteFile":
			e = audit(ctx, q, r.Op, r.ID)
		}
	}
	return out, nil, e
}
func config(ctx context.Context, q scope) (M, error) {
	var m M
	e := q.tx.QueryRow(ctx, "SELECT jsonb_build_object('version',version,'preset',preset,'sla_minutes',sla_minutes,'notify_due',notify_due) FROM configs WHERE project_id=$1 ORDER BY version DESC LIMIT 1", q.project).Scan(&m)
	return m, e
}
func (s *Service) ownership(ctx context.Context, q scope, r Request) (M, error) {
	i := r.Input
	var ref string
	var e error
	if time.Since(q.fresh) > 5*time.Minute {
		return nil, Denied
	}
	switch r.Op {
	case "offer":
		if q.role != "owner" || i.Member == q.owner {
			return nil, Denied
		}
		if i.Version != q.version {
			return nil, Conflict
		}
		e = q.tx.QueryRow(ctx, `INSERT INTO transfers(project_id,issuer,recipient,expected,expires) SELECT $1,$2,account,$3,now()+interval '15 min' FROM memberships WHERE project_id=$1 AND account=$4 AND active RETURNING id`, q.project, q.actor, q.version, i.Member).Scan(&ref)
	case "cancel":
		e = q.tx.QueryRow(ctx, "UPDATE transfers SET state='cancelled' WHERE project_id=$1 AND id=$2 AND (issuer=$3 OR recipient=$3) AND state='pending' RETURNING id", q.project, r.ID, q.actor).Scan(&ref)
	case "accept":
		if i.Version != q.version {
			return nil, Conflict
		}
		e = q.tx.QueryRow(ctx, `UPDATE transfers SET state='accepted' WHERE project_id=$1 AND id=$2 AND issuer=$3 AND recipient=$4 AND expected=$5 AND expires>now() AND state='pending' AND EXISTS(SELECT 1 FROM accounts WHERE id=$3 AND enabled) RETURNING id`, q.project, r.ID, q.owner, q.actor, q.version).Scan(&ref)
		if e == nil {
			_, e = q.tx.Exec(ctx, "UPDATE projects SET owner=$2,version=version+1 WHERE id=$1", q.project, q.actor)
		}
		if e == nil {
			_, e = q.tx.Exec(ctx, "DELETE FROM memberships WHERE project_id=$1 AND account=$2", q.project, q.owner)
		}
		if e == nil {
			_, e = q.tx.Exec(ctx, "UPDATE tickets SET assignee=NULL,state=CASE WHEN state IN ('closed','paused') THEN state ELSE 'created' END,version=version+1 WHERE project_id=$1 AND assignee=$2", q.project, q.owner)
		}
		if e == nil {
			_, e = q.tx.Exec(ctx, "UPDATE hooks SET active=false,revoked_at=now(),version=version+1 WHERE project_id=$1 AND revoked_at IS NULL", q.project)
		}
		if e == nil {
			e = cancelHookJobs(ctx, q, "")
		}
	}
	return M{"transfer_ref": ref}, e
}
