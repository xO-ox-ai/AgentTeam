package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const collaborationMaxGates = 12

type collaborationGateDependency struct {
	GateID  string `json:"gate_id"`
	Outcome string `json:"outcome"`
}

type collaborationGateSpec struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	SourceTaskID string `json:"source_task_id"`
	RepairTaskID string `json:"repair_task_id,omitempty"`
	MaxAttempts  int    `json:"max_attempts,omitempty"`
}

type collaborationGateRecord struct {
	Attempt    int       `json:"attempt"`
	Outcome    string    `json:"outcome"`
	Source     string    `json:"source"`
	Report     string    `json:"report,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

type collaborationGate struct {
	collaborationGateSpec
	Status  string                    `json:"status"`
	Outcome string                    `json:"outcome,omitempty"`
	Attempt int                       `json:"attempt"`
	Message string                    `json:"message,omitempty"`
	History []collaborationGateRecord `json:"history,omitempty"`
}

type collaborationTaskAttempt struct {
	RequestID     string     `json:"request_id,omitempty"`
	ThreadID      string     `json:"thread_id,omitempty"`
	DeviceID      string     `json:"device_id,omitempty"`
	Status        string     `json:"status"`
	Result        string     `json:"result,omitempty"`
	ArtifactFiles []ChatFile `json:"artifact_files,omitempty"`
	Error         string     `json:"error,omitempty"`
}

func newCollaborationGates(specs []collaborationGateSpec) []collaborationGate {
	gates := make([]collaborationGate, 0, len(specs))
	for _, spec := range specs {
		spec.Title = strings.TrimSpace(spec.Title)
		gates = append(gates, collaborationGate{collaborationGateSpec: spec, Status: "waiting"})
	}
	return gates
}

func collaborationGateSpecs(gates []collaborationGate) []collaborationGateSpec {
	specs := make([]collaborationGateSpec, 0, len(gates))
	for _, gate := range gates {
		specs = append(specs, gate.collaborationGateSpec)
	}
	return specs
}

func collaborationGatesChanged(before, after []collaborationGate) bool {
	for i, gate := range after {
		if previous := before[i]; gate.Status != previous.Status || gate.Outcome != previous.Outcome ||
			gate.Attempt != previous.Attempt || gate.Message != previous.Message {
			return true
		}
	}
	return false
}

func validateCollaborationGates(tasks []collaborationTaskSpec, gates []collaborationGate) error {
	if len(gates) > collaborationMaxGates {
		return collaborationValidationIssue{Field: "gates", Message: "工作流最多可添加 12 个判定", Suggestion: "合并重复判定，或移除不影响后续任务的判定。"}
	}
	taskIDs := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		taskIDs[task.ID] = true
	}
	gateIDs := make(map[string]bool, len(gates))
	checks := make(map[string]string)
	repairs := make(map[string]string)
	var issues collaborationValidationIssues
	for _, gate := range gates {
		addIssue := func(field, message, suggestion string) {
			issues = append(issues, gateValidationIssue(gate.ID, field, message, suggestion))
		}
		if gateIDs[gate.ID] || !collaborationIDPattern.MatchString(gate.ID) {
			addIssue("id", "判定编号无效或重复", "移除重复判定后重新添加。")
			continue
		}
		gateIDs[gate.ID] = true
		if strings.TrimSpace(gate.Title) == "" || len(gate.Title) > 300 {
			addIssue("title", "请填写有效的判定名称", "用短标题说明此处要做的判定。")
		}
		if !taskIDs[gate.SourceTaskID] {
			addIssue("source_task_id", "请选择提供判定结果的任务", "从当前草案选择一项会产出检查结果的任务。")
		}
		switch gate.Kind {
		case "decision", "condition":
			if gate.RepairTaskID != "" {
				addIssue("repair_task_id", "只有修复循环可以设置修复任务", "清除修复任务，或将判定类型改为修复循环。")
			}
			if gate.MaxAttempts != 0 {
				addIssue("max_attempts", "只有修复循环可以设置修复次数", "清除修复次数，或将判定类型改为修复循环。")
			}
		case "loop":
			if !taskIDs[gate.RepairTaskID] || gate.RepairTaskID == gate.SourceTaskID || repairs[gate.RepairTaskID] != "" {
				addIssue("repair_task_id", "修复循环需要独立的修复任务", "选择一项未用于其他循环、且与复测任务不同的任务。")
			} else {
				repairs[gate.RepairTaskID] = gate.SourceTaskID
			}
			if gate.MaxAttempts < 1 || gate.MaxAttempts > 5 {
				addIssue("max_attempts", "修复次数须为 1 到 5", "设置允许执行的最大修复次数。")
			}
		default:
			addIssue("kind", "判定类型无效", "选择人工判定、条件判定或修复循环。")
			continue
		}
		if gate.Kind != "decision" && taskIDs[gate.SourceTaskID] {
			if checks[gate.SourceTaskID] != "" {
				addIssue("source_task_id", "同一来源任务只能配置一个条件或修复循环", "复用已有关联判定，或选择其他来源任务。")
			}
			checks[gate.SourceTaskID] = gate.ID
		}
	}
	if len(issues) != 0 {
		return issues
	}
	type edge struct{ node, field string }
	graph := make(map[string][]edge, len(gates)+len(tasks))
	ordered := make([]string, 0, len(gates)+len(tasks))
	for _, gate := range gates {
		if repairs[gate.SourceTaskID] != "" {
			return gateValidationIssue(gate.ID, "source_task_id", "循环中的修复任务不能同时作为判定来源", "选择复测任务或另一项独立检查任务。")
		}
		key := "gate/" + gate.ID
		ordered = append(ordered, key)
		graph[key] = []edge{{"task/" + gate.SourceTaskID, "source_task_id"}}
		if gate.Kind == "loop" {
			graph[key] = append(graph[key], edge{"task/" + gate.RepairTaskID, "repair_task_id"})
		}
		if gate.Kind == "decision" && checks[gate.SourceTaskID] != "" {
			graph[key] = append(graph[key], edge{"gate/" + checks[gate.SourceTaskID], "source_task_id"})
		}
	}
	for _, task := range tasks {
		key := "task/" + task.ID
		ordered = append(ordered, key)
		if source := repairs[task.ID]; source != "" {
			graph[key] = append(graph[key], edge{"task/" + source, "dependencies"})
			if len(task.GateDependencies) != 0 {
				return taskValidationIssue(task.ID, "gate_dependencies", "循环中的修复任务由复测结论触发", "移除此任务的判定依赖。")
			}
		}
		for _, dep := range task.Dependencies {
			if repairs[dep] != "" {
				return taskValidationIssue(task.ID, "dependencies", "下游任务请依赖修复循环的结论", "移除指向修复任务的普通依赖，改选修复循环的通过或不通过分支。")
			}
			graph[key] = append(graph[key], edge{"task/" + dep, "dependencies"})
			if check := checks[dep]; check != "" && repairs[task.ID] != dep {
				graph[key] = append(graph[key], edge{"gate/" + check, "dependencies"})
			}
		}
		seen := make(map[string]bool, len(task.GateDependencies))
		for _, dep := range task.GateDependencies {
			if !gateIDs[dep.GateID] || seen[dep.GateID] || (dep.Outcome != "pass" && dep.Outcome != "fail") {
				return taskValidationIssue(task.ID, "gate_dependencies", "任务的判定依赖不存在、重复或结论无效", "选择现有判定及其通过或不通过结论，每项判定只选择一次。")
			}
			seen[dep.GateID] = true
			graph[key] = append(graph[key], edge{"gate/" + dep.GateID, "gate_dependencies"})
		}
	}
	seen := make(map[string]int, len(graph))
	var visit func(string) error
	visit = func(key string) error {
		if seen[key] == 2 {
			return nil
		}
		seen[key] = 1
		for _, dep := range graph[key] {
			if seen[dep.node] == 1 {
				kind, id, _ := strings.Cut(key, "/")
				if kind == "gate" {
					return gateValidationIssue(id, dep.field, "判定与任务的依赖形成循环", "选择不直接或间接依赖此判定的任务。")
				}
				return taskValidationIssue(id, dep.field, "工作流依赖形成循环", "移除会反向依赖本任务的连接，或调整工作顺序。")
			}
			if err := visit(dep.node); err != nil {
				return err
			}
		}
		seen[key] = 2
		return nil
	}
	for _, key := range ordered {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) chooseCollaborationGate(w http.ResponseWriter, r *http.Request, session browserSession) {
	var input struct {
		GateID   string `json:"gate_id"`
		Outcome  string `json:"outcome"`
		Revision int    `json:"revision"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Outcome != "pass" && input.Outcome != "fail" {
		fail(w, 400, "请选择通过或不通过")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	run := s.store.data.Collaborations[r.PathValue("id")]
	if run == nil || run.Group != session.Group {
		fail(w, 404, "协作不存在")
		return
	}
	if run.Status != "running" || run.Revision != input.Revision {
		fail(w, 409, "协作状态已更新，请刷新后确认判定")
		return
	}
	index := slices.IndexFunc(run.Gates, func(gate collaborationGate) bool { return gate.ID == input.GateID })
	if index < 0 {
		fail(w, 404, "判定不存在")
		return
	}
	if run.Gates[index].Status != "awaiting_decision" {
		fail(w, 409, "此判定尚未开始或已处理")
		return
	}
	copy := *run
	copy.Gates, copy.Tasks = slices.Clone(run.Gates), slices.Clone(run.Tasks)
	recordCollaborationGate(&copy.Gates[index], input.Outcome, "human", "", collaborationTaskIndex(copy.Tasks))
	if err := s.saveCollaborationLocked(&copy); err != nil {
		fail(w, 500, "无法保存判定，请刷新后重试")
		return
	}
	writeJSON(w, 200, s.collaborationViewLocked(&copy))
}

func collaborationTaskIndex(tasks []collaborationTask) map[string]*collaborationTask {
	index := make(map[string]*collaborationTask, len(tasks))
	for i := range tasks {
		index[tasks[i].ID] = &tasks[i]
	}
	return index
}

func parseCollaborationVerdict(text string) (string, string) {
	input := json.NewDecoder(strings.NewReader(text))
	token, err := input.Token()
	if err != nil || token != json.Delim('{') {
		return "", ""
	}
	var verdict, report string
	keys := make(map[string]bool, 2)
	for input.More() {
		token, err := input.Token()
		key, ok := token.(string)
		if err != nil || !ok || keys[key] {
			return "", ""
		}
		keys[key] = true
		value, err := input.Token()
		text, ok := value.(string)
		if err != nil || !ok {
			return "", ""
		}
		switch key {
		case "verdict":
			verdict = text
		case "report":
			report = text
		default:
			return "", ""
		}
	}
	if token, err = input.Token(); err != nil || token != json.Delim('}') ||
		strings.TrimSpace(text[input.InputOffset():]) != "" || (verdict != "pass" && verdict != "fail") ||
		strings.TrimSpace(report) == "" {
		return "", ""
	}
	return verdict, report
}

func advanceCollaborationGates(run *collaborationRun, byID map[string]*collaborationTask) {
	for i := range run.Gates {
		gate := &run.Gates[i]
		source := byID[gate.SourceTaskID]
		if source == nil || gate.Status == "resolved" || gate.Status == "skipped" {
			continue
		}
		if source.Status == "skipped" {
			gate.Status, gate.Message = "skipped", "来源任务未执行"
			continue
		}
		if gate.Status == "repairing" {
			repair := byID[gate.RepairTaskID]
			if repair != nil && repair.Status == "completed" {
				queueCollaborationAttempt(source)
				gate.Status, gate.Message = "rechecking", "修复完成，等待复测"
			}
			continue
		}
		if gate.Status == "awaiting_decision" || source.Status != "completed" {
			continue
		}
		if gate.Kind == "decision" {
			for _, check := range run.Gates {
				if check.SourceTaskID == gate.SourceTaskID && check.Kind != "decision" {
					if check.Status != "resolved" {
						source = nil
					} else if check.Outcome != "pass" {
						gate.Status, gate.Message = "skipped", "检查未通过"
						source = nil
					}
					break
				}
			}
			if source != nil {
				gate.Status, gate.Message = "awaiting_decision", "等待人工判定"
			}
			continue
		}
		verdict, report := parseCollaborationVerdict(source.Result)
		if verdict == "pass" && !completeReviewEvidence(source.Criteria, report) {
			verdict = ""
		}
		if verdict == "" {
			gate.Status, gate.Message = "awaiting_decision", "未收到有效的检查结论，请核对原会话并选择结论"
			continue
		}
		recordCollaborationGate(gate, verdict, "task", report, byID)
	}
}

func recordCollaborationGate(gate *collaborationGate, outcome, source, report string, byID map[string]*collaborationTask) {
	gate.History = append(slices.Clone(gate.History), collaborationGateRecord{
		Attempt: gate.Attempt, Outcome: outcome, Source: source, Report: report, RecordedAt: time.Now().UTC(),
	})
	if gate.Kind == "loop" && outcome == "fail" && gate.Attempt < gate.MaxAttempts && byID[gate.RepairTaskID] != nil {
		gate.Attempt++
		gate.Status, gate.Message = "repairing", "检查未通过，等待修复"
		queueCollaborationAttempt(byID[gate.RepairTaskID])
		return
	}
	gate.Status, gate.Outcome = "resolved", outcome
	gate.Message = ""
	if gate.Kind == "loop" && outcome == "fail" {
		gate.Message = "已达到修复次数上限，复测仍未通过"
	}
}

func queueCollaborationAttempt(task *collaborationTask) {
	archiveCollaborationAttempt(task)
	task.InspectionPending, task.Inspections = false, nil
	task.PlanChange = nil
	task.Signoff = nil
	task.Status, task.Error, task.Result, task.RequestID, task.DispatchAccepted = "queued", "", "", "", false
	task.ArtifactFiles = nil
}

func archiveCollaborationAttempt(task *collaborationTask) {
	if task.RequestID == "" {
		return
	}
	task.Attempts = append(slices.Clone(task.Attempts), collaborationTaskAttempt{
		RequestID: task.RequestID, ThreadID: task.ThreadID, DeviceID: task.DeviceID, Status: task.Status,
		Result: task.Result, Error: task.Error, ArtifactFiles: task.ArtifactFiles,
	})
}

func projectCollaborationTaskStatus(run *collaborationRun, task *collaborationTask, byID map[string]*collaborationTask) {
	switch task.Status {
	case "completed":
		for _, gate := range run.Gates {
			if gate.Kind != "loop" || gate.SourceTaskID != task.ID {
				continue
			}
			if gate.Status == "repairing" {
				task.Status, task.Error = "waiting_recheck", "等待返工任务交付后复查"
				if collaborativeTaskUnavailable(byID[gate.RepairTaskID]) {
					task.Status, task.Error = "blocked", "返工任务未完成，暂时无法复查"
				}
				return
			}
			// An older saved run can contain a result that the scheduler has not evaluated yet.
			if (gate.Status == "waiting" || gate.Status == "rechecking") && gate.Attempt < gate.MaxAttempts {
				if verdict, _ := parseCollaborationVerdict(task.Result); verdict == "fail" {
					task.Status, task.Error = "waiting_recheck", "等待返工任务交付后复查"
				}
			}
			return
		}
	case "queued", "waiting":
		if task.Status == "waiting" {
			task.Status, task.Error = "queued", ""
		}
		applyCollaborationTaskWait(run, task, byID)
	}
}

func applyCollaborationTaskWait(run *collaborationRun, task *collaborationTask, byID map[string]*collaborationTask) bool {
	waitingForGate := collaborationGateTaskWait(run, task, byID)
	if waitingForGate && task.Status != "waiting" {
		return true
	}
	dependencyStatus, waitReason := collaborationDependencies(run, task, byID)
	if dependencyStatus != "" && (dependencyStatus != "waiting" || !waitingForGate) {
		task.Status, task.Error = dependencyStatus, waitReason
	}
	return waitingForGate || dependencyStatus != ""
}

func collaborationGateTaskWait(run *collaborationRun, task *collaborationTask, byID map[string]*collaborationTask) bool {
	setWaiting := func(status, message string) bool {
		task.Status, task.Error = status, message
		return true
	}
	var waiting string
	for _, gate := range run.Gates {
		if gate.RepairTaskID == task.ID {
			switch gate.Status {
			case "resolved", "skipped":
				return setWaiting("skipped", "无需执行修复")
			case "repairing":
			default:
				if collaborativeTaskUnavailable(byID[gate.SourceTaskID]) {
					return setWaiting("blocked", "来源任务未完成")
				}
				waiting = "等待检查结果后决定是否修复"
			}
		}
		outcome := ""
		for _, dep := range task.GateDependencies {
			if dep.GateID == gate.ID {
				outcome = dep.Outcome
				break
			}
		}
		if outcome == "" {
			continue
		}
		switch {
		case gate.Status == "skipped" || gate.Status == "resolved" && gate.Outcome != outcome:
			return setWaiting("skipped", "判定结果未进入此分支")
		case gate.Status == "resolved":
		case collaborationGateUnavailable(run, gate, byID):
			return setWaiting("blocked", "判定所需的任务未完成")
		default:
			waiting = "等待判定「" + gate.Title + "」"
		}
	}
	if waiting != "" {
		return setWaiting("waiting", waiting)
	}
	return false
}

func collaborationDependencies(run *collaborationRun, task *collaborationTask, byID map[string]*collaborationTask) (string, string) {
	var pending, blocked string
	waitForAny := task.DependencyMode == "any"
	for _, id := range task.Dependencies {
		if task.JoinChildren && byID[id] != nil && byID[id].Status == "skipped" {
			continue
		}
		status, reason := collaborationDependency(run, task, byID[id], byID)
		switch status {
		case "completed":
			if waitForAny {
				return "", ""
			}
		case "skipped", "blocked":
			if !waitForAny {
				return status, reason
			}
			if status == "blocked" {
				blocked = reason
			}
		case "waiting":
			pending = reason
		}
	}
	if pending != "" {
		if waitForAny {
			return "waiting", "等待任一依赖任务完成"
		}
		return "waiting", pending
	}
	if blocked != "" {
		return "blocked", blocked
	}
	if waitForAny && len(task.Dependencies) > 0 {
		return "skipped", "所有依赖任务均未进入执行分支"
	}
	return "", ""
}

func collaborationDependency(run *collaborationRun, task, upstream *collaborationTask, byID map[string]*collaborationTask) (string, string) {
	if upstream != nil && upstream.Status == "skipped" {
		return "skipped", "依赖任务未进入执行分支"
	}
	if collaborativeTaskUnavailable(upstream) {
		return "blocked", "依赖任务失败或结果待确认"
	}
	for _, gate := range run.Gates {
		if gate.SourceTaskID != upstream.ID || gate.Kind == "decision" || gate.RepairTaskID == task.ID ||
			slices.ContainsFunc(task.GateDependencies, func(dep collaborationGateDependency) bool { return dep.GateID == gate.ID }) {
			continue
		}
		switch {
		case gate.Status == "skipped" || gate.Status == "resolved" && gate.Outcome != "pass":
			return "skipped", "判定结果未进入此分支"
		case gate.Status == "resolved":
		case collaborationGateUnavailable(run, gate, byID):
			return "blocked", "判定所需的任务未完成"
		default:
			return "waiting", "等待判定「" + gate.Title + "」"
		}
	}
	if upstream.Status != "completed" {
		return "waiting", "等待依赖任务完成"
	}
	return "completed", ""
}

func collaborationGateUnavailable(run *collaborationRun, gate collaborationGate, byID map[string]*collaborationTask) bool {
	if collaborativeTaskUnavailable(byID[gate.SourceTaskID]) {
		return true
	}
	for _, check := range run.Gates {
		if check.SourceTaskID == gate.SourceTaskID && check.Status == "repairing" &&
			collaborativeTaskUnavailable(byID[check.RepairTaskID]) {
			return true
		}
	}
	return false
}

func collaborativeTaskUnavailable(task *collaborationTask) bool {
	return task == nil || slices.Contains([]string{"failed", "unknown", "blocked", "canceled", "skipped"}, task.Status)
}

func collaborationGatePrompt(run *collaborationRun, task *collaborationTask, byID map[string]*collaborationTask) string {
	var input strings.Builder
	for _, gate := range run.Gates {
		if gate.SourceTaskID == task.ID && gate.Kind != "decision" {
			input.WriteString("\n用实际验收结果判定通过或不通过。最终回复只输出 JSON 对象 {\"verdict\":\"pass\",\"report\":\"简短证据与结果\"}，不通过时 verdict 必须为 fail。将交接内容写入 report，包括实际检查结果、可定位的证据和适用的后续事项。报告控制在 1800 字节以内。")
			if gate.Status == "rechecking" {
				if repair := byID[gate.RepairTaskID]; repair != nil {
					fmt.Fprintf(&input, "\n\n复测前的修复交付（供参考）\n%s", repair.Result)
				}
			}
		}
		if gate.RepairTaskID == task.ID {
			if check := byID[gate.SourceTaskID]; check != nil {
				fmt.Fprintf(&input, "\n\n第 %d 次修复，当前检查报告（供参考）\n%s", gate.Attempt, check.Result)
			}
		}
		for _, dependency := range task.GateDependencies {
			if dependency.GateID == gate.ID {
				fmt.Fprintf(&input, "\n\n判定「%s」的结论为 %s。", gate.Title, gate.Outcome)
				if source := byID[gate.SourceTaskID]; source != nil {
					fmt.Fprintf(&input, "\n来源任务结果（供参考）\n%s", source.Result)
				}
			}
		}
	}
	return input.String()
}
