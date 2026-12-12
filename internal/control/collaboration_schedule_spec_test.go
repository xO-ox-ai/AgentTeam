package control

import (
	"testing"
	"time"
)

func TestNextCollaborationSchedule(t *testing.T) {
	tests := []struct {
		title, expression, timezone string
		after, want                 time.Time
	}{
		{"default Shanghai weekdays", "0 9 * * 1-5", "",
			time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)},
		{"skips missing DST time", "30 2 * * *", "America/New_York",
			time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 6, 30, 0, 0, time.UTC)},
		{"leap date", "0 0 29 FEB *", "UTC",
			time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			next, err := nextCollaborationSchedule(&collaborationTaskSchedule{Cron: tt.expression, Timezone: tt.timezone, Work: "运行"}, tt.after)
			if err != nil || !next.Equal(tt.want) || next.Location() != time.UTC {
				t.Fatalf("next = %v, %v, want %v (UTC)", next, err, tt.want)
			}
		})
	}
}

func TestCollaborationScheduleValidation(t *testing.T) {
	for _, expression := range []string{"0 0 0 * * *", "@daily", "CRON_TZ=UTC 0 0 * * *", "0 0 31 2 *",
		"0 0 * * ?", "0 0 * * 1,,2", "*/0 * * * *", "0 24 * * *"} {
		issues := validateCollaborationSchedule("task", &collaborationTaskSchedule{Cron: expression, Work: "运行"})
		if len(issues) != 1 || issues[0].TaskID != "task" || issues[0].Field != "schedule_cron" {
			t.Errorf("validation for %q = %+v", expression, issues)
		}
	}
	issues := validateCollaborationSchedule("task", &collaborationTaskSchedule{Cron: "0 9 * * *", Timezone: "Local"})
	if len(issues) != 2 || issues[0].Field != "schedule_timezone" || issues[1].Field != "schedule_work" {
		t.Fatalf("unexpected field validation: %+v", issues)
	}
	a := &collaborationTaskSchedule{Cron: "0  9 * * MON-FRI", Work: " 周期工作 "}
	b := &collaborationTaskSchedule{Cron: "0 9 * * MON-FRI", Timezone: "Asia/Shanghai", Work: "周期工作"}
	if len(validateCollaborationSchedule("task", a)) != 0 || !sameCollaborationSchedule(a, b) ||
		a.Timezone != "" || a.Work != " 周期工作 " {
		t.Fatal("normalization mutated the input or changed the schedule")
	}
}
