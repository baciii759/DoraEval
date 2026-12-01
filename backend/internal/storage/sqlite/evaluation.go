package sqlite

import (
	"context"
	"fmt"
)

// Additive migration: legacy rows retain their stored scores and reports.
func (s *Store) migrateEvaluationColumns() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range [][3]string{{"scores", "outcome", "''"}, {"scores", "evaluator_version", "''"}, {"dataset_items", "case_json", "'{}'"}, {"experiments", "snapshot_hash", "''"}, {"experiments", "snapshot_json", "'null'"}, {"experiment_runs", "arm", "''"}, {"experiment_runs", "evidence_json", "'null'"}} {
		var exists bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name=?)", c[0], c[1]).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err = tx.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT NOT NULL DEFAULT %s", c[0], c[1], c[2])); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (s *Store) ClaimExperiment(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE experiments SET status='RUNNING' WHERE id=? AND status='PENDING'", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
