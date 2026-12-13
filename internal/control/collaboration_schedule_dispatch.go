package control

import (
	"context"
	"fmt"
	"slices"
	"time"
)

func armCollaborationSchedules(tasks []collaborationTask, now time.Time) error {
	for i := range tasks {
		task := &tasks[i]
		if task.Schedule == nil {
			continue
		}
		next, err := nextCollaborationSchedule(task.Schedule, now)
		if err != nil {
			return err
		}
		task.NextScheduledAt = &next
		task.ScheduleStatus = "armed"
	}
	return nil
}

func collaborationSchedulesArmed(run *collaborationRun) bool {
	return slices.ContainsFunc(run.Tasks, func(task collaborationTask) bool {
		return task.Status == "completed" && task.NextScheduledAt != nil || task.ScheduleStatus == "running"
	})
}

func collaborationSchedulesBusy(run *collaborationRun) bool {
	return slices.ContainsFunc(run.Tasks, func(task collaborationTask) bool {
		return task.ScheduleStatus == "running" || task.ScheduleStatus == "unknown"
	})
}

func collaborationScheduleRunning(run *collaborationRun) bool {
	return slices.ContainsFunc(run.Tasks, func(task collaborationTask) bool { return task.ScheduleStatus == "running" })
}

func collaborationScheduleReady(task collaborationTask, now time.Time) bool {
	return task.Schedule != nil && task.Status == "completed" && task.NextScheduledAt != nil &&
		!now.Before(*task.NextScheduledAt) && task.ScheduleStatus != "running" && task.ScheduleStatus != "unknown"
}

func collaborationSchedulesDue(run *collaborationRun, now time.Time) bool {
	return !run.ScheduleStopRequested && slices.ContainsFunc(run.Tasks, func(task collaborationTask) bool {
		return collaborationScheduleReady(task, now)
	})
}

func stopCollaborationSchedules(run *collaborationRun) {
	run.ScheduleStopRequested = true
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if task.Schedule == nil {
			continue
		}
		task.NextScheduledAt = nil
		if task.ScheduleStatus != "running" && task.ScheduleStatus != "unknown" {
			task.ScheduleStatus, task.ScheduleError = "stopped", ""
		}
	}
}

func (s *Server) reserveCollaborationSchedulesLocked(run *collaborationRun, online map[string]bool, slots map[string][]collaborationSlot, now time.Time) []collaborationJob {
	var jobs []collaborationJob
	groupAvailable := collaborationScheduleRunning(run) || s.activeCollaborationsLocked(run.Group) < collaborationMaxActiveRuns
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if !collaborationScheduleReady(*task, now) {
			continue
		}
		if run.budgetReached(now) {
			continue
		}
		if !groupAvailable {
			task.ScheduleStatus, task.ScheduleError = "queued", "等待账号的协作并发空位"
			continue
		}
		next, err := nextCollaborationSchedule(task.Schedule, now)
		if err != nil {
			task.NextScheduledAt = nil
			task.ScheduleStatus, task.ScheduleError = "failed", err.Error()
			continue
		}
		worker := *task
		// After the first occurrence the scheduled assignment is authoritative.
		// A confirmed rejection can clear it to request a fresh session next time.
		if task.ScheduledRequestID != "" || task.ScheduledThreadID != "" {
			worker.ThreadID = task.ScheduledThreadID
			worker.ResolvedProjectID = task.ScheduledProjectID
		}
		if d := s.store.data.Devices[worker.DeviceID]; d != nil && d.Group == run.Group && worker.ThreadID != "" && s.store.data.Threads[threadKey(worker.DeviceID, worker.ThreadID)] == nil {
			worker.ThreadID = ""
		}
		if !s.reserveCollaborationWorkerLocked(run, &worker, online, slots) {
			task.ScheduleStatus, task.ScheduleError = "queued", worker.Error
			continue
		}
		// The occurrence and exact request are committed together before any executor call.
		// Advance after the current time, so missed minutes collapse into one occurrence.
		task.LastScheduledAt, task.NextScheduledAt = &now, &next
		task.ScheduleStatus, task.ScheduleError = "running", ""
		task.ScheduledRequestID, task.ScheduledThreadID = worker.RequestID, worker.ThreadID
		task.ScheduledProjectID = worker.ResolvedProjectID
		jobs = append(jobs, collaborationWorkerJob(run, &worker, "scheduled", collaborationScheduledPrompt(run, task)))
	}
	return jobs
}

func collaborationScheduledPrompt(run *collaborationRun, task *collaborationTask) string {
	input := fmt.Sprintf("你负责 AgentTeam 协作的定时任务。按本次定时指令工作，最后简要说明交付结果、实际验证和待处理事项。\n\n协作：%s\n角色任务：%s\n定时工作：%s", run.Title, task.Title, task.Schedule.Work)
	input += "\n角色职责：" + run.workerPrompt(task)
	if task.ExecutionMode == collaborationModeResponse && len(collaborationInputFiles(run, task)) == 0 {
		input += "\n本项任务只需在会话中交付文字。请直接回复结果，不读写项目文件、不运行命令、不调用工具。"
	}
	return input + reviewEvidencePrompt(task.Criteria)
}

func (s *Server) reconcileCollaborationSchedules(ctx context.Context, run *collaborationRun) {
	for i := range run.Tasks {
		task := &run.Tasks[i]
		if task.ScheduleStatus != "unknown" {
			continue
		}
		status, result := s.readCollaborationAttempt(ctx, run.Group, task.DeviceID, task.ScheduledThreadID, task.ScheduledRequestID)
		if status == "unknown" {
			task.ScheduleError = "定时执行仍待确认，请打开原会话核对，等待终端恢复后重试"
			continue
		}
		task.ScheduleStatus, task.ScheduleError = status, ""
		task.ScheduledResult = trimCollaborationText(result, collaborationResultLimit)
		if status == "failed" {
			task.ScheduleError = "已确认原定时轮次结束，未取得成功结果"
		}
		if run.ScheduleStopRequested {
			task.ScheduleStatus = "stopped"
		}
	}
}
