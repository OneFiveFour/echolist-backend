package tasks

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	"echolist-backend/common"
	"echolist-backend/database"
	pb "echolist-backend/proto/gen/tasks/v1"
)

func (s *TaskServer) CompleteTask(ctx context.Context, req *pb.CompleteTaskRequest) (*pb.CompleteTaskResponse, error) {
	listID, taskID := req.GetTaskListId(), req.GetTaskId()
	if err := common.ValidateUuidV4(listID); err != nil {
		return nil, err
	}
	if err := common.ValidateUuidV4(taskID); err != nil {
		return nil, err
	}
	if req.ExpectedDueDate != nil {
		if _, err := time.Parse(time.DateOnly, *req.ExpectedDueDate); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("expected_due_date must be a valid UTC date in YYYY-MM-DD format"))
		}
	}

	task, subtasks, parentDir, err := s.db.CompleteTask(ctx, listID, taskID, req.ExpectedDueDate, nextTaskDueDate)
	switch {
	case errors.Is(err, database.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, errors.New("main task not found"))
	case errors.Is(err, context.Canceled):
		return nil, connect.NewError(connect.CodeCanceled, err)
	case errors.Is(err, context.DeadlineExceeded):
		return nil, connect.NewError(connect.CodeDeadlineExceeded, err)
	case err != nil:
		s.logger.Error("failed to complete task", "task_list_id", listID, "task_id", taskID, "error", err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to complete task"))
	}

	resp := &pb.CompleteTaskResponse{Outcome: pb.CompleteTaskResponse_NO_CHANGE}
	if task != nil {
		resp.Task = mainTaskToProto(singleTaskRowToMainTask(*task, subtasks))
	}
	if parentDir != nil {
		resp.ParentDir = parentDir
		resp.Outcome = pb.CompleteTaskResponse_COMPLETED
		if task == nil {
			resp.Outcome = pb.CompleteTaskResponse_DELETED
		}
	}
	return resp, nil
}
