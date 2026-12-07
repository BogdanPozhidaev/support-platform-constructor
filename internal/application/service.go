package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"supportplatform/internal/security"
	"supportplatform/migrations"
)

type M = map[string]any
type Input struct {
	Trigger     string              `json:"trigger"`
	Enabled     bool                `json:"enabled"`
	Permissions []string            `json:"permissions"`
	Destination string              `json:"destination"`
	Assignment  string              `json:"assignment"`
	FileDays    int                 `json:"file_days"`
	MessageDays int                 `json:"message_days"`
	Edges       map[string][]string `json:"edges"`
	Attachment  string              `json:"attachment_ref"`
	Ticket      string              `json:"ticket_ref"`
	Email       string              `json:"email"`
	Password    string              `json:"password"`
	NewPassword string              `json:"new_password"`
	Proof       string              `json:"proof"`
	Code        string              `json:"code"`
	Name        string              `json:"name"`
	Role        string              `json:"role"`
	Member      string              `json:"membership"`
	Version     int64               `json:"expected_version"`
	Preset      string              `json:"preset"`
	Minutes     int                 `json:"sla_minutes"`
	Notify      bool                `json:"notify_due"`
	Text        string              `json:"text"`
	Subject     *string             `json:"subject,omitempty"`
	Priority    *string             `json:"priority,omitempty"`
	State       string              `json:"state"`
	Kind        string              `json:"kind"`
	Token       string              `json:"token"`
}
type Request struct {
	Data                                                        []byte
	Mime, Extension                                             string
	Op, Project, ID, Bearer, Key, Source, Cursor, Filter, Query string
	Priority, Assignee, Sort                                    string
	From, To, Zone, Bucket                                      string
	Input                                                       Input
}
type Fault struct {
	Status int
	Code   string
}

func (f *Fault) Error() string { return f.Code }

var Denied = &Fault{403, "forbidden"}
var Unauthorized = &Fault{401, "invalid_credentials"}
var Bad = &Fault{400, "invalid_input"}
var Conflict = &Fault{409, "conflict"}
var Missing = &Fault{404, "not_found"}

type Mailer interface {
	Send(context.Context, string, string, string) error
}
type Service struct {
	DB       *pgxpool.Pool
	Key      []byte
	Events   EventSender
	Mail     Mailer
	Telegram TelegramClient
	Blobs    BlobStore
}
type scope struct {
	tx                          pgx.Tx
	actor, role, project, owner string
	fresh                       time.Time
	version                     int64
	capabilities                []string
}

func (q scope) can(capability string) bool {
	return slices.Contains(q.capabilities, capability)
}

func (s *Service) Limit(ctx context.Context, bucket string, max int) error {
	var n int
	e := s.DB.QueryRow(ctx, `INSERT INTO limits(bucket,n,until_at) VALUES($1,1,now()+interval '1 minute') ON CONFLICT(bucket) DO UPDATE SET n=CASE WHEN limits.until_at<=now() THEN 1 ELSE least(limits.n+1,1000000) END,until_at=CASE WHEN limits.until_at<=now() THEN excluded.until_at ELSE limits.until_at END RETURNING n`, security.Lookup(s.Key, bucket)).Scan(&n)
	if e != nil {
		return e
	}
	if n > max {
		return &Fault{429, "rate_limited"}
	}
	return nil
}
func Scope(ctx context.Context, tx pgx.Tx, project string) error {
	_, e := tx.Exec(ctx, "SELECT set_config('app.project',$1,true)", project)
	return e
}
func audit(ctx context.Context, q scope, action, id string) error {
	_, e := q.tx.Exec(ctx, `WITH logged AS (INSERT INTO audit(project_id,actor,action,object_ref) VALUES($1,nullif($2,'')::uuid,$3,nullif($4,'')::uuid) RETURNING id,project_id,action,object_ref) INSERT INTO hook_jobs(project_id,hook,event_id,kind,object_ref) SELECT h.project_id,h.id,l.id,l.action,l.object_ref FROM logged l JOIN hooks h ON h.project_id=l.project_id AND h.active WHERE l.action IN ('ticket.created','ticket.transition','ticket.claimed')`, q.project, q.actor, action, id)
	if e != nil {
		return e
	}
	return applyAutomations(ctx, q, action, id)
}
func norm(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return Missing
	}
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.Code {
		case "23505", "23503", "40001", "40P01":
			return Conflict
		case "22P02", "23514", "22003":
			return Bad
		}
	}
	return e
}
func (s *Service) Run(ctx context.Context, r Request) (M, error) {
	switch r.Op {
	case "register", "login", "resetStart":
		if e := s.Limit(ctx, "account:"+strings.ToLower(strings.TrimSpace(r.Input.Email)), 8); e != nil {
			return nil, e
		}
	case "verify":
		if e := s.Limit(ctx, "verification:"+r.Input.Proof, 8); e != nil {
			return nil, e
		}
	case "totp", "recover", "enroll", "password", "resetFinish":
		if e := s.Limit(ctx, "challenge:"+r.Bearer, 12); e != nil {
			return nil, e
		}
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	q := scope{tx: tx, project: r.Project}
	var out M
	var after func() error
	switch r.Op {
	case "register", "verify", "login", "enroll", "totp", "recover", "logout", "password", "refresh", "activation", "resetStart", "resetFinish", "sessionList", "sessionRevoke":
		out, after, e = s.auth(ctx, q, r)
	default:
		e = tx.QueryRow(ctx, `SELECT a.id,s.fresh FROM sessions s JOIN accounts a ON a.id=s.account WHERE s.digest=$1 AND (s.scope='active' OR ($2 AND s.scope IN ('enroll','login'))) AND a.enabled AND a.verified AND s.expires>now() AND s.seen>now()-interval '30 min' FOR UPDATE OF s FOR SHARE OF a`, security.Digest(r.Bearer), r.Op == "redeem").Scan(&q.actor, &q.fresh)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, Unauthorized
		}
		if e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, "UPDATE sessions SET seen=now() WHERE digest=$1", security.Digest(r.Bearer)); e != nil {
			return nil, e
		}
		if r.Project == "" {
			out, e = s.global(ctx, q, r)
		} else {
			if e = Scope(ctx, tx, r.Project); e != nil {
				return nil, e
			}
			var lockID string
			if e = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 AND NOT archived FOR UPDATE", r.Project).Scan(&lockID); e != nil {
				return nil, norm(e)
			}
			if r.Op == "redeem" {
				out, e = s.redeem(ctx, q, r)
			} else {
				e = tx.QueryRow(ctx, `SELECT p.owner,p.version,CASE WHEN p.owner=m.account THEN 'owner' ELSE m.role END FROM projects p JOIN memberships m ON m.project_id=p.id WHERE p.id=$1 AND m.account=$2 AND m.active AND NOT p.archived FOR UPDATE OF p`, q.project, q.actor).Scan(&q.owner, &q.version, &q.role)
				if e != nil {
					return nil, norm(e)
				}
				if cap := required(r.Op); cap != "" {
					caps, err := permissions(ctx, q)
					if err != nil {
						return nil, err
					}
					q.capabilities = caps
					if !q.can(cap) {
						return nil, Denied
					}
				}
				out, after, e = s.project(ctx, q, r)
			}
		}
	}
	if e != nil {
		if errors.Is(e, Unauthorized) {
			tx.Rollback(ctx)
			auditErr := s.authFailure(ctx, r)
			if auditErr != nil {
				return nil, auditErr
			}
		}
		return nil, norm(e)
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, norm(e)
	}
	if after != nil {
		if e = after(); e != nil {
			var f *Fault
			if errors.As(e, &f) {
				return nil, f
			}
			return nil, &Fault{503, "external_unavailable"}
		}
	}
	return out, nil
}
func list(ctx context.Context, tx pgx.Tx, sql string, args ...any) (M, error) {
	rows, e := tx.Query(ctx, sql, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []M{}
	for rows.Next() {
		var obj M
		if e = rows.Scan(&obj); e != nil {
			return nil, e
		}
		items = append(items, obj)
	}
	return M{"items": items}, rows.Err()
}
func ticketPage(out M) M {
	items := out["items"].([]M)
	out["next_cursor"] = nil
	if len(items) > 50 {
		out["items"] = items[:50]
		out["next_cursor"] = items[49]["id"]
	}
	return out
}
func once(ctx context.Context, q scope, r Request, fn func() (M, error)) (M, error) {
	if len(r.Key) < 8 || len(r.Key) > 128 {
		return nil, Bad
	}
	body, _ := json.Marshal(r.Input)
	h := security.Digest(r.ID + string(body))
	var same bool
	var out M
	e := q.tx.QueryRow(ctx, "SELECT hash=$5,result FROM receipts WHERE project_id=$1 AND account=$2 AND operation=$3 AND key=$4", q.project, q.actor, r.Op, r.Key, h).Scan(&same, &out)
	if e == nil {
		if !same {
			return nil, Conflict
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	out, e = fn()
	if e != nil {
		return nil, e
	}
	_, e = q.tx.Exec(ctx, "INSERT INTO receipts VALUES($1,$2,$3,$4,$5,$6)", q.project, q.actor, r.Op, r.Key, h, out)
	return out, e
}
func id(ctx context.Context, tx pgx.Tx) (string, error) {
	var v string
	e := tx.QueryRow(ctx, "SELECT gen_random_uuid()").Scan(&v)
	return v, e
}
func MustRuntime(ctx context.Context, db *pgxpool.Pool, mode string) error {
	if mode != "api" && mode != "worker" && mode != "scanner" {
		return fmt.Errorf("unknown runtime mode")
	}
	var ok bool
	e := db.QueryRow(ctx, `SELECT p.rolcanlogin AND NOT p.rolsuper AND NOT p.rolbypassrls AND NOT p.rolcreatedb AND NOT p.rolcreaterole AND NOT p.rolreplication
		AND pg_has_role(current_user,$1,'USAGE') AND NOT has_schema_privilege(current_user,'support','CREATE')
		AND NOT has_database_privilege(current_user,current_database(),'CREATE')
		AND NOT EXISTS (SELECT 1 FROM pg_roles r WHERE r.rolname IN ('support_api','support_worker','support_scanner')
			AND r.rolname<>$1 AND pg_has_role(current_user,r.oid,'MEMBER'))
		AND NOT EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
			WHERE n.nspname='support' AND pg_has_role(current_user,c.relowner,'MEMBER'))
		AND NOT EXISTS (SELECT 1 FROM pg_roles r WHERE (r.rolsuper OR r.rolbypassrls OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR left(r.rolname,3)='pg_')
			AND pg_has_role(current_user,r.oid,'MEMBER'))
		FROM pg_roles p WHERE p.rolname=current_user`, "support_"+mode).Scan(&ok)
	if e != nil || !ok {
		return fmt.Errorf("runtime database role invalid")
	}
	var version int
	if err := db.QueryRow(ctx, "SELECT max(version) FROM support.schema_version").Scan(&version); err != nil || version != migrations.CurrentVersion {
		return fmt.Errorf("database schema version does not match the backend")
	}
	return nil
}
