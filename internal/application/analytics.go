package application

import (
	"context"
	"time"
	_ "time/tzdata"
)

const dateLayout = "2006-01-02"

type reportSpan struct{ from, to time.Time }

func analytics(ctx context.Context, q scope, r Request) (M, error) {
	if len(r.Zone) > 64 || r.Zone == "" || r.Zone == "Local" || (r.Bucket != "day" && r.Bucket != "week" && r.Bucket != "month") {
		return nil, Bad
	}
	zone, err := time.LoadLocation(r.Zone)
	if err != nil {
		return nil, Bad
	}
	first, firstErr := time.Parse(dateLayout, r.From)
	last, lastErr := time.Parse(dateLayout, r.To)
	if firstErr != nil || lastErr != nil || !last.After(first) || last.After(first.AddDate(0, 0, 366)) {
		return nil, Bad
	}
	from, to := localBoundary(first, zone), localBoundary(last, zone)
	if from.Format(dateLayout) != r.From || to.Format(dateLayout) != r.To {
		return nil, Bad
	}
	days := int(last.Sub(first) / (24 * time.Hour))
	previous := reportSpan{localBoundary(first.AddDate(0, 0, -days), zone), from}

	if _, err = q.tx.Exec(ctx, "SELECT set_config('statement_timeout','4000',true)"); err != nil {
		return nil, err
	}
	var coverage time.Time
	err = q.tx.QueryRow(ctx, "SELECT started_at FROM analytics_coverage").Scan(&coverage)
	if err != nil {
		return nil, err
	}
	current, err := reportPeriod(ctx, q, reportSpan{from, to}, r.Bucket, coverage)
	if err != nil {
		return nil, err
	}
	before, err := reportPeriod(ctx, q, previous, r.Bucket, coverage)
	if err != nil {
		return nil, err
	}
	return M{"timezone": r.Zone, "bucket": r.Bucket, "history_from": coverage, "current": current, "previous": before}, nil
}

func calendarDate(at time.Time) time.Time {
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
}

func localBoundary(day time.Time, zone *time.Location) time.Time {
	local := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	if !calendarDate(local).Before(day) && calendarDate(local.Add(-time.Second)).Before(day) {
		return local
	}
	// A civil clock can skip midnight or an entire day when its offset changes.
	low, high := day.Add(-36*time.Hour).Unix(), day.Add(36*time.Hour).Unix()
	for high-low > 1 {
		mid := low + (high-low)/2
		if calendarDate(time.Unix(mid, 0).In(zone)).Before(day) {
			low = mid
		} else {
			high = mid
		}
	}
	return time.Unix(high, 0).In(zone)
}

func (span reportSpan) buckets(grain string) ([]time.Time, []time.Time, []string) {
	var starts, ends []time.Time
	var labels []string
	last, zone := calendarDate(span.to), span.from.Location()
	for day := calendarDate(span.from); day.Before(last); {
		next := day.AddDate(0, 0, 1)
		switch grain {
		case "week":
			next = day.AddDate(0, 0, 7-(int(day.Weekday())+6)%7)
		case "month":
			next = time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, day.Location())
		}
		if next.After(last) {
			next = last
		}
		start, end := localBoundary(day, zone), localBoundary(next, zone)
		if start.Before(end) {
			starts, ends = append(starts, start), append(ends, end)
			labels = append(labels, start.Format(dateLayout))
		}
		day = next
	}
	return starts, ends, labels
}

const analyticsVisible = "t.project_id=$1 AND ($2 OR t.assignee=$3 OR t.assignee IS NULL)"

func reportPeriod(ctx context.Context, q scope, span reportSpan, grain string, coverage time.Time) (M, error) {
	args := []any{q.project, q.role == "moderator", q.actor, span.from, span.to}
	var report M
	err := q.tx.QueryRow(ctx, `WITH available AS (
		SELECT id,created_at,closed_at,due_at,($2 OR assignee=$3) AS thread_scope
		FROM tickets t WHERE `+analyticsVisible+` AND created_at<$5
	), response AS (
		SELECT a.id,min(m.created_at) AS first_reply
		FROM available a JOIN messages m ON m.project_id=$1 AND m.ticket=a.id
		JOIN deliveries d ON (d.project_id,d.message_id)=(m.project_id,m.id)
		WHERE $6::boolean AND a.thread_scope AND a.created_at>=$4 AND m.kind='reply' AND m.created_at<$5
		AND d.state='delivered' GROUP BY a.id
	)
	SELECT jsonb_build_object(
		'received',count(*) FILTER(WHERE a.created_at>=$4),
		'resolved',count(*) FILTER(WHERE a.closed_at>=$4 AND a.closed_at<$5),
		'open_end',count(*) FILTER(WHERE a.closed_at IS NULL OR a.closed_at>=$5),
		'first_reply_samples',count(r.first_reply),
		'avg_first_reply_seconds',avg(extract(epoch FROM r.first_reply-a.created_at)),
		'avg_resolution_seconds',avg(extract(epoch FROM a.closed_at-a.created_at)) FILTER(WHERE a.closed_at>=$4 AND a.closed_at<$5),
		'sla_met',count(*) FILTER(WHERE a.closed_at>=$4 AND a.closed_at<$5 AND a.closed_at<=a.due_at)
	)
	FROM available a LEFT JOIN response r ON r.id=a.id`, append(args, q.can("messages.read"))...).Scan(&report)
	if err != nil {
		return nil, err
	}
	starts, ends, labels := span.buckets(grain)
	bucketArgs := append(args[:3:3], starts, ends, labels, span.from)
	trend, err := list(ctx, q.tx, `WITH baseline AS (
		SELECT count(*) AS open FROM tickets t WHERE `+analyticsVisible+`
		AND created_at<$7 AND (closed_at IS NULL OR closed_at>=$7)
	), deltas AS MATERIALIZED (
		SELECT b.start,b.label,
			(SELECT count(*) FROM tickets t WHERE `+analyticsVisible+` AND created_at>=b.start AND created_at<b.finish) AS received,
			(SELECT count(*) FROM tickets t WHERE `+analyticsVisible+` AND closed_at>=b.start AND closed_at<b.finish) AS resolved
		FROM unnest($4::timestamptz[],$5::timestamptz[],$6::text[]) b(start,finish,label)
	)
	SELECT jsonb_build_object('date',label,'received',received,'resolved',resolved,
		'open_end',baseline.open+sum(received-resolved) OVER (ORDER BY start))
	FROM deltas CROSS JOIN baseline ORDER BY start`, bucketArgs...)
	if err != nil {
		return nil, err
	}
	report["from"], report["to"] = span.from.Format(dateLayout), span.to.Format(dateLayout)
	report["buckets"], report["statuses"], report["workload"] = trend["items"], nil, nil
	if span.to.After(coverage) {
		var statuses, workload []M
		err = q.tx.QueryRow(ctx, `WITH snapshot AS (
			SELECT ev.state,ev.assignee FROM tickets t
			JOIN LATERAL (
				SELECT state,assignee FROM ticket_state_history
				WHERE project_id=t.project_id AND ticket=t.id AND at<$4
				ORDER BY at DESC,ordinal DESC LIMIT 1
			) ev ON true
			WHERE `+analyticsVisible+` AND t.created_at<$4
		)
		SELECT coalesce((SELECT jsonb_agg(jsonb_build_object('state',state,'count',n) ORDER BY state)
			FROM (SELECT state,count(*) AS n FROM snapshot GROUP BY state) grouped),'[]'),
		coalesce((SELECT jsonb_agg(jsonb_build_object('assignee_ref',assignee,'open',n) ORDER BY n DESC,assignee)
			FROM (SELECT assignee,count(*) AS n FROM snapshot WHERE state<>'closed' AND assignee IS NOT NULL AND ($2 OR assignee=$3)
			GROUP BY assignee ORDER BY n DESC,assignee LIMIT 100) grouped),'[]')`,
			q.project, q.role == "moderator", q.actor, span.to).Scan(&statuses, &workload)
		report["statuses"], report["workload"] = statuses, workload
	}
	return report, err
}
