// Windows Script Host starts without a console. Request SW_HIDE before PowerShell starts.
var shell = new ActiveXObject("WScript.Shell");
var args = WScript.Arguments;
var command = '"%SystemRoot%\\System32\\WindowsPowerShell\\v1.0\\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden ';
if (args.length === 2 && args(0) === "-EncodedCommand" && /^[A-Za-z0-9+/]+=*$/.test(args(1))) {
  command += "-EncodedCommand " + args(1);
} else if (args.length >= 2 && /^worker[-.a-zA-Z0-9]*\.ps1$/.test(args(0)) &&
           ((args.length === 3 && args(1) === "-Resume" && args(2) === "-OpenDesktop") ||
            (args.length === 2 && args(1) === "-WatchStore"))) {
  // Ownership checks on reconnect require an absolute worker path in the command line.
  var files = new ActiveXObject("Scripting.FileSystemObject");
  var directory = files.GetParentFolderName(WScript.ScriptFullName);
  var environment = shell.Environment("Process");
  environment("AGENTTEAM_RESUME_FILE") = files.BuildPath(directory, args(0));
  command += '-File "%AGENTTEAM_RESUME_FILE%"';
  if (args(1) === "-Resume") shell.Run(command + " -Resume -OpenDesktop", 0, false);
  // Keep this observer outside the desktop package's process group.
  command += " -WatchStore";
} else {
  WScript.Quit(2);
}
shell.Run(command, 0, false);
