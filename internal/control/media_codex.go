package control

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const codexMediaChunkSize = 512 * 1024

var errCodexMediaUnsupported = errors.New("终端不支持大文件读取")

type codexMediaCall func(context.Context, string, any, any) error

// The helper receives only the source already associated with the authorized thread.
// It keeps the verified file open until transfer completion or cancellation.
func openCodexMedia(ctx context.Context, a *app, source string, size int64, visualization bool) (func(context.Context, int64, int) ([]byte, error), func(), error) {
	if size < 1 || size > 1<<30 || visualization && !visualizationWithinHome(source, a.codexHome) {
		return nil, nil, errors.New("附件路径或大小无效")
	}
	if a.peer == nil {
		return nil, nil, errors.New("终端已断开")
	}
	peer := a.peer()
	if peer == nil {
		return nil, nil, errors.New("终端已断开")
	}
	args, cwd, err := codexMediaCommand(source, a.platformFamily)
	if err != nil {
		return nil, nil, err
	}
	return openCodexMediaProcess(ctx, peer.Call, args, cwd, source, size)
}

func codexMediaCommand(source, platform string) ([]string, string, error) {
	normalized := strings.ReplaceAll(source, `\`, "/")
	if windowsVisualizationPath.MatchString(normalized) && path.Clean(normalized) == normalized &&
		!strings.ContainsAny(normalized[2:], ":*?\x00\r\n") {
		script := "$ErrorActionPreference='Stop'\n$ProgressPreference='SilentlyContinue'\nAdd-Type -TypeDefinition @'\n" + codexMediaWindowsSource +
			"\n'@\n[AgentTeamMediaReader]::Run()\n"
		units := utf16.Encode([]rune(script))
		bytes := make([]byte, len(units)*2)
		for i, unit := range units {
			bytes[i*2], bytes[i*2+1] = byte(unit), byte(unit>>8)
		}
		return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(bytes)}, fileURI(normalized[:3]), nil
	}
	if !strings.EqualFold(platform, "windows") && strings.HasPrefix(source, "/") && path.Clean(source) == source &&
		!strings.ContainsAny(source, "\x00\r\n") {
		return []string{"/usr/bin/python3", "-I", "-c", codexMediaUnixSource}, fileURI("/"), nil
	}
	return nil, "", errCodexMediaUnsupported
}

func openCodexMediaProcess(ctx context.Context, call codexMediaCall, args []string, cwd, source string, size int64) (func(context.Context, int64, int) ([]byte, error), func(), error) {
	startup, cancelStartup := context.WithTimeout(ctx, 12*time.Second)
	defer cancelStartup()
	processID := "agentteam-media-" + uuid()
	closeProcess := sync.OnceFunc(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = call(cleanup, "process/terminate", map[string]string{"processId": processID}, nil)
	})
	params := map[string]any{
		"processId": processID, "argv": args, "cwd": cwd, "tty": false, "pipeStdin": true,
		"env": map[string]string{"AGENTTEAM_MEDIA_PATH": source, "AGENTTEAM_MEDIA_SIZE": strconv.FormatInt(size, 10)},
		"envPolicy": map[string]any{
			"inherit": "all", "ignoreDefaultExcludes": false, "exclude": []string{}, "set": map[string]string{},
			"includeOnly": []string{"SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "PATH", "PATHEXT", "TEMP", "TMP", "COMSPEC", "PSMODULEPATH", "USERPROFILE", "LOCALAPPDATA"},
		},
	}
	if err := call(startup, "process/start", params, nil); err != nil {
		closeProcess()
		return nil, nil, err
	}
	var after uint64
	ready, err := codexMediaProcessRead(startup, call, processID, &after, 1)
	if err != nil || ready[0] != '1' {
		closeProcess()
		if err == nil {
			err = errors.New("终端无法打开原附件")
		}
		return nil, nil, err
	}
	var readMu sync.Mutex
	read := func(ctx context.Context, offset int64, count int) ([]byte, error) {
		if offset < 0 || count < 1 || count > codexMediaChunkSize || offset > size || int64(count) > size-offset {
			return nil, errors.New("附件读取范围无效")
		}
		readMu.Lock()
		defer readMu.Unlock()
		cmd := base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%d %d\n", offset, count))
		var reply struct{ Status string }
		err := call(ctx, "process/write", map[string]string{"processId": processID, "chunk": cmd, "writeId": uuid()}, &reply)
		if err != nil || reply.Status != "accepted" {
			closeProcess()
			if err == nil {
				err = errors.New("终端未接受附件读取请求")
			}
			return nil, err
		}
		data, err := codexMediaProcessRead(ctx, call, processID, &after, count)
		if err != nil {
			closeProcess()
		}
		return data, err
	}
	return read, closeProcess, nil
}

func codexMediaProcessRead(ctx context.Context, call codexMediaCall, processID string, after *uint64, count int) ([]byte, error) {
	// The helper emits one bounded block per request. Unread output stays below
	// the official executor's 1 MiB process output retention limit.
	data := make([]byte, 0, count)
	for len(data) < count {
		var result struct {
			Chunks  []processChunk `json:"chunks"`
			Closed  bool           `json:"closed"`
			Exited  bool           `json:"exited"`
			Failure *string        `json:"failure"`
		}
		if err := call(ctx, "process/read", map[string]any{
			"processId": processID, "afterSeq": *after, "maxBytes": 262144, "waitMs": 100,
		}, &result); err != nil {
			return nil, err
		}
		for _, chunk := range result.Chunks {
			if chunk.Seq != *after+1 {
				return nil, errors.New("附件读取缺少数据块")
			}
			*after = chunk.Seq
			if chunk.Stream != "stdout" {
				continue
			}
			if len(chunk.Chunk) > count-len(data) {
				return nil, errors.New("终端返回了无效的附件数据块")
			}
			data = append(data, chunk.Chunk...)
		}
		if len(data) < count && (result.Closed || result.Exited || result.Failure != nil) {
			return nil, io.ErrUnexpectedEOF
		}
	}
	return data, nil
}

const codexMediaWindowsSource = `
using System;
using System.Globalization;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using Microsoft.Win32.SafeHandles;

public static class AgentTeamMediaReader {
    const int BlockSize = 512 * 1024;
    const long FileLimit = 1L << 30;
    const uint GenericRead = 0x80000000;
    const uint ShareRead = 1;
    const uint OpenExisting = 3;
    const uint OpenReparsePoint = 0x00200000;
    const uint SecurityIdentification = 0x00110000;

    [StructLayout(LayoutKind.Sequential)]
    struct FileBasicInfo {
        public long CreationTime, LastAccessTime, LastWriteTime, ChangeTime;
        public uint Attributes;
    }

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern SafeFileHandle CreateFile(string name, uint access, uint share,
        IntPtr security, uint creation, uint flags, IntPtr template);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern uint GetFinalPathNameByHandle(SafeFileHandle handle, StringBuilder target, uint size, uint flags);

    [DllImport("kernel32.dll", SetLastError = true)]
    static extern uint GetFileType(SafeFileHandle handle);

    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool GetFileInformationByHandleEx(SafeFileHandle handle, int kind, out FileBasicInfo info, uint size);

    public static void Run() {
        string expected = Path.GetFullPath(Environment.GetEnvironmentVariable("AGENTTEAM_MEDIA_PATH"));
        long size = long.Parse(Environment.GetEnvironmentVariable("AGENTTEAM_MEDIA_SIZE"), CultureInfo.InvariantCulture);
        if (size < 1 || size > FileLimit || expected.Length < 4 || expected[1] != ':' || expected[2] != '\\' || expected.IndexOf(':', 2) != -1)
            throw new IOException("Invalid attachment source.");

        using (SafeFileHandle handle = CreateFile(expected, GenericRead, ShareRead, IntPtr.Zero,
            OpenExisting, OpenReparsePoint | SecurityIdentification, IntPtr.Zero)) {
            FileBasicInfo info;
            if (handle.IsInvalid || GetFileType(handle) != 1 ||
                !GetFileInformationByHandleEx(handle, 0, out info, (uint)Marshal.SizeOf(typeof(FileBasicInfo))) ||
                (info.Attributes & (uint)(FileAttributes.Directory | FileAttributes.ReparsePoint)) != 0)
                throw new IOException("Attachment is not a regular file.");

            StringBuilder finalPath = new StringBuilder(32768);
            uint length = GetFinalPathNameByHandle(handle, finalPath, (uint)finalPath.Capacity, 0);
            if (length == 0 || length >= finalPath.Capacity ||
                !string.Equals(finalPath.ToString(), @"\\?\" + expected, StringComparison.OrdinalIgnoreCase))
                throw new IOException("Attachment resolved to a different path.");

            using (FileStream file = new FileStream(handle, FileAccess.Read, BlockSize, false)) {
                if (file.Length != size)
                    throw new IOException("Attachment size changed.");

                Stream output = Console.OpenStandardOutput();
                output.WriteByte((byte)'1');
                output.Flush();
                byte[] buffer = new byte[BlockSize];
                while (true) {
                    Task<string> pending = Task.Run(() => Console.ReadLine());
                    if (!pending.Wait(TimeSpan.FromSeconds(90)))
                        return;
                    string command = pending.Result;
                    if (command == null)
                        return;
                    string[] fields = command.Split(' ');
                    long offset;
                    int count;
                    if (fields.Length != 2 ||
                        !long.TryParse(fields[0], NumberStyles.None, CultureInfo.InvariantCulture, out offset) ||
                        !int.TryParse(fields[1], NumberStyles.None, CultureInfo.InvariantCulture, out count) ||
                        offset < 0 || offset > size || count < 1 || count > BlockSize || count > size - offset)
                        throw new IOException("Invalid attachment range.");

                    file.Seek(offset, SeekOrigin.Begin);
                    int position = 0;
                    while (position < count) {
                        int n = file.Read(buffer, position, count - position);
                        if (n == 0)
                            throw new EndOfStreamException();
                        position += n;
                    }
                    output.Write(buffer, 0, count);
                    output.Flush();
                }
            }
        }
    }
}
`

const codexMediaUnixSource = `
import os
import select
import stat
import sys

block_size = 512 * 1024
source = os.environ["AGENTTEAM_MEDIA_PATH"]
size = int(os.environ["AGENTTEAM_MEDIA_SIZE"])
parts = source.split("/")
if not 1 <= size <= 1 << 30 or parts[0] or any(part in ("", ".", "..") for part in parts[1:]):
    raise ValueError("Invalid attachment source")

read_dir = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
directory = os.open("/", read_dir)
try:
    for component in parts[1:-1]:
        next_directory = os.open(component, read_dir, dir_fd=directory)
        os.close(directory)
        directory = next_directory
    file = os.open(parts[-1], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
finally:
    os.close(directory)

def stamp():
    info = os.fstat(file)
    return info.st_mode, info.st_size, info.st_mtime_ns, info.st_ctime_ns

try:
    original = stamp()
    if not stat.S_ISREG(original[0]) or original[1] != size:
        raise ValueError("Attachment is not the expected regular file")
    output = sys.stdout.buffer
    output.write(b"1")
    output.flush()
    while select.select([sys.stdin], [], [], 90)[0]:
        command = sys.stdin.readline()
        if not command:
            break
        offset, count = map(int, command.split())
        if not 0 <= offset <= size or not 1 <= count <= block_size or count > size - offset:
            raise ValueError("Invalid attachment range")
        if stamp() != original:
            raise ValueError("Attachment changed")
        data = os.pread(file, count, offset)
        if len(data) != count or stamp() != original:
            raise EOFError("Attachment changed during read")
        output.write(data)
        output.flush()
finally:
    os.close(file)
`
