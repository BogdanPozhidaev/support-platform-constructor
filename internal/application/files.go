package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"image/jpeg"
	"net/http"
	"path"
	"strings"

	"github.com/jackc/pgx/v5"
)

const MaxFile = 4 << 20

type BlobStore interface {
	Put(context.Context, string, []byte) error
	Get(context.Context, string) ([]byte, error)
	Delete(context.Context, string) error
}
type Antivirus interface {
	Check(context.Context, []byte) error
}

func fileKey(project, ref, variant string) string { return project + "/" + ref + "/" + variant }
func (s *Service) file(ctx context.Context, q scope, r Request) (M, error) {
	if s.Blobs == nil {
		return nil, &Fault{503, "storage_unavailable"}
	}
	ticket := r.Input.Ticket
	var state string
	var cleanDigest []byte
	if r.Op != "reserveFile" {
		e := q.tx.QueryRow(ctx, "SELECT ticket,state,clean_digest FROM attachments WHERE project_id=$1 AND id=$2 FOR UPDATE", q.project, r.ID).Scan(&ticket, &state, &cleanDigest)
		if e != nil {
			return nil, e
		}
	}
	t, e := loadTicket(ctx, q, ticket)
	if e != nil {
		return nil, e
	}
	if q.role != "moderator" && t.Assignee != q.actor {
		return nil, Denied
	}
	key := func(v string) string { return fileKey(q.project, r.ID, v) }
	switch r.Op {
	case "reserveFile":
		if t.State == "closed" {
			return nil, Conflict
		}
		var id string
		e = q.tx.QueryRow(ctx, "INSERT INTO attachments(project_id,ticket,state) VALUES($1,$2,'reserved') RETURNING id", q.project, ticket).Scan(&id)
		return M{"attachment_ref": id, "state": "reserved"}, e
	case "fileStatus":
		return M{"state": state}, nil
	case "uploadFile":
		if state != "reserved" || t.State == "closed" {
			return nil, Conflict
		}
		if len(r.Data) == 0 || len(r.Data) > MaxFile || http.DetectContentType(r.Data) != "image/jpeg" || r.Mime != "image/jpeg" || (r.Extension != ".jpg" && r.Extension != ".jpeg") {
			return nil, Bad
		}
		if e = s.Blobs.Put(ctx, key("raw"), r.Data); e != nil {
			return nil, e
		}
		digest := sha256.Sum256(r.Data)
		_, e = q.tx.Exec(ctx, "UPDATE attachments SET state='quarantine',digest=$3 WHERE project_id=$1 AND id=$2", q.project, r.ID, digest[:])
		return M{"state": "quarantine"}, e
	case "downloadFile":
		if state != "ready" {
			return nil, Missing
		}
		data, e := checkedObject(ctx, s.Blobs, key("clean"), cleanDigest)
		if e != nil {
			return nil, e
		}
		if e = audit(ctx, q, "attachment.read", r.ID); e != nil {
			return nil, e
		}
		return M{"bytes": data}, nil
	case "deleteFile":
		_, e = q.tx.Exec(ctx, "UPDATE attachments SET state='deleted',digest=NULL,clean_digest=NULL,source_ref=NULL,cleanup_pending=true WHERE project_id=$1 AND id=$2", q.project, r.ID)
		return M{"state": "deleted"}, e
	}
	return nil, Missing
}
func Extension(name string) string { return strings.ToLower(path.Ext(name)) }
func (s *Service) Scan(ctx context.Context, project string, av Antivirus) error {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, project); e != nil {
		return e
	}
	var ref string
	var expected []byte
	e = tx.QueryRow(ctx, "SELECT id,digest FROM attachments WHERE project_id=$1 AND state='quarantine' AND NOT scan_checked ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1", project).Scan(&ref, &expected)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	key := func(v string) string { return fileKey(project, ref, v) }
	data, e := s.Blobs.Get(ctx, key("raw"))
	if e != nil {
		return e
	}
	digest := sha256.Sum256(data)
	valid := bytes.Equal(expected, digest[:])
	if valid {
		if e = av.Check(ctx, data); e != nil {
			if !errors.Is(e, ErrInfected) {
				return e
			}
			valid = false
		}
	}
	var cleanDigest []byte
	if valid {
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
		if e == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= 8_000_000 {
			img, e := jpeg.Decode(bytes.NewReader(data))
			if e == nil {
				var clean bytes.Buffer
				if e = jpeg.Encode(&clean, img, nil); e != nil {
					return e
				}
				if clean.Len() <= MaxFile {
					if e = s.Blobs.Put(ctx, key("clean"), clean.Bytes()); e != nil {
						return e
					}
					sum := sha256.Sum256(clean.Bytes())
					cleanDigest = sum[:]
				}
			}
		}
	}
	if _, e = tx.Exec(ctx, "UPDATE attachments SET scan_checked=true,scan_digest=$3 WHERE project_id=$1 AND id=$2", project, ref, cleanDigest); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// PublishScanned records the terminal attachment decision after the scanner's
// verdict and the integrity of the derivative have both been checked.
func (s *Service) PublishScanned(ctx context.Context, project string) error {
	if s.Blobs == nil {
		return nil
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := Scope(ctx, tx, project); err != nil {
			return err
		}
		var ref string
		var digest []byte
		err := tx.QueryRow(ctx, `SELECT id,scan_digest FROM attachments WHERE project_id=$1
			AND state='quarantine' AND scan_checked ORDER BY created_at,id FOR UPDATE SKIP LOCKED LIMIT 1`, project).Scan(&ref, &digest)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		state := "rejected"
		if digest != nil {
			if _, err = checkedObject(ctx, s.Blobs, fileKey(project, ref, "clean"), digest); err != nil {
				return err
			}
			state = "ready"
		}
		if _, err = tx.Exec(ctx, "UPDATE attachments SET state=$3,clean_digest=$4,cleanup_pending=true WHERE project_id=$1 AND id=$2", project, ref, state, digest); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO audit(project_id,action,object_ref) VALUES($1,$2,$3)", project, "attachment."+state, ref)
		return err
	})
}

var ErrInfected = errors.New("malware detected")

func (s *Service) cleanFiles(ctx context.Context, project string) error {
	if s.Blobs == nil {
		return nil
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := Scope(ctx, tx, project); err != nil {
			return err
		}
		var ref, state string
		err := tx.QueryRow(ctx, `SELECT id,state FROM attachments WHERE project_id=$1
			AND cleanup_pending ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED`, project).Scan(&ref, &state)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = s.Blobs.Delete(ctx, fileKey(project, ref, "raw")); err != nil {
			return err
		}
		if state != "ready" {
			if err = s.Blobs.Delete(ctx, fileKey(project, ref, "clean")); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE attachments SET cleanup_pending=false WHERE project_id=$1 AND id=$2", project, ref)
		return err
	})
}
