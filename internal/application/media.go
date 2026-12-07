package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"

	"github.com/jackc/pgx/v5"

	"supportplatform/internal/security"
)

type MediaChannel interface {
	FetchPhoto(context.Context, string, string) ([]byte, error)
	SendPhoto(context.Context, string, string, string, []byte) (string, error)
}

func (s *Service) fetchPhoto(ctx context.Context, project string) error {
	adapter, ok := s.Telegram.(MediaChannel)
	if !ok || s.Blobs == nil {
		return nil
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = Scope(ctx, tx, project); e != nil {
		return e
	}
	var ref, channel string
	var token, source []byte
	e = tx.QueryRow(ctx, `SELECT a.id,c.id,c.token,a.source_ref FROM attachments a JOIN tickets t ON (t.project_id,t.id)=(a.project_id,a.ticket) JOIN customers u ON (u.project_id,u.id)=(t.project_id,t.customer) JOIN channels c ON (c.project_id,c.id)=(u.project_id,u.channel) JOIN projects p ON p.id=a.project_id WHERE a.project_id=$1 AND c.active AND NOT p.archived AND a.state='reserved' AND a.source_ref IS NOT NULL AND a.fetch_after<=now() ORDER BY a.fetch_after LIMIT 1 FOR UPDATE OF a SKIP LOCKED`, project).Scan(&ref, &channel, &token, &source)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	aad := project + "/" + channel
	bot, e := security.Open(s.Key, aad, token)
	if e != nil {
		return e
	}
	file, e := security.Open(s.Key, aad+"/photo", source)
	if e != nil {
		return e
	}
	data, e := adapter.FetchPhoto(ctx, bot, file)
	if e != nil {
		_, e = tx.Exec(ctx, "UPDATE attachments SET fetch_attempt=fetch_attempt+1,fetch_after=now()+interval '1 minute',state=CASE WHEN fetch_attempt>=4 OR $3 THEN 'rejected' ELSE state END WHERE project_id=$1 AND id=$2", project, ref, errors.Is(e, Bad))
	} else {
		if e = s.Blobs.Put(ctx, fileKey(project, ref, "raw"), data); e != nil {
			return e
		}
		sum := sha256.Sum256(data)
		_, e = tx.Exec(ctx, "UPDATE attachments SET state='quarantine',source_ref=NULL,digest=$3 WHERE project_id=$1 AND id=$2", project, ref, sum[:])
	}
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func checkedObject(ctx context.Context, store BlobStore, key string, expected []byte) ([]byte, error) {
	if store == nil {
		return nil, errors.New("storage unavailable")
	}
	data, e := store.Get(ctx, key)
	if e != nil {
		return nil, e
	}
	digest := sha256.Sum256(data)
	if !bytes.Equal(digest[:], expected) {
		return nil, errors.New("stored object integrity failure")
	}
	return data, nil
}
