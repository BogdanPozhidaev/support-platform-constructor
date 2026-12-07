package application

import (
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"supportplatform/internal/domain"
)

type ticket struct {
	ID, State, Assignee string
	Version             int64
}

func loadTicket(ctx context.Context, q scope, id string) (ticket, error) {
	var t ticket
	e := q.tx.QueryRow(ctx, `SELECT id,state,coalesce(assignee::text,''),version FROM tickets WHERE project_id=$1 AND id=$2 FOR UPDATE`, q.project, id).Scan(&t.ID, &t.State, &t.Assignee, &t.Version)
	if e == nil && q.role != "moderator" && t.Assignee != q.actor && t.Assignee != "" {
		return t, Missing
	}
	return t, e
}
func newTicket(ctx context.Context, q scope, customer string) (string, error) {
	var ref string
	e := q.tx.QueryRow(ctx, `INSERT INTO tickets(project_id,customer,config_version,workflow_version,due_at) SELECT $1,nullif($2,'')::uuid,version,(SELECT max(version) FROM workflows WHERE project_id=$1),now()+make_interval(mins=>sla_minutes) FROM configs WHERE project_id=$1 ORDER BY version DESC LIMIT 1 RETURNING id`, q.project, customer).Scan(&ref)
	if e == nil {
		_, e = q.tx.Exec(ctx, `WITH candidate AS (SELECT m.account FROM memberships m JOIN accounts a ON a.id=m.account JOIN projects p ON p.id=m.project_id JOIN settings s ON s.project_id=p.id WHERE p.id=$1 AND s.assign_mode='least_loaded' AND m.active AND a.enabled AND m.role='operator' AND m.account<>p.owner ORDER BY (SELECT count(*) FROM tickets w WHERE w.project_id=p.id AND w.assignee=m.account AND w.state<>'closed'),m.account LIMIT 1) UPDATE tickets SET assignee=c.account,state='assigned' FROM candidate c WHERE tickets.project_id=$1 AND tickets.id=$2`, q.project, ref)
	}
	return ref, e
}
func appendMessage(ctx context.Context, q scope, ref, kind, text string) (M, error) {
	if strings.TrimSpace(text) == "" || len(text) > 16000 {
		return nil, Bad
	}
	var seq int64
	var mid string
	e := q.tx.QueryRow(ctx, `UPDATE tickets SET seq=seq+1,last_message_at=greatest(last_message_at,now()),
		last_customer_message_at=CASE WHEN $3='incoming' THEN greatest(last_customer_message_at,now()) ELSE last_customer_message_at END,
		last_operator_message_at=CASE WHEN $3='reply' THEN greatest(last_operator_message_at,now()) ELSE last_operator_message_at END
		WHERE project_id=$1 AND id=$2 AND state<>'closed' RETURNING seq`, q.project, ref, kind).Scan(&seq)
	if e != nil {
		return nil, e
	}
	e = q.tx.QueryRow(ctx, "INSERT INTO messages(project_id,ticket,seq,kind,body) VALUES($1,$2,$3,$4,$5) RETURNING id", q.project, ref, seq, kind, text).Scan(&mid)
	if e != nil {
		return nil, e
	}
	status := "local"
	if kind == "reply" {
		var bound bool
		e = q.tx.QueryRow(ctx, "SELECT customer IS NOT NULL FROM tickets WHERE project_id=$1 AND id=$2", q.project, ref).Scan(&bound)
		if e != nil {
			return nil, e
		}
		if !bound {
			return nil, Conflict
		}
		_, e = q.tx.Exec(ctx, "INSERT INTO deliveries(project_id,message_id,actor) VALUES($1,$2,$3)", q.project, mid, q.actor)
		status = "queued"
	}
	return M{"message_ref": mid, "seq": seq, "delivery_state": status}, e
}
func (s *Service) conversation(ctx context.Context, q scope, r Request) (M, error) {
	i := r.Input
	switch r.Op {
	case "assign":
		return assignTicket(ctx, q, r)
	case "createTicket":
		if !validTicketMetadata(i) {
			return nil, Bad
		}
		return once(ctx, q, r, func() (M, error) {
			ref, e := newTicket(ctx, q, "")
			if e == nil && (i.Subject != nil || i.Priority != nil) {
				_, e = q.tx.Exec(ctx, "UPDATE tickets SET subject=coalesce($3,subject),priority=coalesce($4,priority) WHERE project_id=$1 AND id=$2", q.project, ref, i.Subject, i.Priority)
			}
			if e == nil {
				_, e = appendMessage(ctx, q, ref, "note", i.Text)
			}
			if e == nil {
				e = audit(ctx, q, "ticket.created", ref)
			}
			if e != nil {
				return nil, e
			}
			var state string
			e = q.tx.QueryRow(ctx, "SELECT state FROM tickets WHERE project_id=$1 AND id=$2", q.project, ref).Scan(&state)
			return M{"id": ref, "state": state, "version": 1}, e
		})
	case "tickets":
		return listTickets(ctx, q, r)
	case "notifications":
		return list(ctx, q.tx, `SELECT jsonb_build_object('ticket_ref',t.id,'kind',n.kind,'at',n.created_at) FROM notifications n JOIN tickets t ON (t.project_id,t.id)=(n.project_id,n.ticket) WHERE t.project_id=$1 AND (t.assignee=$2 OR $3) AND NOT EXISTS(SELECT 1 FROM preferences pref WHERE pref.project_id=t.project_id AND pref.account=$2 AND NOT pref.notify) ORDER BY n.created_at DESC LIMIT 100`, q.project, q.actor, q.role == "moderator")
	}
	t, e := loadTicket(ctx, q, r.ID)
	if e != nil {
		return nil, e
	}
	if r.Op == "ticket" {
		var details M
		e = q.tx.QueryRow(ctx, `SELECT `+ticketMetadata+` || jsonb_build_object('id',id,'state',state,'version',version,'has_thread_scope',$3::boolean)
			FROM tickets WHERE project_id=$1 AND id=$2`, q.project, t.ID, q.role == "moderator" || t.Assignee == q.actor).Scan(&details)
		return details, e
	}
	if r.Op == "claim" {
		if i.Version != t.Version || t.State != "created" || t.Assignee != "" {
			return nil, Conflict
		}
		_, e = q.tx.Exec(ctx, "UPDATE tickets SET assignee=$3,state='assigned',version=version+1 WHERE project_id=$1 AND id=$2", q.project, t.ID, q.actor)
		if e == nil {
			e = audit(ctx, q, "ticket.claimed", t.ID)
		}
		return M{"state": "assigned", "version": t.Version + 1}, e
	}
	if q.role != "moderator" && t.Assignee != q.actor {
		return nil, Denied
	}
	switch r.Op {
	case "editTicket":
		if !validTicketMetadata(i) || i.Subject == nil && i.Priority == nil {
			return nil, Bad
		}
		if i.Version != t.Version || t.State == "closed" {
			return nil, Conflict
		}
		_, e = q.tx.Exec(ctx, `UPDATE tickets SET subject=coalesce($3,subject),priority=coalesce($4,priority),version=version+1
			WHERE project_id=$1 AND id=$2`, q.project, t.ID, i.Subject, i.Priority)
	case "history":
		return list(ctx, q.tx, "SELECT jsonb_build_object('action',action,'at',at) FROM audit WHERE project_id=$1 AND object_ref=$2 ORDER BY at DESC LIMIT 100", q.project, t.ID)
	case "messages":
		cursor := int64(0)
		if r.Cursor != "" {
			cursor, e = strconv.ParseInt(r.Cursor, 10, 64)
			if e != nil || cursor < 0 {
				return nil, Bad
			}
		}
		out, e := list(ctx, q.tx, `SELECT jsonb_build_object('id',m.id,'seq',seq,'kind',kind,'text',body,'attachment_ref',(SELECT a.id FROM attachments a WHERE a.project_id=m.project_id AND a.message_id=m.id AND a.state='ready'),'delivery_state',coalesce(d.state,'local')) FROM messages m LEFT JOIN deliveries d ON (d.project_id,d.message_id)=(m.project_id,m.id) WHERE m.project_id=$1 AND ticket=$2 AND seq>$3 ORDER BY seq LIMIT 51`, q.project, t.ID, cursor)
		if e != nil {
			return nil, e
		}
		items := out["items"].([]M)
		out["next_cursor"] = nil
		if len(items) > 50 {
			out["items"] = items[:50]
			out["next_cursor"] = items[49]["seq"]
		}
		return out, nil
	case "send":
		if i.Kind != "reply" && i.Kind != "note" {
			return nil, Bad
		}
		return once(ctx, q, r, func() (M, error) {
			if t.State != "working" {
				return nil, Conflict
			}
			v, e := appendMessage(ctx, q, t.ID, i.Kind, i.Text)
			if e == nil && i.Attachment != "" {
				if i.Kind == "reply" && len([]rune(i.Text)) > 1024 {
					return nil, Bad
				}
				var ref string
				e = q.tx.QueryRow(ctx, "UPDATE attachments SET message_id=$4 WHERE project_id=$1 AND ticket=$2 AND id=$3 AND state='ready' AND message_id IS NULL RETURNING id", q.project, t.ID, i.Attachment, v["message_ref"]).Scan(&ref)
			}
			if e == nil {
				e = audit(ctx, q, "message."+i.Kind, t.ID)
			}
			return v, e
		})
	case "transition":
		if i.Version != t.Version || !domain.CanTransition(t.State, i.State) {
			return nil, Conflict
		}
		var permitted bool
		e = q.tx.QueryRow(ctx, `SELECT t.workflow_version IS NULL OR coalesce((w.edges->$3::text) ? $4::text,false) FROM tickets t LEFT JOIN workflows w ON (w.project_id,w.version)=(t.project_id,t.workflow_version) WHERE t.project_id=$1 AND t.id=$2`, q.project, t.ID, t.State, i.State).Scan(&permitted)
		if e != nil {
			return nil, e
		}
		if !permitted {
			return nil, Conflict
		}
		_, e = q.tx.Exec(ctx, "UPDATE tickets SET state=$3,closed_at=CASE WHEN $3='closed' THEN now() END,version=version+1 WHERE project_id=$1 AND id=$2", q.project, t.ID, i.State)
		if e == nil && t.State == "paused" {
			e = releasePausedInbox(ctx, q, t.ID)
		}
	default:
		return nil, Missing
	}
	if e == nil {
		e = audit(ctx, q, "ticket."+r.Op, t.ID)
	}
	return M{"version": t.Version + 1}, e
}

func releasePausedInbox(ctx context.Context, q scope, ticket string) error {
	_, err := q.tx.Exec(ctx, `WITH held AS (
		DELETE FROM paused_inbox WHERE project_id=$1 AND ticket=$2 RETURNING ordinal,body,photo,arrived_at
	), totals AS (
		SELECT count(*) AS amount,max(arrived_at) AS latest FROM held HAVING count(*)>0
	), sequence AS (
		UPDATE tickets SET seq=seq+totals.amount,last_message_at=greatest(last_message_at,totals.latest),
			last_customer_message_at=greatest(last_customer_message_at,totals.latest)
		FROM totals WHERE project_id=$1 AND id=$2 RETURNING seq-totals.amount AS base
	), ordered AS (
		SELECT held.*,base+row_number() OVER (ORDER BY ordinal) AS message_seq FROM held CROSS JOIN sequence
	), written AS (
		INSERT INTO messages(project_id,ticket,seq,kind,body,created_at)
		SELECT $1,$2,message_seq,'incoming',body,arrived_at FROM ordered RETURNING id,seq
	)
	INSERT INTO attachments(project_id,ticket,message_id,state,source_ref)
	SELECT $1,$2,written.id,'reserved',ordered.photo FROM written JOIN ordered ON ordered.message_seq=written.seq
	WHERE ordered.photo IS NOT NULL`, q.project, ticket)
	return err
}

const ticketMetadata = `jsonb_build_object('subject',subject,'priority',priority,'assignee_ref',assignee,
	'created_at',created_at,'updated_at',updated_at,'last_message_at',last_message_at,
	'last_customer_message_at',last_customer_message_at,'last_operator_message_at',last_operator_message_at)`

func priorityRank(value string) int {
	switch value {
	case "low":
		return 1
	case "normal":
		return 2
	case "high":
		return 3
	case "urgent":
		return 4
	default:
		return 0
	}
}

func validTicketMetadata(i Input) bool {
	if i.Subject != nil && (utf8.RuneCountInString(*i.Subject) > 160 || strings.ContainsFunc(*i.Subject, unicode.IsControl)) {
		return false
	}
	return i.Priority == nil || priorityRank(*i.Priority) != 0
}

func listTickets(ctx context.Context, q scope, r Request) (M, error) {
	if r.Priority != "" && priorityRank(r.Priority) == 0 || r.Sort != "" && r.Sort != "priority" {
		return nil, Bad
	}
	cursor, rank := r.Cursor, 0
	if cursor != "" {
		if r.Sort == "priority" {
			var priority string
			priority, cursor, _ = strings.Cut(cursor, ":")
			rank = priorityRank(priority)
			if rank == 0 {
				return nil, Bad
			}
		}
		if _, err := uuid.Parse(cursor); err != nil {
			return nil, Bad
		}
	}
	out, err := list(ctx, q.tx, `WITH visible AS (
		SELECT t.*,CASE t.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END AS priority_rank
		FROM tickets t WHERE project_id=$1 AND ($2 OR assignee=$3 OR assignee IS NULL)
		AND ($4='' OR state=$4) AND ($7='' OR priority=$7)
		AND ($8='' OR ($8='unassigned' AND assignee IS NULL) OR assignee=nullif(nullif($8,''),'unassigned')::uuid)
		AND ($6='' OR strpos(lower(subject),lower($6))>0 OR $11::boolean AND (assignee=$3 OR $2) AND EXISTS(
			SELECT 1 FROM messages m WHERE m.project_id=t.project_id AND m.ticket=t.id AND strpos(lower(body),lower($6))>0))
	)
	SELECT `+ticketMetadata+` || jsonb_build_object('id',id,'state',state,'version',version,'participant_ref',pseudonym,
		'display_label','Клиент '||left(CASE WHEN EXISTS(
			SELECT 1 FROM configs cv WHERE cv.project_id=t.project_id AND cv.version=t.config_version AND cv.preset='standard'
		) AND (SELECT preset FROM configs cv WHERE cv.project_id=t.project_id ORDER BY version DESC LIMIT 1)='standard'
		THEN coalesce((SELECT c.display_alias::text FROM customers c WHERE c.project_id=t.project_id AND c.id=t.customer),t.pseudonym::text)
		ELSE t.pseudonym::text END,12))
	FROM visible t
	WHERE ($5='' OR CASE WHEN $9 THEN (-priority_rank,id)>(-($10::int),nullif($5,'')::uuid)
		ELSE id>nullif($5,'')::uuid END)
	ORDER BY CASE WHEN $9 THEN priority_rank END DESC,id LIMIT 51`, q.project, q.role == "moderator", q.actor, r.Filter,
		cursor, r.Query, r.Priority, r.Assignee, r.Sort == "priority", rank, q.can("messages.read"))
	if err != nil {
		return nil, err
	}
	out = ticketPage(out)
	if r.Sort == "priority" && out["next_cursor"] != nil {
		last := out["items"].([]M)[49]
		out["next_cursor"] = last["priority"].(string) + ":" + last["id"].(string)
	}
	return out, nil
}

func assignTicket(ctx context.Context, q scope, r Request) (M, error) {
	if !domain.Staff(q.role) {
		return nil, Denied
	}
	t, err := loadTicket(ctx, q, r.ID)
	if err != nil {
		return nil, err
	}
	member := r.Input.Member
	if r.Input.Version != t.Version || t.State == "closed" {
		return nil, Conflict
	}
	state := "created"
	if member != "" {
		var active bool
		err = q.tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM memberships m JOIN accounts a ON a.id=m.account WHERE m.project_id=$1 AND m.account=$2 AND m.active AND a.enabled)", q.project, member).Scan(&active)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, Missing
		}
		state = "assigned"
	}
	if t.State == "paused" {
		state = "paused"
	}
	_, err = q.tx.Exec(ctx, "UPDATE tickets SET assignee=nullif($3,'')::uuid,state=$4,version=version+1 WHERE project_id=$1 AND id=$2", q.project, t.ID, member, state)
	if err == nil {
		err = audit(ctx, q, "ticket.assign", t.ID)
	}
	return M{"version": t.Version + 1}, err
}
