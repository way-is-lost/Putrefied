package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// InsertAuditLog appends an immutable record to audit_logs.
// By design, internal/storage exposes only InsertAuditLog and ListAuditLogs on audit_logs.
func (s *Store) InsertAuditLog(ctx context.Context, entry AuditLog) error {
	metadata := entry.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	metaJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal audit metadata: %w", err)
	}

	const q = `
		INSERT INTO audit_logs (
			actor_user_id, actor_username, action, resource_type, resource_id, metadata, source_ip
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	if _, err := s.pool.Exec(
		ctx, q,
		entry.ActorUserID,
		entry.ActorUsername,
		entry.Action,
		entry.ResourceType,
		entry.ResourceID,
		metaJSON,
		entry.SourceIP,
	); err != nil {
		return fmt.Errorf("insert audit log %q: %w", entry.Action, err)
	}
	return nil
}

// ListAuditLogs returns filtered, paginated audit log entries ordered newest-first.
func (s *Store) ListAuditLogs(ctx context.Context, filter AuditFilter) ([]AuditLog, int, error) {
	var where []string
	var args []any
	argIdx := 1

	if filter.ActorUsername != "" {
		where = append(where, fmt.Sprintf("actor_username = $%d", argIdx))
		args = append(args, filter.ActorUsername)
		argIdx++
	}
	if filter.Action != "" {
		where = append(where, fmt.Sprintf("action = $%d", argIdx))
		args = append(args, filter.Action)
		argIdx++
	}
	if filter.ResourceType != "" {
		where = append(where, fmt.Sprintf("resource_type = $%d", argIdx))
		args = append(args, filter.ResourceType)
		argIdx++
	}
	if filter.ResourceID != "" {
		where = append(where, fmt.Sprintf("resource_id = $%d", argIdx))
		args = append(args, filter.ResourceID)
		argIdx++
	}
	if filter.From != nil {
		where = append(where, fmt.Sprintf("created_at >= $%d", argIdx))
		args = append(args, *filter.From)
		argIdx++
	}
	if filter.To != nil {
		where = append(where, fmt.Sprintf("created_at <= $%d", argIdx))
		args = append(args, *filter.To)
		argIdx++
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	listArgs := append(args, limit, offset)
	listQ := fmt.Sprintf(`
		SELECT id, actor_user_id, actor_username, action, resource_type, resource_id, metadata, source_ip, created_at
		FROM audit_logs
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d OFFSET $%d`, whereSQL, argIdx, argIdx+1)

	rows, err := s.pool.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	var logs []AuditLog
	for rows.Next() {
		var entry AuditLog
		var metaRaw []byte
		if err := rows.Scan(
			&entry.ID,
			&entry.ActorUserID,
			&entry.ActorUsername,
			&entry.Action,
			&entry.ResourceType,
			&entry.ResourceID,
			&metaRaw,
			&entry.SourceIP,
			&entry.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}
		if len(metaRaw) > 0 {
			if err := json.Unmarshal(metaRaw, &entry.Metadata); err != nil {
				return nil, 0, fmt.Errorf("unmarshal audit log metadata: %w", err)
			}
		}
		if entry.Metadata == nil {
			entry.Metadata = map[string]any{}
		}
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit logs: %w", err)
	}
	return logs, total, nil
}
