package control

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficeAttachmentsDeliveryAndIsolation(t *testing.T) {
	f := newTestLoan(t)
	f.hire("writer")
	writer := f.get().RoleProfiles["writer"].Name
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	blob := strings.Repeat("private spreadsheet", 10000)
	files := []fileInput{
		{Name: "../财务.xlsx", Data: base64.StdEncoding.EncodeToString([]byte(blob))},
		{Name: "shot.png", Data: base64.StdEncoding.EncodeToString(picture.Bytes())},
	}
	url := f.path + "/office/messages"
	req := officePost{officeInput: officeInput{RequestID: uuid(), Text: "@" + writer + " 请核对截图"}, Files: files}
	f.lender.call("POST", url, req, 404, nil)
	f.b.call("POST", url, req, 202, nil)
	f.b.call("POST", url, req, 200, nil)
	modified := req
	modified.Files = []fileInput{{Name: files[0].Name, Data: "YQ=="}, files[1]}
	f.b.call("POST", url, modified, 409, nil)
	run := f.get()
	if len(run.Office.Messages) != 1 || len(run.Office.Messages[0].Attachments) != 2 {
		t.Fatal("duplicate or lost files")
	}
	msg := run.Office.Messages[0]
	if msg.Attachments[0].Name != "财务.xlsx" || msg.Attachments[0].Size != len(blob) || msg.Attachments[1].MIME != "image/png" {
		t.Fatal("unsafe filename or invalid metadata")
	}
	if data, _ := json.Marshal(run); bytes.Contains(data, []byte(files[1].Data)) || bytes.Contains(data, []byte(blob)) {
		t.Fatal("raw uploads in room metadata")
	}
	job := f.next("writer")
	if len(job.Inputs) != 2 || strings.Contains(job.Turn.Input, files[1].Data) {
		t.Fatal("uploads missing or exposed in prompt")
	}
	if err := f.s.prepareCollaborationInputs(&job); err != nil {
		t.Fatal(err)
	}
	binary, images := job.Turn.codexInputs()
	if len(images) != 1 || images[0].DataURL != "data:image/png;base64,"+files[1].Data || len(binary) != 1 || binary[0].Data != files[0].Data {
		t.Fatal("wrong worker files or inline image")
	}
	f.finish(job, "checked")
	f.jobs()
	file := msg.Attachments[1]
	link := f.path + "/artifacts/" + file.ID
	f.b.call("GET", link+"?download=1", nil, 200, nil)
	f.lender.call("GET", link, nil, 404, nil)
	f.b.call("PUT", exchangePath+"/rooms/"+f.id, map[string]any{"revision": f.get().Revision, "allow_visits": true}, 202, nil)
	var view collaborationRun
	f.lender.call("GET", exchangePath+"/visits/"+f.get().Office.VisitID, nil, 200, &view)
	if data, _ := json.Marshal(view); bytes.Contains(data, []byte(file.ID)) || bytes.Contains(data, []byte("财务.xlsx")) {
		t.Fatal("original uploads leaked into visit mode")
	}
	resume := officePost{officeInput: officeInput{RequestID: uuid(), Text: "@" + writer + " 再看一次"}, AttachmentSource: req.RequestID}
	scope := run.defaultScope()
	resume.Scope = &scope
	f.b.call("POST", url, resume, 409, nil)
	resume.Scope = nil
	f.b.call("POST", url, resume, 202, nil)
	job = f.next("writer")
	if len(job.Inputs) != 2 || job.Inputs[1].File.ID != file.ID {
		t.Fatal("resume did not preserve files")
	}
	f.finish(job, "ok")
	f.jobs()
	key := filepath.Join(f.s.archiveDirectory(job.Turn.Group, f.id), file.ID)
	if _, err := os.Stat(key); err != nil {
		t.Fatal(err)
	}
	f.b.call("DELETE", f.path, nil, 200, nil)
	if _, err := os.Stat(key); !os.IsNotExist(err) {
		t.Fatalf("upload survived room deletion: %v", err)
	}
}

func TestOfficeUploadsLimitAndRecruitment(t *testing.T) {
	f := newTestLoan(t)
	f.join()
	url := f.path + "/office/messages"
	one := fileInput{Name: "reference.txt", Data: "YWJj"}
	req := officePost{officeInput: officeInput{RequestID: uuid(), Text: "Read the reference"}, Files: []fileInput{one}}
	for _, batch := range [][]fileInput{{one, one, one, one, one}, {{Name: "n", Data: ""}}, {{Name: "n", Data: "?!"}}, {{Name: "", Data: "YQ=="}}} {
		bad := req
		bad.Files = batch
		f.b.call("POST", url, bad, 400, nil)
	}
	tooLarge := req
	tooLarge.Files = []fileInput{one, {Name: "large.bin", Data: base64.StdEncoding.EncodeToString(make([]byte, attachmentLimit))}}
	if _, _, valid := tooLarge.decodeFiles(); valid {
		t.Fatal("aggregate file limit ignored")
	}
	guest := req
	guest.Text = "@" + f.get().RoleProfiles[f.seat].Name + " test"
	guest.ShareWith = []string{f.seat}
	f.b.call("POST", url, guest, 409, nil)
	f.b.call("POST", url, req, 202, nil)
	j := f.next("")
	if len(j.Inputs) != 0 || !strings.Contains(j.Turn.Input, one.Name) || strings.Contains(j.Turn.Input, one.Data) {
		t.Fatal("planning should receive names only")
	}
	f.finish(j, `{"reply":"Need a writer","suggest_hires":["writer"]}`)
	_ = f.jobs()
	if len(f.get().Office.Messages[0].Attachments) != 1 {
		t.Fatal("request lost reference while hiring")
	}
}
