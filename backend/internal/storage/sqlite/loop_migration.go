package sqlite

import (
	"database/sql"
	"time"

	"agenteval-platform/internal/domain"
	"agenteval-platform/internal/ingestion"
)

// The trace list, filters and analytics use the stored flag. Recheck legacy
// positives once, in the same transaction as the migration version.
func (s *Store) migrateLoopFlags() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= 1 {
		return nil
	}

	traceIDs, err := obsoleteLoopFlags(tx)
	if err != nil {
		return err
	}
	for _, id := range traceIDs {
		if _, err := tx.Exec("UPDATE traces SET has_loop = 0 WHERE id = ?", id); err != nil {
			return err
		}
		// Only retire untouched reports that cited the old detector's exact
		// alert for an observed tool. Keep the report itself as history.
		if _, err := tx.Exec(`
UPDATE trace_diagnoses AS d SET status = 'IGNORED', updated_at = ?2
WHERE d.trace_id = ?1 AND d.category = 'LOOP_STUCK' AND d.status = 'OPEN'
  AND d.note = '' AND d.updated_at = d.created_at
  AND (d.analysis_source = 'RULE_ENGINE' OR (
    d.analysis_source = 'LLM_ASSISTED'
    AND EXISTS (SELECT 1 FROM traces WHERE id = ?1 AND status = 'OK')
    AND NOT EXISTS (SELECT 1 FROM observations WHERE trace_id = ?1 AND status = 'ERROR')
  ))
  AND EXISTS (
    SELECT 1 FROM observations o WHERE o.trace_id = d.trace_id AND o.type = 'TOOL'
    AND (instr(d.log_digest, char(10) || 'Loop Alert: Tool ''' || o.name || ''' called 3 times with identical arguments' || char(10)) > 0
      OR instr(d.log_digest, char(10) || 'Loop Alert: Consecutive loop on tool ''' || o.name || ''' (3 times)' || char(10)) > 0)
  )`, id, time.Now().UTC()); err != nil {
			return err
		}
	}

	if _, err := tx.Exec("PRAGMA user_version = 1"); err != nil {
		return err
	}
	return tx.Commit()
}

func obsoleteLoopFlags(tx *sql.Tx) ([]string, error) {
	// Stream only the fields used by DetectLoop, and only for traces whose
	// spans were completely persisted. A trace's call logs can be very large.
	rows, err := tx.Query(`
SELECT o.trace_id, o.name, COALESCE(o.input, '')
FROM observations o WHERE o.type = 'TOOL' AND o.trace_id IN (
    SELECT t.id FROM traces t WHERE t.has_loop = 1
    AND t.span_count = (SELECT COUNT(*) FROM observations spans WHERE spans.trace_id = t.id)
)
ORDER BY o.trace_id, o.start_time`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var obsolete []string
	var traceID string
	var calls []domain.Observation
	checkTrace := func() {
		if len(calls) == 0 {
			return
		}
		if hasLoop, _ := ingestion.DetectLoop(calls); !hasLoop {
			obsolete = append(obsolete, traceID)
		}
	}
	for rows.Next() {
		var id string
		call := domain.Observation{Type: "TOOL"}
		if err := rows.Scan(&id, &call.Name, &call.Input); err != nil {
			return nil, err
		}
		if id != traceID {
			checkTrace()
			traceID, calls = id, nil
		}
		calls = append(calls, call)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	checkTrace()
	return obsolete, nil
}
