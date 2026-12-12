package control

import (
	"errors"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/robfig/cron/v3"
)

const defaultCollaborationScheduleTimezone = "Asia/Shanghai"

type collaborationTaskSchedule struct {
	Cron     string `json:"cron"`
	Timezone string `json:"timezone"`
	Work     string `json:"work"`
}

var collaborationCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
var collaborationCronField = regexp.MustCompile(`^(?:\*|[a-zA-Z0-9]+(?:-[a-zA-Z0-9]+)?)(?:/[0-9]+)?$`)

func normalizeCollaborationSchedule(schedule *collaborationTaskSchedule) *collaborationTaskSchedule {
	if schedule == nil {
		return nil
	}
	normalized := collaborationTaskSchedule{
		Cron:     strings.Join(strings.Fields(schedule.Cron), " "),
		Timezone: strings.TrimSpace(schedule.Timezone),
		Work:     strings.TrimSpace(schedule.Work),
	}
	if normalized.Timezone == "" {
		normalized.Timezone = defaultCollaborationScheduleTimezone
	}
	return &normalized
}

func sameCollaborationSchedule(a, b *collaborationTaskSchedule) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *normalizeCollaborationSchedule(a) == *normalizeCollaborationSchedule(b)
}

func collaborationScheduleTimezone(name string) (*time.Location, error) {
	if name == "Local" || len(name) > 128 {
		return nil, errors.New("周期任务需要明确的 IANA 时区")
	}
	return time.LoadLocation(name)
}

func parseCollaborationCron(expression string) (cron.Schedule, error) {
	if len(expression) > 128 || len(strings.Fields(expression)) != 5 {
		return nil, errors.New("请输入五字段 Cron 表达式")
	}
	for _, field := range strings.Fields(expression) {
		for _, component := range strings.Split(field, ",") {
			if !collaborationCronField.MatchString(component) {
				return nil, errors.New("Cron 字段中的取值、范围或步长无效")
			}
		}
	}
	return collaborationCronParser.Parse(expression)
}

func validateCollaborationSchedule(taskID string, schedule *collaborationTaskSchedule) collaborationValidationIssues {
	schedule = normalizeCollaborationSchedule(schedule)
	if schedule == nil {
		return nil
	}
	var issues collaborationValidationIssues
	expression, cronErr := parseCollaborationCron(schedule.Cron)
	location, tzErr := collaborationScheduleTimezone(schedule.Timezone)
	if cronErr != nil || tzErr == nil && expression.Next(time.Now().In(location)).IsZero() {
		issues = append(issues, taskValidationIssue(taskID, "schedule_cron", "Cron 表达式无效或没有可执行的日期",
			"填写分、时、日、月、星期五个字段，例如 0 9 * * 1-5。"))
	}
	if tzErr != nil {
		issues = append(issues, taskValidationIssue(taskID, "schedule_timezone", "请输入有效的 IANA 时区",
			"例如 Asia/Shanghai、America/New_York 或 UTC。"))
	}
	if schedule.Work == "" || len(schedule.Work) > 4000 {
		issues = append(issues, taskValidationIssue(taskID, "schedule_work", "请填写有效的周期执行内容",
			"写明每次触发后要做的工作和交付物。"))
	}
	return issues
}

func nextCollaborationSchedule(schedule *collaborationTaskSchedule, after time.Time) (time.Time, error) {
	schedule = normalizeCollaborationSchedule(schedule)
	if schedule == nil {
		return time.Time{}, errors.New("周期任务尚未配置")
	}
	location, err := collaborationScheduleTimezone(schedule.Timezone)
	if err != nil {
		return time.Time{}, err
	}
	expression, err := parseCollaborationCron(schedule.Cron)
	if err != nil {
		return time.Time{}, err
	}
	next := expression.Next(after.In(location))
	if next.IsZero() {
		return time.Time{}, errors.New("找不到 Cron 的下一次执行时间")
	}
	return next.UTC(), nil
}
