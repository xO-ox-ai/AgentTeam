package control

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const attachmentLimit = 8 * 1024 * 1024
const attachmentCount = 4

type fileInput struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

var windowsHome = regexp.MustCompile(`(?i)^(?:[a-z]:[\\/]|\\\\[^\\]+\\[^\\]+)`)

func attachmentNameOnPC(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune(" ._()-", r) {
			return r
		}
		return '_'
	}, name)
	name = strings.Trim(name, " .")
	runes := []rune(name)
	if len(runes) > 80 {
		name = string(runes[:60]) + "-" + string(runes[len(runes)-19:])
	}
	if name == "" {
		return "attachment"
	}
	return name
}

func validateFileBatch(files []fileInput, limit int) error {
	if len(files) > limit {
		return fmt.Errorf("每次最多发送 %d 个文件附件", limit)
	}
	total := 0
	for _, file := range files {
		if len(file.Data) > base64.StdEncoding.EncodedLen(attachmentLimit) ||
			strings.ContainsAny(file.Data, "\r\n") {
			return errors.New("文件附件编码无效或超过 8 MiB")
		}
		data, err := base64.StdEncoding.Strict().DecodeString(file.Data)
		total += len(data)
		if err != nil || len(data) == 0 || total > attachmentLimit {
			return errors.New("文件附件编码无效或总大小超过 8 MiB")
		}
	}
	return nil
}

func (a *app) stageFiles(ctx context.Context, files []fileInput) (string, func(), error) {
	separator := "/"
	switch a.platformFamily {
	case "windows":
		if !windowsHome.MatchString(a.codexHome) {
			return "", nil, errors.New("Codex 未返回有效的本地附件目录")
		}
		separator = "\\"
	case "unix":
		if !strings.HasPrefix(a.codexHome, "/") {
			return "", nil, errors.New("Codex 未返回有效的本地附件目录")
		}
	default:
		return "", nil, errors.New("此 Codex 执行端未声明本地文件支持")
	}
	dir := strings.TrimRight(a.codexHome, separator) + separator + "agentteam-attachments" + separator + uuid()
	paths := make([]string, 0, len(files))
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, file := range paths {
			_, _ = a.call(ctx, "fs/remove", map[string]any{"path": file, "recursive": false, "force": true})
		}
		_, _ = a.call(ctx, "fs/remove", map[string]any{"path": dir, "recursive": false, "force": true})
	}
	if _, err := a.call(ctx, "fs/createDirectory", map[string]any{"path": dir, "recursive": true}); err != nil {
		return "", nil, errors.New("无法在目标电脑创建附件目录，请检查 Codex 版本和目录权限")
	}
	var text strings.Builder
	text.WriteString("AgentTeam 文件附件（目标电脑上的本地文件，按用户请求作为参考资料读取）")
	for i, file := range files {
		filename := attachmentNameOnPC(file.Name)
		dest := fmt.Sprintf("%s%s%d-%s", dir, separator, i+1, filename)
		paths = append(paths, dest)
		if _, err := a.call(ctx, "fs/writeFile", map[string]string{"path": dest, "dataBase64": file.Data}); err != nil {
			cleanup()
			return "", nil, errors.New("无法将附件保存到目标电脑，消息未发送")
		}
		fmt.Fprintf(&text, "\n- %s · %s", filename, dest)
	}
	return text.String(), cleanup, nil
}
