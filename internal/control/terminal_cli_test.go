package control

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func installTerminalCLIFixtures(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"claude", "gemini", "muse", "ollama"} {
		launcher := "#!/bin/sh\ncat\n"
		if name == "ollama" {
			launcher = "#!/bin/sh\ncase \"$2\" in qwen3:8b|deepseek-r1:8b|glm4:9b) ;; *) exit 2 ;; esac\ncase \"$1\" in show) exit 0 ;; run) cat ;; *) exit 2 ;; esac\n"
		}
		filename := name
		if name == "muse" {
			launcher = "#!/bin/sh\ncat \"$3\"\n"
		}
		if runtime.GOOS == "windows" {
			filename += ".cmd"
			launcher = "@powershell.exe -NoProfile -NonInteractive -Command \"[Console]::InputEncoding=[Console]::OutputEncoding=New-Object Text.UTF8Encoding($false); [Console]::Write([Console]::In.ReadToEnd().TrimEnd())\"\r\n"
			if name == "ollama" {
				launcher = "@if not \"%~2\"==\"qwen3:8b\" if not \"%~2\"==\"deepseek-r1:8b\" if not \"%~2\"==\"glm4:9b\" exit /b 2\r\n@if \"%~1\"==\"show\" exit /b 0\r\n@if not \"%~1\"==\"run\" exit /b 2\r\n" + launcher
			}
			if name == "muse" {
				launcher = "@type \"%~3\"\r\n"
			}
		}
		if err := os.WriteFile(filepath.Join(dir, filename), []byte(launcher), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
