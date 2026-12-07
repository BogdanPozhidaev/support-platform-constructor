package application

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

type TelegramClient interface {
	Identify(context.Context, string) (string, error)
	Configure(context.Context, string, string, string) error
	Send(context.Context, string, string, string) (string, error)
}
type Incoming struct {
	Event                int64
	Address, Text, Photo string
}

func (s *Service) channel(ctx context.Context, q scope, r Request) (M, error) {
	if q.role != "owner" {
		return nil, Denied
	}
	if s.Telegram == nil {
		return nil, &Fault{503, "channel_unavailable"}
	}
	ref := r.ID
	if r.Op == "disableChannel" {
		var id string
		e := q.tx.QueryRow(ctx, "UPDATE channels SET active=false,setup=NULL WHERE project_id=$1 AND id=$2 RETURNING id", q.project, ref).Scan(&id)
		return M{"active": false}, e
	}
	bot, e := s.Telegram.Identify(ctx, r.Input.Token)
	if e != nil {
		return nil, &Fault{422, "bot_verification_failed"}
	}
	if r.Op == "channel" {
		ref, e = id(ctx, q.tx)
		if e != nil {
			return nil, e
		}
	}
	aad := q.project + "/" + ref
	enc, e := security.Seal(s.Key, aad, r.Input.Token)
	if e != nil {
		return nil, e
	}
	proof := security.Token()
	setup, e := security.Seal(s.Key, aad+"/setup", proof)
	if e != nil {
		return nil, e
	}
	if r.Op == "channel" {
		_, e = q.tx.Exec(ctx, "INSERT INTO channels(project_id,id,bot_key,token,proof,setup,active) VALUES($1,$2,$3,$4,$5,$6,false)", q.project, ref, bot, enc, security.Digest(proof), setup)
	} else {
		var matched string
		e = q.tx.QueryRow(ctx, "UPDATE channels SET token=$4,proof=$5,setup=$6,active=false WHERE project_id=$1 AND id=$2 AND bot_key=$3 RETURNING id", q.project, ref, bot, enc, security.Digest(proof), setup).Scan(&matched)
	}
	if e != nil {
		return nil, e
	}
	return M{"integration_ref": ref, "status": "registered"}, nil
}
func (s *Service) Ingest(ctx context.Context, project, channel, proof string, v Incoming) error {
	if v.Event < 0 || proof == "" {
		return Bad
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, project); e != nil {
		return e
	}
	var expected []byte
	e = tx.QueryRow(ctx, `SELECT c.proof FROM channels c JOIN projects p ON p.id=c.project_id WHERE c.project_id=$1 AND c.id=$2 AND c.active AND NOT p.archived FOR UPDATE OF p`, project, channel).Scan(&expected)
	if e != nil || subtle.ConstantTimeCompare(expected, security.Digest(proof)) != 1 {
		return Denied
	}
	if len(v.Photo) > 1024 {
		return Bad
	}
	if v.Photo != "" && v.Text == "" {
		v.Text = "[изображение]"
	}
	if v.Address == "" || v.Text == "" {
		return nil
	}
	tag, e := tx.Exec(ctx, "INSERT INTO inbox VALUES($1,$2,$3) ON CONFLICT DO NOTHING", project, channel, v.Event)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	route := project + "/" + channel
	addr, e := security.Seal(s.Key, route+"/address", v.Address)
	if e != nil {
		return e
	}
	var customer string
	e = tx.QueryRow(ctx, `INSERT INTO customers(project_id,channel,lookup,address) VALUES($1,$2,$3,$4) ON CONFLICT(project_id,channel,lookup) DO UPDATE SET address=EXCLUDED.address RETURNING id`, project, channel, security.Lookup(s.Key, route+"/"+v.Address), addr).Scan(&customer)
	if e != nil {
		return e
	}
	q := scope{tx: tx, project: project}
	var ticket, state string
	e = tx.QueryRow(ctx, "SELECT id,state FROM tickets WHERE project_id=$1 AND customer=$2 AND state<>'closed' FOR UPDATE", project, customer).Scan(&ticket, &state)
	if errors.Is(e, pgx.ErrNoRows) {
		ticket, e = newTicket(ctx, q, customer)
		if e == nil {
			e = audit(ctx, q, "ticket.created", ticket)
		}
	}
	if e != nil {
		return e
	}
	if state == "paused" {
		if strings.TrimSpace(v.Text) == "" || len(v.Text) > 16000 {
			return Bad
		}
		var source []byte
		if v.Photo != "" {
			source, e = security.Seal(s.Key, route+"/photo", v.Photo)
			if e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, "INSERT INTO paused_inbox(project_id,ticket,body,photo) VALUES($1,$2,$3,$4)", project, ticket, v.Text, source); e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	msg, e := appendMessage(ctx, q, ticket, "incoming", v.Text)
	if e == nil && v.Photo != "" {
		var source []byte
		source, e = security.Seal(s.Key, route+"/photo", v.Photo)
		if e == nil {
			_, e = tx.Exec(ctx, "INSERT INTO attachments(project_id,ticket,message_id,state,source_ref) VALUES($1,$2,$3,'reserved',$4)", project, ticket, msg["message_ref"], source)
		}
	}
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) Work(ctx context.Context, project string) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, project); e != nil {
		return e
	}
	var lockID string
	e = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 FOR UPDATE SKIP LOCKED", project).Scan(&lockID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "UPDATE deliveries SET state='unknown' WHERE project_id=$1 AND state='sending' AND available<now()", project)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO notifications(project_id,ticket,kind) SELECT t.project_id,t.id,'sla_due' FROM tickets t JOIN configs c ON (c.project_id,c.version)=(t.project_id,t.config_version) JOIN projects p ON p.id=t.project_id WHERE t.project_id=$1 AND NOT p.archived AND t.state NOT IN ('closed','paused') AND c.notify_due AND t.due_at<=now() ON CONFLICT DO NOTHING`, project)
	if e != nil {
		return e
	}
	var mid, cid, text string
	var token, address []byte
	var allowed bool
	var attempts int
	e = tx.QueryRow(ctx, `SELECT d.message_id,ch.id,m.body,ch.token,c.address,d.attempt,(NOT EXISTS(SELECT 1 FROM role_permissions rp WHERE rp.project_id=p.id AND rp.role=mb.role AND p.owner<>d.actor AND NOT ('messages.send'=ANY(rp.allowed))) AND NOT p.archived AND ch.active AND t.state='working' AND a.enabled AND coalesce(mb.active AND ((mb.role='moderator' AND p.owner<>d.actor) OR t.assignee=d.actor),false)) FROM deliveries d JOIN messages m ON (m.project_id,m.id)=(d.project_id,d.message_id) JOIN tickets t ON (t.project_id,t.id)=(m.project_id,m.ticket) JOIN customers c ON (c.project_id,c.id)=(t.project_id,t.customer) JOIN channels ch ON (ch.project_id,ch.id)=(c.project_id,c.channel) JOIN projects p ON p.id=t.project_id JOIN accounts a ON a.id=d.actor LEFT JOIN memberships mb ON (mb.project_id,mb.account)=(p.id,d.actor) WHERE d.project_id=$1 AND t.state<>'paused' AND d.state IN ('queued','retry') AND d.available<=now() AND NOT EXISTS(SELECT 1 FROM messages prev JOIN deliveries pd ON (pd.project_id,pd.message_id)=(prev.project_id,prev.id) WHERE prev.project_id=m.project_id AND prev.ticket=m.ticket AND prev.seq<m.seq AND pd.state NOT IN ('delivered','failed')) ORDER BY d.available FOR UPDATE OF d,p SKIP LOCKED LIMIT 1`, project).Scan(&mid, &cid, &text, &token, &address, &attempts, &allowed)
	if errors.Is(e, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if e != nil {
		return e
	}
	if !allowed {
		_, e = tx.Exec(ctx, "UPDATE deliveries SET state='failed' WHERE project_id=$1 AND message_id=$2", project, mid)
		if e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	var lease string
	e = tx.QueryRow(ctx, "UPDATE deliveries SET state='sending',lease=gen_random_uuid(),attempt=attempt+1,available=now()+interval '2 minutes' WHERE project_id=$1 AND message_id=$2 RETURNING lease", project, mid).Scan(&lease)
	if e != nil {
		return e
	}
	aad := project + "/" + cid
	secret, e := security.Open(s.Key, aad, token)
	if e != nil {
		return e
	}
	chat, e := security.Open(s.Key, aad+"/address", address)
	if e != nil {
		return e
	}
	var ref, status string
	var sum, photo []byte
	media, hasMedia := s.Telegram.(MediaChannel)
	err := tx.QueryRow(ctx, "SELECT id,state,clean_digest FROM attachments WHERE project_id=$1 AND message_id=$2 FOR SHARE", project, mid).Scan(&ref, &status, &sum)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if ref != "" {
		if status != "ready" || !hasMedia {
			_, e = tx.Exec(ctx, "UPDATE deliveries SET state='failed' WHERE project_id=$1 AND message_id=$2", project, mid)
			if e != nil {
				return e
			}
			return tx.Commit(ctx)
		}
		photo, e = checkedObject(ctx, s.Blobs, fileKey(project, ref, "clean"), sum)
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	var state string
	var sendErr error
	if photo != nil {
		state, sendErr = media.SendPhoto(ctx, secret, chat, text, photo)
	} else {
		state, sendErr = s.Telegram.Send(ctx, secret, chat, text)
	}
	if sendErr != nil && state == "" {
		state = "unknown"
	}
	if state == "retry" && attempts >= 4 {
		state = "failed"
	}
	done, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer done.Rollback(ctx)
	if e = Scope(ctx, done, project); e != nil {
		return e
	}
	_, e = done.Exec(ctx, "UPDATE deliveries SET state=$4,available=now()+make_interval(secs=>$5),lease=NULL WHERE project_id=$1 AND message_id=$2 AND lease=$3 AND state='sending'", project, mid, lease, state, 60*(1<<min(attempts, 5)))
	if e != nil {
		return e
	}
	return done.Commit(ctx)
}
