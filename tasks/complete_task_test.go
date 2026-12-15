package tasks_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	pb "echolist-backend/proto/gen/tasks/v1"
	"echolist-backend/tasks"
)

func TestCompleteTask_ConcurrentOccurrence(t *testing.T) {
	dataDir := tasks.ResolvedTempDir(t)
	if err := os.Mkdir(filepath.Join(dataDir, "Work"), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := tasks.NewTaskServer(dataDir, tasks.NewTestDB(t), tasks.NopLogger())
	ctx := context.Background()
	dueDate := "2026-01-01"
	created, err := srv.CreateTaskList(ctx, &pb.CreateTaskListRequest{
		Title: "Recurring", ParentDir: "Work", IsAutoDelete: true,
		Tasks: []*pb.MainTask{
			{Description: "Recurring task", DueDate: dueDate, Recurrence: "FREQ=DAILY",
				SubTasks: []*pb.SubTask{{Description: "Done subtask", IsDone: true}, {Description: "Open subtask"}}},
			{Description: "Other task", IsDone: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	list := created.GetTaskList()
	req := &pb.CompleteTaskRequest{
		TaskListId: list.Id, TaskId: list.Tasks[0].Id, ExpectedDueDate: &dueDate,
	}

	type result struct {
		resp *pb.CompleteTaskResponse
		err  error
	}
	start, results := make(chan struct{}), make(chan result, 2)
	for range 2 {
		go func() {
			<-start
			resp, err := srv.CompleteTask(ctx, req)
			results <- result{resp, err}
		}()
	}
	close(start)

	outcomes := make(map[pb.CompleteTaskResponse_Outcome]int)
	for range 2 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		outcomes[got.resp.GetOutcome()]++
		switch got.resp.GetOutcome() {
		case pb.CompleteTaskResponse_COMPLETED:
			if got.resp.ParentDir == nil || got.resp.GetParentDir() != "Work" {
				t.Fatalf("wanted parent directory Work after completion, got %v", got.resp)
			}
		case pb.CompleteTaskResponse_NO_CHANGE:
			if got.resp.ParentDir != nil {
				t.Fatalf("wanted no parent directory after a no-op, got %v", got.resp)
			}
		}
		task := got.resp.GetTask()
		if task == nil || task.IsDone || task.DueDate != "2026-01-02" ||
			len(task.SubTasks) != 1 || task.SubTasks[0].Id != list.Tasks[0].SubTasks[1].Id {
			t.Fatalf("unexpected task after completion: %v", task)
		}
	}
	if outcomes[pb.CompleteTaskResponse_COMPLETED] != 1 || outcomes[pb.CompleteTaskResponse_NO_CHANGE] != 1 {
		t.Fatalf("unexpected outcomes: %v", outcomes)
	}
	reloaded, err := srv.GetTaskList(ctx, &pb.GetTaskListRequest{Id: list.Id})
	if err != nil {
		t.Fatal(err)
	}
	all := reloaded.GetTaskList().GetTasks()
	if len(all) != 2 || all[0].DueDate != "2026-01-02" || all[1].Id != list.Tasks[1].Id || !all[1].IsDone {
		t.Fatalf("unexpected persisted tasks: %v", all)
	}
}

func TestCompleteTask_AutoDeleteAndRetry(t *testing.T) {
	srv := tasks.NewTaskServer(tasks.ResolvedTempDir(t), tasks.NewTestDB(t), tasks.NopLogger())
	ctx := context.Background()
	dueDate := "2026-01-01"
	created, err := srv.CreateTaskList(ctx, &pb.CreateTaskListRequest{
		Title: "Auto-delete", IsAutoDelete: true,
		Tasks: []*pb.MainTask{{Description: "One-off", DueDate: dueDate}},
	})
	if err != nil {
		t.Fatal(err)
	}
	list := created.GetTaskList()
	req := &pb.CompleteTaskRequest{
		TaskListId: list.Id, TaskId: list.Tasks[0].Id, ExpectedDueDate: &dueDate,
	}
	for _, want := range []pb.CompleteTaskResponse_Outcome{
		pb.CompleteTaskResponse_DELETED, pb.CompleteTaskResponse_NO_CHANGE,
	} {
		got, err := srv.CompleteTask(ctx, req)
		if err != nil || got.GetOutcome() != want || got.GetTask() != nil {
			t.Fatalf("wanted %v with no task, got %v, %v", want, got, err)
		}
		if want == pb.CompleteTaskResponse_DELETED && (got.ParentDir == nil || got.GetParentDir() != "") {
			t.Fatalf("wanted explicitly present root directory after deletion, got %v", got)
		}
		if want == pb.CompleteTaskResponse_NO_CHANGE && got.ParentDir != nil {
			t.Fatalf("wanted no parent directory after a no-op, got %v", got)
		}
	}
	req.ExpectedDueDate = nil
	if _, err := srv.CompleteTask(ctx, req); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("wanted NotFound, got %v", err)
	}
}

func TestTaskRecurrenceRequiresCalendarDates(t *testing.T) {
	srv := tasks.NewTaskServer(tasks.ResolvedTempDir(t), tasks.NewTestDB(t), tasks.NopLogger())
	ctx := context.Background()
	for _, rule := range []string{
		"FREQ=SECONDLY",
		"FREQ=MINUTELY",
		"FREQ=HOURLY;INTERVAL=24",
		"FREQ=DAILY;BYHOUR=0,12",
		"DTSTART:20260101T120000Z\nRRULE:FREQ=DAILY",
	} {
		t.Run(rule, func(t *testing.T) {
			task := &pb.MainTask{Description: "Task", DueDate: "2026-01-01", Recurrence: rule}
			_, err := srv.CreateTaskList(ctx, &pb.CreateTaskListRequest{Title: "List", Tasks: []*pb.MainTask{task}})
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Fatalf("wanted InvalidArgument, got %v", err)
			}
		})
	}
}
