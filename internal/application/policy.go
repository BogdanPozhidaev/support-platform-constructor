package application

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/domain"
	"supportplatform/internal/security"
)

type EventSender interface {
	Allowed(string) bool
	Deliver(context.Context, string, string, string, []byte) error
}

func defaultGraph() map[string][]string {
	return map[string][]string{"created": {"closed"}, "assigned": {"working", "closed"}, "working": {"paused", "closed"}, "paused": {"working", "closed"}}
}
func validGraph(graph map[string][]string) bool {
	if len(graph) != 4 {
		return false
	}
	for state := range defaultGraph() {
		edges := graph[state]
		seen := map[string]bool{}
		for _, to := range edges {
			if !domain.CanTransition(state, to) || seen[to] {
				return false
			}
			seen[to] = true
		}
		if !seen["closed"] {
			return false
		}
	}
	return true
}
func (s *Service) policy(ctx context.Context, q scope, r Request) (M, error) {
	i := r.Input
	tx := q.tx
	switch r.Op {
	case "workflow":
		var v int
		var graph map[string][]string
		e := tx.QueryRow(ctx, "SELECT version,edges FROM workflows WHERE project_id=$1 ORDER BY version DESC LIMIT 1", q.project).Scan(&v, &graph)
		if errors.Is(e, pgx.ErrNoRows) {
			return M{"version": 0, "edges": defaultGraph()}, nil
		}
		return M{"version": v, "edges": graph}, e
	case "preference":
		_, e := tx.Exec(ctx, "INSERT INTO preferences VALUES($1,$2,$3) ON CONFLICT(project_id,account) DO UPDATE SET notify=excluded.notify", q.project, q.actor, i.Notify)
		return M{"notify_due": i.Notify}, e
	case "settings":
		var v M
		e := tx.QueryRow(ctx, `SELECT jsonb_build_object('version',version,'file_days',file_days,'message_days',message_days,'assignment',assign_mode) FROM settings WHERE project_id=$1`, q.project).Scan(&v)
		if errors.Is(e, pgx.ErrNoRows) {
			return M{"version": 1, "assignment": "manual", "file_days": nil, "message_days": nil}, nil
		}
		return v, e
	}
	if q.role != "owner" {
		return nil, Denied
	}
	out := M{}
	var e error
	switch r.Op {
	case "setWorkflow":
		if !validGraph(i.Edges) {
			return nil, Bad
		}
		var version int64
		e = tx.QueryRow(ctx, `INSERT INTO workflows(project_id,version,edges) SELECT $1,coalesce(max(version),0)+1,$3 FROM workflows WHERE project_id=$1 HAVING coalesce(max(version),0)=$2 RETURNING version`, q.project, i.Version, i.Edges).Scan(&version)
		out["version"] = version
	case "automation", "retention":
		if _, e = tx.Exec(ctx, "INSERT INTO settings(project_id) VALUES($1) ON CONFLICT DO NOTHING", q.project); e != nil {
			return nil, e
		}
		var version int64
		if r.Op == "automation" {
			if i.Assignment != "manual" && i.Assignment != "least_loaded" {
				return nil, Bad
			}
			e = tx.QueryRow(ctx, "UPDATE settings SET assign_mode=$3,version=version+1 WHERE project_id=$1 AND version=$2 RETURNING version", q.project, i.Version, i.Assignment).Scan(&version)
		} else {
			if i.FileDays < 0 || i.FileDays > 3650 || i.MessageDays < 0 || i.MessageDays > 3650 {
				return nil, Bad
			}
			e = tx.QueryRow(ctx, "UPDATE settings SET file_days=nullif($3,0),message_days=nullif($4,0),version=version+1 WHERE project_id=$1 AND version=$2 RETURNING version", q.project, i.Version, i.FileDays, i.MessageDays).Scan(&version)
		}
		out["version"] = version
	case "sla":
		if i.Minutes < 1 || i.Minutes > 43200 {
			return nil, Bad
		}
		var v int64
		e = tx.QueryRow(ctx, `INSERT INTO configs SELECT project_id,version+1,preset,$3,$4 FROM configs WHERE project_id=$1 AND version=$2 AND version=(SELECT max(version) FROM configs WHERE project_id=$1) RETURNING version`, q.project, i.Version, i.Minutes, i.Notify).Scan(&v)
		out["version"] = v
	case "draft":
		if !domain.ValidPreset(i.Preset) || i.Minutes < 1 || i.Minutes > 43200 {
			return nil, Bad
		}
		var ref string
		body := M{"preset": i.Preset, "sla_minutes": i.Minutes, "notify_due": i.Notify}
		e = tx.QueryRow(ctx, "INSERT INTO drafts(project_id,base,body) SELECT $1,max(version),$3 FROM configs WHERE project_id=$1 HAVING max(version)=$2 RETURNING id", q.project, i.Version, body).Scan(&ref)
		out["draft_ref"] = ref
	case "publishDraft":
		var v int64
		e = tx.QueryRow(ctx, `INSERT INTO configs SELECT project_id,base+1,body->>'preset',(body->>'sla_minutes')::int,(body->>'notify_due')::boolean FROM drafts WHERE project_id=$1 AND id=$2 AND base=$3 AND base=(SELECT max(version) FROM configs WHERE project_id=$1) RETURNING version`, q.project, r.ID, i.Version).Scan(&v)
		out["version"] = v
	default:
		return nil, Missing
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, Conflict
	}
	if e != nil {
		return nil, e
	}
	return out, audit(ctx, q, r.Op, r.ID)
}
func (s *Service) Maintenance(ctx context.Context, p string) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, p); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `WITH expired AS (SELECT m.project_id,m.id FROM messages m JOIN tickets t ON (t.project_id,t.id)=(m.project_id,m.ticket) JOIN settings s ON s.project_id=t.project_id WHERE t.project_id=$1 AND t.closed_at<now()-make_interval(days=>s.message_days) AND m.body<>'[удалено]' LIMIT 100 FOR UPDATE OF m SKIP LOCKED) UPDATE messages m SET body='[удалено]' FROM expired e WHERE (m.project_id,m.id)=(e.project_id,e.id)`, p)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `WITH expired AS (
		SELECT a.project_id,a.id FROM attachments a LEFT JOIN settings s ON s.project_id=a.project_id
		WHERE a.project_id=$1 AND a.state<>'deleted'
		AND (a.created_at<now()-make_interval(days=>s.file_days)
			OR (a.state IN ('reserved','quarantine') AND a.created_at<now()-interval '7 days'))
		LIMIT 100 FOR UPDATE OF a SKIP LOCKED
	) UPDATE attachments a SET state='deleted',digest=NULL,clean_digest=NULL,source_ref=NULL,cleanup_pending=true
	FROM expired e WHERE (a.project_id,a.id)=(e.project_id,e.id)`, p)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return errors.Join(s.prepareExport(ctx, p), s.Provision(ctx, p, ""), s.fetchPhoto(ctx, p), s.PublishScanned(ctx, p),
		s.deliverEvent(ctx, p), s.cleanFiles(ctx, p))
}
func (s *Service) deliverEvent(ctx context.Context, p string) error {
	if s.Events == nil {
		return nil
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, p); e != nil {
		return e
	}
	var hook, event, kind, obj, destination string
	var enc []byte
	var attempt int
	e = tx.QueryRow(ctx, `SELECT h.id,j.event_id,j.kind,j.object_ref,h.destination,h.secret,j.attempt FROM hook_jobs j JOIN hooks h ON (h.project_id,h.id)=(j.project_id,j.hook) JOIN projects p ON p.id=j.project_id WHERE j.project_id=$1 AND NOT p.archived AND h.active AND j.state='queued' AND j.available<=now() ORDER BY j.available LIMIT 1 FOR UPDATE OF j SKIP LOCKED FOR SHARE OF p SKIP LOCKED`, p).Scan(&hook, &event, &kind, &obj, &destination, &enc, &attempt)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	secret, e := security.Open(s.Key, p+"/"+hook+"/hook", enc)
	if e != nil {
		return e
	}
	payload, e := json.Marshal(M{"event_id": event, "type": kind, "schema_version": 1, "resource_ref": obj})
	if e != nil {
		return e
	}
	state := "delivered"
	if e = s.Events.Deliver(ctx, destination, event, secret, payload); e != nil {
		state = "queued"
		if attempt >= 4 {
			state = "failed"
		}
	}
	_, e = tx.Exec(ctx, "UPDATE hook_jobs SET state=$4,attempt=attempt+1,available=now()+make_interval(secs=>$5) WHERE project_id=$1 AND hook=$2 AND event_id=$3", p, hook, event, state, 30*(1<<min(attempt, 5)))
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
