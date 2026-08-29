package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresStore struct {
	db           *sql.DB
	queryTimeout time.Duration
}

func OpenPostgres(ctx context.Context, dsn string, maxOpen, maxIdle int, lifetime, queryTimeout time.Duration) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(lifetime)
	s := &PostgresStore{db: db, queryTimeout: queryTimeout}
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	if err = db.PingContext(qctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("event store unavailable")
	}
	return s, nil
}
func (s *PostgresStore) Close() { _ = s.db.Close() }
func (s *PostgresStore) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		return fmt.Errorf("event store unavailable")
	}
	return nil
}
func (s *PostgresStore) Append(ctx context.Context, e Event) (Event, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	if err := e.Normalize(time.Now()); err != nil {
		return Event{}, err
	}
	return appendQuery(ctx, s.db, e)
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func appendQuery(ctx context.Context, q queryer, e Event) (Event, error) {
	details, err := json.Marshal(e.Details)
	if err != nil {
		return Event{}, err
	}
	row := q.QueryRowContext(ctx, `INSERT INTO platform_events(event_id,dedupe_key,schema_version,category,event_type,occurred_at,recorded_at,source,outcome,tenant_name,tenant_uid,team,environment,actor_kind,actor_id,request_id,operation_id,gitops_change_reference,details) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) ON CONFLICT(dedupe_key) DO NOTHING RETURNING sequence,event_id,schema_version,category,event_type,occurred_at,recorded_at,source,outcome,tenant_name,tenant_uid,team,environment,actor_kind,actor_id,request_id,operation_id,gitops_change_reference,details`, e.ID, e.DedupeKey, e.SchemaVersion, e.Category, e.Type, e.OccurredAt, e.RecordedAt, e.Source, e.Outcome, e.Subject.TenantName, e.Subject.TenantUID, e.Subject.Team, e.Subject.Environment, e.Actor.Kind, e.Actor.ID, e.RequestID, e.OperationID, e.GitOpsChangeReference, details)
	result, err := scanEvent(row)
	if err == nil {
		return result, nil
	}
	return scanEvent(q.QueryRowContext(ctx, `SELECT sequence,event_id,schema_version,category,event_type,occurred_at,recorded_at,source,outcome,tenant_name,tenant_uid,team,environment,actor_kind,actor_id,request_id,operation_id,gitops_change_reference,details FROM platform_events WHERE dedupe_key=$1`, e.DedupeKey))
}

type scanner interface{ Scan(...any) error }

func scanEvent(row scanner) (Event, error) {
	var e Event
	var details []byte
	err := row.Scan(&e.Sequence, &e.ID, &e.SchemaVersion, &e.Category, &e.Type, &e.OccurredAt, &e.RecordedAt, &e.Source, &e.Outcome, &e.Subject.TenantName, &e.Subject.TenantUID, &e.Subject.Team, &e.Subject.Environment, &e.Actor.Kind, &e.Actor.ID, &e.RequestID, &e.OperationID, &e.GitOpsChangeReference, &details)
	if err != nil {
		return Event{}, fmt.Errorf("event store query failed")
	}
	if err = json.Unmarshal(details, &e.Details); err != nil {
		return Event{}, fmt.Errorf("event store returned invalid details")
	}
	return e, nil
}
func (s *PostgresStore) List(ctx context.Context, f Filter) (Page, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	limit := f.Limit
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	where := []string{"1=1"}
	args := []any{}
	add := func(clause string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(clause, len(args)))
	}
	if f.BeforeSequence > 0 {
		add("sequence < $%d", f.BeforeSequence)
	}
	if f.TenantName != "" {
		add("tenant_name = $%d", f.TenantName)
	}
	if f.Team != "" {
		add("team = $%d", f.Team)
	}
	if f.Environment != "" {
		add("environment = $%d", f.Environment)
	}
	if f.Category != "" {
		add("category = $%d", f.Category)
	}
	if f.Type != "" {
		add("event_type = $%d", f.Type)
	}
	if !f.From.IsZero() {
		add("occurred_at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		add("occurred_at <= $%d", f.To)
	}
	args = append(args, limit+1)
	query := `SELECT sequence,event_id,schema_version,category,event_type,occurred_at,recorded_at,source,outcome,tenant_name,tenant_uid,team,environment,actor_kind,actor_id,request_id,operation_id,gitops_change_reference,details FROM platform_events WHERE ` + strings.Join(where, " AND ") + fmt.Sprintf(" ORDER BY sequence DESC LIMIT $%d", len(args))
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return Page{}, fmt.Errorf("event store query failed")
	}
	defer rows.Close()
	page := Page{}
	for rows.Next() {
		e, scanErr := scanEvent(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		page.Items = append(page.Items, e)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextSequence = page.Items[limit-1].Sequence
	}
	return page, nil
}
func (s *PostgresStore) ListUnresolvedChanges(ctx context.Context, limit int) ([]Event, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT sequence,event_id,schema_version,category,event_type,occurred_at,recorded_at,source,outcome,tenant_name,tenant_uid,team,environment,actor_kind,actor_id,request_id,operation_id,gitops_change_reference,details FROM (SELECT DISTINCT ON (gitops_change_reference) * FROM platform_events WHERE category='gitops' AND gitops_change_reference<>'' ORDER BY gitops_change_reference,sequence DESC) latest WHERE event_type NOT IN ('gitops.change.merged','gitops.change.rejected','gitops.change.failed') ORDER BY sequence ASC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("event store query failed")
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e, scanErr := scanEvent(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, e)
	}
	return out, nil
}
func (s *PostgresStore) RecordObservation(ctx context.Context, o Observation) ([]Event, error) {
	ctx, cancel := context.WithTimeout(ctx, s.queryTimeout)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("event store transaction failed")
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT observation FROM tenant_event_checkpoints WHERE tenant_uid=$1 FOR UPDATE", o.Subject.TenantUID).Scan(&raw)
	exists := err == nil
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("event checkpoint query failed")
	}
	var old Observation
	if exists && json.Unmarshal(raw, &old) != nil {
		return nil, fmt.Errorf("event checkpoint invalid")
	}
	generated := observationEvents(old, exists, o)
	saved := make([]Event, 0, len(generated))
	for _, e := range generated {
		if err = e.Normalize(time.Now()); err != nil {
			return nil, err
		}
		v, appendErr := appendQuery(ctx, tx, e)
		if appendErr != nil {
			return nil, appendErr
		}
		saved = append(saved, v)
	}
	raw, _ = json.Marshal(o)
	_, err = tx.ExecContext(ctx, `INSERT INTO tenant_event_checkpoints(tenant_uid,tenant_name,observation) VALUES($1,$2,$3) ON CONFLICT(tenant_uid) DO UPDATE SET tenant_name=EXCLUDED.tenant_name,observation=EXCLUDED.observation,updated_at=now()`, o.Subject.TenantUID, o.Subject.TenantName, raw)
	if err != nil {
		return nil, fmt.Errorf("event checkpoint write failed")
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("event store transaction failed")
	}
	return saved, nil
}
func (s *PostgresStore) RecordDeletion(ctx context.Context, subject Subject, observedAt string) (Event, error) {
	e := Event{Category: Lifecycle, Type: TenantDeleted, Source: "tenant-observer", Outcome: "observed", Subject: subject, DedupeKey: "deleted:" + subject.TenantUID}
	if t, err := time.Parse(time.RFC3339Nano, observedAt); err == nil {
		e.OccurredAt = t
	}
	return s.Append(ctx, e)
}
