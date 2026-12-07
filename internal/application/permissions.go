package application

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
)

var basePermissions = []string{"tickets.read", "tickets.create", "tickets.claim", "tickets.transition", "messages.read", "messages.send", "files.read", "files.write", "exports.create"}

func baseline(role string) []string {
	caps := slices.Clone(basePermissions)
	if role == "moderator" || role == "owner" {
		caps = append(caps, "assignment.manage")
	}
	return caps
}
func required(op string) string {
	switch op {
	case "tickets", "ticket", "history", "customer", "notifications", "analytics":
		return "tickets.read"
	case "createTicket":
		return "tickets.create"
	case "claim":
		return "tickets.claim"
	case "transition", "editTicket":
		return "tickets.transition"
	case "messages":
		return "messages.read"
	case "send":
		return "messages.send"
	case "fileStatus", "downloadFile":
		return "files.read"
	case "uploadFile", "deleteFile", "reserveFile":
		return "files.write"
	case "exportStart", "exportResult":
		return "exports.create"
	case "assign":
		return "assignment.manage"
	}
	return ""
}
func permissions(ctx context.Context, q scope) ([]string, error) {
	if q.role == "owner" {
		return baseline(q.role), nil
	}
	var caps []string
	e := q.tx.QueryRow(ctx, "SELECT allowed FROM role_permissions WHERE project_id=$1 AND role=$2", q.project, q.role).Scan(&caps)
	if errors.Is(e, pgx.ErrNoRows) {
		return baseline(q.role), nil
	}
	return caps, e
}
func publishPermissions(ctx context.Context, q scope, r Request) (M, error) {
	if q.role != "owner" {
		return nil, Denied
	}
	role := r.Input.Role
	if role != "moderator" && role != "operator" {
		return nil, Bad
	}
	allowed := r.Input.Permissions
	if allowed == nil {
		return nil, Bad
	}
	seen := map[string]bool{}
	for _, p := range allowed {
		if !slices.Contains(baseline(role), p) || seen[p] {
			return nil, Bad
		}
		seen[p] = true
	}
	var v int64
	e := q.tx.QueryRow(ctx, `INSERT INTO role_permissions(project_id,role,allowed,version) SELECT $1,$2,$3,coalesce(max(version),0)+1 FROM role_permissions WHERE project_id=$1 AND role=$2 HAVING coalesce(max(version),0)=$4 ON CONFLICT(project_id,role) DO UPDATE SET allowed=excluded.allowed,version=excluded.version RETURNING version`, q.project, role, allowed, r.Input.Version).Scan(&v)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, Conflict
	}
	if e != nil {
		return nil, e
	}
	return M{"role": role, "version": v, "permissions": allowed}, audit(ctx, q, "role.permissions_changed", "")
}
