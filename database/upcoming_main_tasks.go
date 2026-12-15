package database

import (
	"context"
	"fmt"
)

// UpcomingMainTaskRow contains the display fields for a main task with a due date.
type UpcomingMainTaskRow struct {
	TaskId        string
	TaskListId    string
	TaskListTitle string
	ParentDir     string
	Title         string
	DueDate       string
	IsRecurring   bool
}

// ListUpcomingMainTasks returns uncompleted main tasks across all folders with
// a due date on or after fromDate. The caller must supply a valid YYYY-MM-DD UTC
// date. Dates in this format sort chronologically without timezone conversion.
func (d *Database) ListUpcomingMainTasks(ctx context.Context, fromDate string) ([]UpcomingMainTaskRow, error) {
	sqlRows, err := d.db.QueryContext(ctx, `
		SELECT t.id, t.task_list_id, tl.title, tl.parent_dir,
		       t.description, t.due_date, COALESCE(t.recurrence, '') <> ''
		FROM tasks AS t
		JOIN task_lists AS tl ON tl.id = t.task_list_id
		WHERE t.is_done = 0
		  AND t.due_date >= ?
		ORDER BY t.due_date, t.id`, fromDate)
	if err != nil {
		return nil, fmt.Errorf("query upcoming main tasks: %w", err)
	}
	defer sqlRows.Close()

	rows := make([]UpcomingMainTaskRow, 0)
	for sqlRows.Next() {
		var row UpcomingMainTaskRow
		if err := sqlRows.Scan(
			&row.TaskId, &row.TaskListId, &row.TaskListTitle, &row.ParentDir,
			&row.Title, &row.DueDate, &row.IsRecurring,
		); err != nil {
			return nil, fmt.Errorf("scan upcoming main task: %w", err)
		}
		rows = append(rows, row)
	}
	if err := sqlRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate upcoming main tasks: %w", err)
	}
	return rows, nil
}
