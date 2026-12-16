package control

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestInlineChartReferences(t *testing.T) {
	const thread = "01a23f09-4a34-7191-9313-067b79105e41"
	const relative = "2026/12/04/" + thread + "/趋势图.html"
	const home = "C:/Users/test/.codex"
	const source = home + "/visualizations/" + relative
	const legacy = "::codex-inline-vis{file=\"趋势图.html\"}"
	ref := func(name string) string {
		data, _ := json.Marshal(map[string]string{"path": name, "mode": "inline", "title": "写入与内存"})
		return chartContentPrefix + string(data) + chartContentSuffix
	}
	modern := ref(strings.ReplaceAll(source, "/", "\\"))
	for _, line := range []string{modern, ref("/" + source), legacy, "::codex-inline-vis{file=\"" + source + "\"}"} {
		visible, files := assistantArtifactRefs("结果\r\n" + line + "\r\n" + line)
		if len(files) != 1 || !files[0].InlineChart || files[0].MIME != "text/html" || files[0].Name != "趋势图.html" || strings.Contains(visible, "visualiz") || strings.Contains(visible, "codex-inline") {
			t.Fatalf("unexpected linked results %q: %+v", visible, files)
		}
		if got := chartPathForThread(files[0].Path, thread, home); got != source {
			t.Fatalf("chart path %q", got)
		}
	}
	markdown := "[下载](<" + source + ">)"
	_, old := assistantArtifactRefs(markdown)
	_, linked := assistantArtifactRefs(markdown + "\n" + modern)
	if len(old) != 1 || len(linked) != 1 || old[0].ID != linked[0].ID || !linked[0].InlineChart {
		t.Fatalf("duplicate download or changed ID: %+v", linked)
	}
	const project = "/work/team/outputs/chart.html"
	_, files := collaborationArtifactRefs(ref(project))
	if len(files) != 1 || files[0].ID != hashToken("pc-chart:"+project) || !outputArtifactWithinProject(project, "/work/team") || outputArtifactWithinProject(project, "/work/other") {
		t.Fatalf("project ownership or native output mismatch: %+v", files)
	}
	if chartPathForThread(source, thread[:35]+"2", home) != "" || chartPathForThread("趋势图.html", "not-a-thread", home) != "" || chartPathForThread("趋势图.html", thread, "") != "" {
		t.Fatal("resolved an unrelated or unidentified native thread")
	}
	for _, invalid := range []string{
		ref("趋势图.html"), ref("/tmp/chart.html"), ref("https://example.invalid/outputs/chart.html"), ref("//host/outputs/chart.html"),
		ref("/work/outputs/a/../chart.html"), ref("/work/outputs/.secret.html"), ref("/work/outputs/a.html%00.html"),
		ref("/work/outputs/a\nb.html"), ref("/work/outputs/file.html:other.html"), ref("/work/outputs/file.exe"),
		ref("/work/outputs/" + strings.Repeat("a", 256) + ".html"),
		chartContentPrefix + "{bad}" + chartContentSuffix, chartContentPrefix + "{}" + chartContentSuffix,
		"::codex-inline-vis{file=\"../chart.html\"}", "::codex-inline-vis{file=\"a.html\" extra=\"b.html\"}",
		"    " + modern, "\t" + legacy, "look " + legacy, "~~~\n" + legacy + "\n~~~", "####\n" + strings.Repeat("`", 4) + "js\n" + modern + "\n```\n" + legacy + "\n````",
	} {
		if text, refs := inlineChartRefs(invalid); text != invalid || len(refs) != 0 {
			t.Fatalf("treated a code sample or invalid path as a chart: %q", invalid)
		}
	}
	var lines []string
	for i := 0; i < 11; i++ {
		lines = append(lines, ref(fmt.Sprintf("/work/outputs/%d.html", i)))
	}
	if _, refs := inlineChartRefs(strings.Join(lines, "\n")); len(refs) != 8 {
		t.Fatalf("expected eight charts, got %d", len(refs))
	}
}

func TestSameChartFilenameOnDifferentWorkerThreads(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	owner := browser(t, server.URL, "chart-worker")
	var device struct {
		ID string `json:"device_id"`
	}
	owner.call("POST", "/api/devices", map[string]string{"name": "Workers"}, 201, &device)
	var tasks []collaborationTask
	for _, id := range []string{"first", "second"} {
		tasks = append(tasks, collaborationTask{collaborationTaskSpec: collaborationTaskSpec{ID: id, Title: id, ThreadID: id + "-thread", DeviceID: device.ID}, Status: "completed", Result: `::codex-inline-vis{file="report.html"}`})
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	items := s.collaborationDeliverablesLocked(s.store.data.Devices[device.ID].Group, "", "", "", nil, tasks, nil, time.Now().UTC())
	links := map[string]bool{}
	for _, item := range items {
		if item.Name == "report.html" && item.DownloadURL != "" {
			links[item.DownloadURL] = true
		}
	}
	if len(links) != 2 {
		t.Fatalf("missing distinct charts: %+v", items)
	}
}

func TestSkillChoicesLimitAndPrivacy(t *testing.T) {
	data := json.RawMessage(`{"data":[{"cwd":"/private","skills":[
        {"name":"chart","enabled":true,"description":"long","interface":{"shortDescription":"  写入   分析 "},"path":"/private/SKILL.md","dependencies":[{"token":"private"}]},
        {"name":"chart","enabled":true,"description":"duplicate"},
        {"name":"inactive","enabled":false},
        {"name":"bad/path","enabled":true},
        {"name":"部门:工具","enabled":true,"shortDescription":"中文"}
    ]}]}`)
	choices, ok := skillSummary(data)
	view, _ := json.Marshal(choices)
	if !ok || string(view) != `{"skills":[{"name":"chart","description":"写入 分析"},{"name":"部门:工具","description":"中文"}]}` {
		t.Fatalf("unexpected or private skill fields: %s", view)
	}
	for _, invalid := range []string{"null", `{"data":[{},{}]}`, `{}`, `{"data":"invalid"}`} {
		if _, ok := skillSummary(json.RawMessage(invalid)); ok {
			t.Errorf("accepted %s", invalid)
		}
	}
	var rows []map[string]any
	for i := 0; i < 520; i++ {
		rows = append(rows, map[string]any{"enabled": true, "name": fmt.Sprintf("skill-%d", i), "description": strings.Repeat("字", 180)})
	}
	payload, _ := json.Marshal(map[string]any{"data": []map[string]any{{"skills": rows}}})
	limited, ok := skillSummary(payload)
	if !ok || len(limited.Skills) != 512 || len([]rune(limited.Skills[0].Description)) != 160 {
		t.Fatal("skill summaries should be bounded")
	}
}

func TestSkillLookupScopedToEnrolledProject(t *testing.T) {
	s, server := testServerWithoutMaintenance(t)
	owner := browser(t, server.URL, "chart-owner")
	other := browser(t, server.URL, "chart-other")
	var device struct {
		ID string `json:"device_id"`
	}
	owner.call("POST", "/api/devices", map[string]any{"name": "Chart PC", "projects": []map[string]string{{"name": "reports", "path": "/work/reports"}}}, 201, &device)
	endpoint := "/api/devices/" + device.ID + "/skills"
	other.call("GET", endpoint, nil, 404, nil)
	owner.call("GET", endpoint+"?project=unknown", nil, 404, nil)
	owner.call("GET", endpoint+"?thread=unknown", nil, 404, nil)
	for _, key := range []string{"cwd", "cwds", "extraRoots"} {
		owner.call("GET", endpoint+"?"+key+"=/private", nil, 400, nil)
	}
	s.store.mu.Lock()
	d := *s.store.data.Devices[device.ID]
	s.store.mu.Unlock()
	if len(d.Projects) != 1 {
		t.Fatal("expected one enrolled project")
	}
	if _, cwd, ok := s.skillTarget(d.Group, d.ID, d.Projects[0].ID, ""); !ok || cwd != "/work/reports" {
		t.Fatalf("did not select the enrolled project: %q", cwd)
	}
}
