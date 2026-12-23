// Builds the client package and publishes it as a GitHub release. Always a separate action from Push.
// Building uses scripts/package-client.ps1; GitHub is reached with the signed-in GitHub CLI (gh).
// Nothing here installs the client or touches the server.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;

public sealed class ReleaseEngine
{
    private const int GitHubTimeout = 600000;
    private const int BuildTimeout = 1200000;
    private static readonly string[] VersionFiles = { "VERSION", "internal/buildinfo/version.go", "docs/COMPONENT_REGISTRY.json", "CHANGELOG.md" };
    private readonly string repo;
    private readonly string name; // owner/repository
    private readonly GitEngine git;
    private readonly Action<string> log;

    public ReleaseEngine(string repo, string url, GitEngine git, Action<string> log)
    {
        this.repo = Path.GetFullPath(repo).TrimEnd('\\', '/');
        name = new Uri(url).AbsolutePath.Trim('/');
        this.git = git;
        this.log = log;
    }

    // The version that Release would publish: the current one when it is not on GitHub yet, otherwise the next.
    public string Target()
    {
        var version = git.ReadLocalVersion();
        return git.RemoteTag("v" + version) == null ? version : Next(version);
    }

    public static string Next(string version)
    {
        var m = Regex.Match(version, @"^(\d+\.\d+\.\d+-[a-z]+\.)(\d+)$");
        if (!m.Success) throw new GitToolException(string.Format(GitText.VersionFormat, version));
        return m.Groups[1].Value + (int.Parse(m.Groups[2].Value, CultureInfo.InvariantCulture) + 1).ToString(CultureInfo.InvariantCulture);
    }

    // ---- Build ----

    public void Build()
    {
        git.RequireRepository();
        var version = git.ReadLocalVersion();
        // A published version must keep meaning one exact package.
        if (git.RemoteTag("v" + version) != null) throw new GitToolException(string.Format(GitText.BuildPublished, version));
        var commit = git.CleanCommit();
        File.Delete(Record(version));
        var windows = Environment.GetFolderPath(Environment.SpecialFolder.System);
        Run(Path.Combine(windows, @"WindowsPowerShell\v1.0\powershell.exe"), BuildTimeout, log,
            "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", Path.Combine(repo, @"scripts\package-client.ps1"));
        var hash = Hash(Package(version));
        // Only a package built from exactly one saved commit can be published.
        var traceable = commit != null && git.CleanCommit() == commit;
        if (traceable)
        {
            Directory.CreateDirectory(Path.GetDirectoryName(Record(version)));
            File.WriteAllText(Record(version), commit + "\n" + hash + "\n", new UTF8Encoding(false));
        }
        log(string.Format(GitText.BuildDone, Package(version)));
        if (!traceable) log(GitText.BuildLocalOnly);
    }

    // ---- Publish ----

    public void Publish()
    {
        git.RequireRepository();
        var version = git.ReadLocalVersion();
        var tag = "v" + version;
        if (git.RemoteTag(tag) != null) throw new GitToolException(string.Format(GitText.AlreadyPublished, version));
        if (!File.Exists(Record(version))) throw new GitToolException(string.Format(GitText.BuildFirst, version));
        var record = File.ReadAllText(Record(version)).Split('\n');
        var commit = record[0].Trim();
        var package = Package(version);
        var files = new[] { package, package + ".sha256" };
        if (!File.Exists(package) || Hash(package) != record[1].Trim() || File.ReadAllText(files[1]).Split(' ')[0] != record[1].Trim())
            throw new GitToolException(GitText.PackageChanged);
        git.RequireOnGitHub(commit, version);
        WaitForChecks(commit);

        var found = Find(tag);
        if (found != null && !found[1].Equals("true")) throw new GitToolException(string.Format(GitText.AlreadyPublished, version));
        if (found != null && found[2] != commit) throw new GitToolException(string.Format(GitText.DraftDiffers, tag));
        log(string.Format(GitText.Uploading, Path.GetFileName(package)));
        if (found == null)
        {
            var notes = Path.GetTempFileName();
            try
            {
                File.WriteAllText(notes, Notes(version), new UTF8Encoding(false));
                Gh("release", "create", tag, files[0], files[1], "--repo", name, "--draft", "--prerelease", "--target", commit, "--title", "YakRelay " + version, "--notes-file", notes);
            }
            finally { File.Delete(notes); }
            for (var i = 0; found == null && i < 10; i++) { if (i > 0) Thread.Sleep(2000); found = Find(tag); }
            if (found == null) throw new GitToolException(GitText.DraftMissing);
        }
        else Gh("release", "upload", tag, files[0], files[1], "--repo", name, "--clobber"); // continues an interrupted upload

        // The draft becomes visible only after GitHub reports the same bytes as this computer.
        var endpoint = "repos/" + name + "/releases/" + found[0];
        var assets = new List<string>(Lines(Gh("api", endpoint, "--jq", ".assets[]|.name+\" \"+.digest")));
        foreach (var f in files)
            if (!assets.Remove(Path.GetFileName(f) + " sha256:" + Hash(f))) throw new GitToolException(GitText.UploadDiffers);
        if (assets.Count > 0) throw new GitToolException(GitText.UploadDiffers);
        Gh("api", endpoint, "-X", "PATCH", "-F", "draft=false", "-F", "prerelease=true", "--jq", ".html_url");
        if (git.RemoteTag(tag) != commit) throw new GitToolException(GitText.PublishUnverified);
        log(string.Format(GitText.PublishDone, version) + "\nhttps://github.com/" + name + "/releases/tag/" + tag);
    }

    // ---- Everything in one action ----

    // New version, commit, build, push, publish. Running it again after a failure continues with the same version.
    public void Release(List<string> paths, string message)
    {
        git.RequireUpToDate();
        var version = git.ReadLocalVersion();
        var target = Target();
        if (paths.Count > 0 || target != version)
        {
            git.CheckSelection(paths, message, true);
            if (target != version)
            {
                StartVersion(version, target, message);
                foreach (var f in VersionFiles) if (!paths.Contains(f)) paths.Add(f);
                log(string.Format(GitText.VersionStarted, target));
            }
            git.Commit(paths, message);
        }
        Build();
        git.Push();
        Publish();
    }

    private void StartVersion(string from, string to, string message)
    {
        var changed = new Dictionary<string, string>();
        foreach (var f in VersionFiles)
        {
            var text = File.ReadAllText(Path.Combine(repo, f), new UTF8Encoding(false, true));
            if (f == "CHANGELOG.md")
            {
                var end = text.Contains("\r\n") ? "\r\n" : "\n";
                var at = text.IndexOf("## ", StringComparison.Ordinal);
                if (at < 0) throw new GitToolException(string.Format(GitText.VersionFile, f));
                var entry = new StringBuilder("## " + to + " - " + DateTime.Now.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture) + end);
                foreach (var line in Lines(message)) if (line.Trim().Length > 0) entry.Append("- ").Append(line.Trim().TrimStart('-', ' ')).Append(end);
                changed[f] = text.Insert(at, entry + end);
            }
            else
            {
                var at = text.IndexOf(from, StringComparison.Ordinal);
                if (at < 0 || text.IndexOf(from, at + 1, StringComparison.Ordinal) >= 0) throw new GitToolException(string.Format(GitText.VersionFile, f));
                changed[f] = text.Remove(at, from.Length).Insert(at, to);
            }
        }
        foreach (var f in changed) File.WriteAllText(Path.Combine(repo, f.Key), f.Value, new UTF8Encoding(false));
    }

    // The checks that already run on GitHub after every push, including the vulnerability scan.
    private void WaitForChecks(string commit)
    {
        log(GitText.WaitingChecks);
        var time = Stopwatch.StartNew();
        while (true)
        {
            var runs = Lines(Gh("api", "repos/" + name + "/actions/workflows/validate.yml/runs?head_sha=" + commit, "--jq", ".workflow_runs[]|.status+\" \"+(.conclusion//\"\")+\" \"+.html_url"));
            if (runs.Length > 0)
            {
                var latest = runs[0].Split(' ');
                if (latest[0] == "completed")
                {
                    if (latest[1] != "success") throw new GitToolException(GitText.ChecksFailed + "\n" + latest[2]);
                    log(GitText.ChecksPassed);
                    return;
                }
            }
            else if (time.Elapsed.TotalMinutes > 3) throw new GitToolException(GitText.ChecksMissing);
            if (time.Elapsed.TotalMinutes > 20) throw new GitToolException(GitText.ChecksSlow);
            Thread.Sleep(15000);
        }
    }

    // id, draft, target commit
    private string[] Find(string tag)
    {
        var rows = Lines(Gh("api", "repos/" + name + "/releases?per_page=100", "--jq", ".[]|select(.tag_name==\"" + tag + "\")|(.id|tostring)+\" \"+(.draft|tostring)+\" \"+.target_commitish"));
        if (rows.Length > 1) throw new GitToolException(string.Format(GitText.DraftDiffers, tag));
        return rows.Length == 0 ? null : rows[0].Split(' ');
    }

    private string Notes(string version)
    {
        var notes = new StringBuilder();
        var inside = false;
        foreach (var line in File.ReadAllLines(Path.Combine(repo, "CHANGELOG.md"), Encoding.UTF8))
        {
            if (line.StartsWith("## ")) { if (inside) break; inside = line.StartsWith("## " + version + " ") || line == "## " + version; }
            else if (inside) notes.Append(line).Append('\n');
        }
        if (notes.ToString().Trim().Length == 0) throw new GitToolException(string.Format(GitText.NoNotes, version));
        return notes.ToString().Trim() + "\n";
    }

    private string Package(string version) { return Path.Combine(repo, @"dist\YakRelay-" + version + "-windows-amd64.zip"); }
    private string Record(string version) { return Path.Combine(repo, @"dist\git-tool\build-" + version + ".txt"); }

    private static string Hash(string file)
    {
        if (!File.Exists(file)) throw new GitToolException(GitText.PackageChanged);
        using (var sha = SHA256.Create())
        using (var s = File.OpenRead(file)) return BitConverter.ToString(sha.ComputeHash(s)).Replace("-", "").ToLowerInvariant();
    }

    private string Gh(params string[] args)
    {
        var exe = GitEngine.FindProgram("gh.exe", @"GitHub CLI");
        if (exe == null) throw new GitToolException(GitText.GhMissing);
        return Run(exe, GitHubTimeout, null, args);
    }

    private string Run(string exe, int timeout, Action<string> eachLine, params string[] args)
    {
        var line = new StringBuilder();
        foreach (var a in args) line.Append(line.Length == 0 ? "" : " ").Append(GitEngine.Quote(a));
        var info = new ProcessStartInfo(exe, line.ToString())
        {
            WorkingDirectory = repo, UseShellExecute = false, CreateNoWindow = true, RedirectStandardInput = true,
            RedirectStandardOutput = true, RedirectStandardError = true
        };
        if (eachLine == null) info.StandardOutputEncoding = info.StandardErrorEncoding = Encoding.UTF8;
        info.EnvironmentVariables["GH_PROMPT_DISABLED"] = "1";
        info.EnvironmentVariables["GH_NO_UPDATE_NOTIFIER"] = "1";
        info.EnvironmentVariables["GH_HOST"] = "github.com";
        info.EnvironmentVariables.Remove("GH_REPO");
        var output = new StringBuilder();
        var errors = new StringBuilder();
        using (var p = new Process { StartInfo = info })
        {
            p.OutputDataReceived += delegate(object s, DataReceivedEventArgs e) { if (e.Data == null) return; lock (output) output.Append(e.Data).Append('\n'); if (eachLine != null) eachLine(e.Data); };
            p.ErrorDataReceived += delegate(object s, DataReceivedEventArgs e) { if (e.Data != null) lock (errors) errors.Append(e.Data).Append('\n'); };
            p.Start();
            p.StandardInput.Close();
            p.BeginOutputReadLine();
            p.BeginErrorReadLine();
            if (!p.WaitForExit(timeout))
            {
                // Ends only the process started here and its children.
                using (var kill = Process.Start(new ProcessStartInfo("taskkill.exe", "/T /F /PID " + p.Id) { UseShellExecute = false, CreateNoWindow = true })) kill.WaitForExit(10000);
                throw new GitToolException(string.Format(GitText.ProgramTimedOut, Path.GetFileName(exe)));
            }
            p.WaitForExit(); // reads the rest of the output
            if (p.ExitCode != 0)
            {
                var text = UploadRules.Redact((errors.ToString().Trim() + (eachLine == null ? "\n" + output.ToString().Trim() : "")).Trim());
                if (Regex.IsMatch(text, "gh auth login|HTTP 401|authentication", RegexOptions.IgnoreCase)) text = GitText.HintGh + text;
                throw new GitToolException(text.Length == 0 ? string.Format(GitText.ProgramFailed, Path.GetFileName(exe), p.ExitCode) : text);
            }
            return output.ToString();
        }
    }

    private static string[] Lines(string text) { return text.Split(new[] { '\r', '\n' }, StringSplitOptions.RemoveEmptyEntries); }
}
