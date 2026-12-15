package database

import (
	"context"
	"fmt"
	"time"
)

// CompleteTask checks the current occurrence and updates it within one transaction.
// A nil task indicates that the task was deleted or was already absent.
func (d *Database) CompleteTask(ctx context.Context, listID, taskID string, expectedDueDate *string, nextDueDate func(rule, dueDate string) (string, error)) (task *TaskRow, subtasks []TaskRow, changed bool, err error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, false, err
	}
	defer tx.Rollback()

	current, subtasks, err := queryMainTask(ctx, tx, taskID)
	if err == ErrNotFound || (err == nil && *current.TaskListId != listID) {
		if expectedDueDate != nil {
			return nil, nil, false, nil
		}
		return nil, nil, false, ErrNotFound
	}
	if err != nil {
		return nil, nil, false, err
	}
	if current.IsDone || (expectedDueDate != nil && (current.DueDate == nil || *current.DueDate != *expectedDueDate)) {
		return &current, subtasks, false, nil
	}

	var autoDelete bool
	if err := tx.QueryRowContext(ctx, "SELECT is_auto_delete != 0 FROM task_lists WHERE id = ?", listID).Scan(&autoDelete); err != nil {
		return nil, nil, false, err
	}

	recurring := current.Recurrence != nil && *current.Recurrence != ""
	if autoDelete && !recurring {
		if _, err := tx.ExecContext(ctx, "DELETE FROM tasks WHERE id = ?", taskID); err != nil {
			return nil, nil, false, err
		}
	} else {
		current.IsDone = !recurring
		if recurring {
			var dueDate string
			if current.DueDate != nil {
				dueDate = *current.DueDate
			}
			next, err := nextDueDate(*current.Recurrence, dueDate)
			if err != nil {
				return nil, nil, false, fmt.Errorf("advance recurrence: %w", err)
			}
			current.DueDate = &next
		}
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET is_done = ?, due_date = ? WHERE id = ?",
			boolToInt(current.IsDone), current.DueDate, taskID); err != nil {
			return nil, nil, false, err
		}
		if autoDelete {
			if _, err := tx.ExecContext(ctx, "DELETE FROM tasks WHERE parent_task_id = ? AND is_done != 0", taskID); err != nil {
				return nil, nil, false, err
			}
		}
		current, subtasks, err = queryMainTask(ctx, tx, taskID)
		if err != nil {
			return nil, nil, false, err
		}
		task = &current
	}

	if _, err := tx.ExecContext(ctx, "UPDATE task_lists SET updated_at = ? WHERE id = ?", time.Now().UnixMilli(), listID); err != nil {
		return nil, nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, false, err
	}
	if task == nil {
		subtasks = nil
	}
	return task, subtasks, true, nil
}
