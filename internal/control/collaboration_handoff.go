package control

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type collaborationInputFile struct {
	Device string
	File   ChatFile
}

func collaborationInputFiles(run *collaborationRun, task *collaborationTask) []collaborationInputFile {
	byID := collaborationTaskIndex(run.Tasks)
	var files []collaborationInputFile
	seen := map[string]bool{}
	add := func(up *collaborationTask) {
		if up == nil {
			return
		}
		for _, f := range up.ArtifactFiles {
			key := up.DeviceID + "/" + up.ThreadID + "/" + f.ID + "/" + f.Archive
			if !seen[key] {
				if up.RequiredFiles != "" || task.Blind {
					f.SourcePath = ""
				}
				files = append(files, collaborationInputFile{up.DeviceID, f})
				seen[key] = true
			}
		}
	}
	if previous, exact := previousCollaborationWorker(run, task.collaborationTaskSpec); !task.Blind && exact && previous != nil && task.ThreadID == "" {
		add(previous)
	}
	for _, id := range task.Dependencies {
		up := byID[id]
		if task.DependencyMode == "any" {
			if status, _ := collaborationDependency(run, task, up, byID); status != "completed" {
				continue
			}
		}
		add(up)
	}
	for _, g := range run.Gates {
		if g.SourceTaskID == task.ID && g.Status == "rechecking" {
			add(byID[g.RepairTaskID])
		}
		if g.RepairTaskID == task.ID {
			check := byID[g.SourceTaskID]
			add(check)
			if check != nil {
				for _, id := range check.Dependencies {
					if source := byID[id]; source != nil && source.Status == "completed" {
						add(source)
					}
				}
			}
		}
		for _, dep := range task.GateDependencies {
			if dep.GateID == g.ID {
				add(byID[g.SourceTaskID])
			}
		}
	}
	return files
}

func (s *Server) prepareCollaborationInputs(job *collaborationJob) error {
	if len(job.Inputs) == 0 {
		return nil
	}
	remaining := int64(attachmentLimit)
	job.Turn.Input += "\n\n本次交接的文件如下。使用接收端路径或随消息提供的附件读取交付版本。"
	for _, input := range job.Inputs {
		f := input.File
		if job.Turn.FullAccess && input.Device == job.Turn.DeviceID && f.SourcePath != "" {
			job.Turn.Input += "\n- " + f.Name + " · " + f.SourcePath
			continue
		}
		key, ok := strings.CutPrefix(f.Archive, job.RunID+"/artifacts/")
		if !ok || !validImageID(key) {
			return fmt.Errorf("无法转发「%s」：上游未成功归档，请重新交付文件", f.Name)
		}
		if len(job.Turn.Files) >= 8 {
			return fmt.Errorf("上游附件超过单轮 8 个的上限，请打包交付")
		}
		file, err := os.Open(filepath.Join(s.archiveDirectory(job.Principal.Group, job.RunID), key))
		if err != nil {
			return fmt.Errorf("无法读取上游归档「%s」", f.Name)
		}
		bytes, err := io.ReadAll(io.LimitReader(file, remaining+1))
		file.Close()
		if err != nil || len(bytes) == 0 {
			return fmt.Errorf("上游归档「%s」为空或无法读取", f.Name)
		}
		remaining -= int64(len(bytes))
		if remaining < 0 {
			return fmt.Errorf("转发附件总大小超过 8 MiB，请缩小交付物或使用同终端完全访问")
		}
		job.Turn.Files = append(job.Turn.Files, fileInput{Name: attachmentNameOnPC(f.Name), Data: base64.StdEncoding.EncodeToString(bytes)})
	}
	return nil
}
