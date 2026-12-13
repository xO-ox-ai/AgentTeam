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
	for _, name := range []string{"claude", "gemini", "muse"} {
		launcher := "#!/bin/sh\ncat\n"
		filename := name
		if name == "muse" {
			launcher = "#!/bin/sh\ncat \"$3\"\n"
		}
		if runtime.GOOS == "windows" {
			filename += ".cmd"
			launcher = "@powershell.exe -NoProfile -NonInteractive -Command \"[Console]::InputEncoding=[Console]::OutputEncoding=New-Object Text.UTF8Encoding($false); [Console]::Write([Console]::In.ReadToEnd().TrimEnd())\"\r\n"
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
