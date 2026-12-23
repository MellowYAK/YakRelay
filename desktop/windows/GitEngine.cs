// Local Git operations for the YakRelay Git window. Calls only the installed git.exe,
// with the sign-in Git already uses on this computer. It never forces a push, never
// discards local changes, and never deploys the server or builds the client.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;

public sealed class GitToolException : Exception
{
    public GitToolException(string message) : base(message) { }
}

public sealed class GitResult
{
    public int Code;
    public byte[] Raw;
    public string Out;
    public string Err;
}

public enum ChangeKind { Added, Modified, Deleted, Conflict }

public sealed class FileChange
{
    public string Path;
    public ChangeKind Kind;
    public bool Untracked;
    public string Blocked; // reason, or null when the file may be uploaded
}

public sealed class CommitInfo
{
    public string Id;
    public string Date;
    public string Author;
    public string Subject;
    public string Version = "";
    public bool Local;    // not on GitHub yet
    public bool Incoming; // on GitHub, not on this computer yet
}

public sealed class RepoState
{
    public string Branch;
    public string LocalVersion;
    public string RemoteVersion;
    public string LocalCommit;
    public string RemoteCommit;
    public string FetchError; // null when GitHub was read successfully
    public string InProgress; // unfinished merge/rebase, or null
    public int Ahead;
    public int Behind;
    public List<FileChange> Files = new List<FileChange>();
    public List<CommitInfo> History = new List<CommitInfo>();
    public List<string> Conflicts = new List<string>(); // committed on both sides, cannot be combined
    public List<string> Overlaps = new List<string>();  // changed here, uncommitted, and also changed on GitHub
}

public static class UploadRules
{
    private const int MaxBytes = 5 * 1024 * 1024;
    private static readonly Regex Folder = new Regex(@"(^|/)(\.tools|\.cache|\.deploy|dist|bin|obj|logs|__pycache__|node_modules)/", RegexOptions.IgnoreCase);
    private static readonly Regex Private = new Regex(@"(^|/)(\.env(\.(?!example$)[^/]*)?|id_(rsa|dsa|ecdsa|ed25519)[^/]*|known_hosts|\.netrc|\.npmrc|\.git-credentials|management\.json|(client_)?secrets?\.[^/]+|[^/]*credentials?[^/]*\.(txt|json|ya?ml|ini|csv)|[^/]*\.local\.(json|ya?ml)|[^/]*\.(pem|key|pfx|p12|jks|keystore|ppk|kdbx|token))$", RegexOptions.IgnoreCase);
    private static readonly Regex Log = new Regex(@"\.(log|jsonl|etl|dmp)$", RegexOptions.IgnoreCase);
    private static readonly Regex Binary = new Regex(@"\.(exe|dll|pdb|msi|sys|so|dylib|a|lib|obj|o|test|pyc|class|jar|zip|7z|rar|tar|gz|tgz|xz|iso|bak|db|sqlite3?|lnk)$", RegexOptions.IgnoreCase);
    private static readonly Regex Secret = new Regex(
        @"-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----" +
        @"|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}" +
        @"|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_\-]{35}" +
        @"|\bsk-(?:ant-|proj-)?[A-Za-z0-9_\-]{24,}|\bxox[baprs]-[A-Za-z0-9\-]{10,}" +
        @"|\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}" +
        @"|https?://[^/\s:@""'<>]+:[^/\s@""'<>]{6,}@");
    private static readonly Encoding Latin1 = Encoding.GetEncoding(28591);

    public static string CheckPath(string path)
    {
        if (path.EndsWith("/")) return GitText.BlockedNested;
        if (Private.IsMatch(path)) return GitText.BlockedPrivate;
        if (Log.IsMatch(path)) return GitText.BlockedLog;
        if (Binary.IsMatch(path)) return GitText.BlockedBinary;
        if (Folder.IsMatch(path)) return GitText.BlockedFolder;
        return null;
    }

    // before is the earlier version of the file, if any. Text that was already there is not reported again.
    public static string CheckContent(byte[] data, byte[] before)
    {
        if (data.Length > MaxBytes) return GitText.BlockedLarge;
        if (Array.IndexOf(data, (byte)0) >= 0) return GitText.BlockedBinary;
        return HasNewSecret(Latin1.GetString(data), before == null ? "" : Latin1.GetString(before)) ? GitText.BlockedSecret : null;
    }

    public static bool HasNewSecret(string text, string before)
    {
        foreach (Match m in Secret.Matches(text))
            if (before.IndexOf(m.Value, StringComparison.Ordinal) < 0) return true;
        return false;
    }

    public static string Redact(string text)
    {
        return Secret.Replace(text ?? "", "[redacted]");
    }
}

public sealed class GitEngine
{
    private const string RemoteRef = "refs/remotes/origin/main";
    private const int LocalTimeout = 60000;
    private const int NetworkTimeout = 300000; // leaves time for the Git sign-in window
    private readonly string repo;
    private readonly string expectedUrl;
    private readonly Action<string> log;
    private string gitExe;

    public GitEngine(string repo, string expectedUrl, Action<string> log)
    {
        this.repo = Path.GetFullPath(repo).TrimEnd('\\', '/');
        this.expectedUrl = NormalizeUrl(expectedUrl);
        this.log = log;
    }

    // ---- State ----

    public RepoState Load(bool fetch)
    {
        ValidateRepository();
        var s = new RepoState();
        if (fetch) s.FetchError = Fetch();
        s.Branch = Branch();
        s.InProgress = Unfinished();
        s.LocalCommit = Text("rev-parse", "HEAD");
        s.RemoteCommit = RemoteCommit();
        s.LocalVersion = ReadLocalVersion();
        s.RemoteVersion = s.RemoteCommit == null ? null : VersionsOf(new List<string> { s.RemoteCommit })[s.RemoteCommit];
        s.Files = Changes();
        foreach (var f in s.Files) f.Blocked = CheckWorkingFile(f);
        if (s.RemoteCommit != null)
        {
            var counts = Text("rev-list", "--left-right", "--count", "HEAD..." + RemoteRef).Split('\t');
            s.Ahead = int.Parse(counts[0], CultureInfo.InvariantCulture);
            s.Behind = int.Parse(counts[1], CultureInfo.InvariantCulture);
            if (s.Behind > 0) s.Overlaps = Overlaps(s.Files);
            if (s.Behind > 0 && s.Ahead > 0) s.Conflicts = MergeConflicts();
        }
        s.History = History(s.RemoteCommit != null);
        return s;
    }

    public string Details(string commit)
    {
        if (!Regex.IsMatch(commit, "^[a-f0-9]{40,64}$")) throw new GitToolException(GitText.UnexpectedGit);
        return Text("show", "--stat=120", "--no-ext-diff", "--format=%H%n%an  %ad%n%n%B", "--date=iso-local", commit);
    }

    public string Diff(FileChange file)
    {
        if (file.Untracked) return GitText.NewFileNoDiff;
        var text = Text("diff", "--no-ext-diff", "--no-textconv", "--no-renames", "HEAD", "--", file.Path);
        return text.Length > 40000 ? text.Substring(0, 40000) + "\n..." : text;
    }

    // ---- Actions ----

    public void Pull()
    {
        ValidateRepository();
        RequireReady();
        RequireFetch();
        var s = Load(false);
        if (s.Behind == 0) { log(GitText.PullNothing); return; }
        if (s.Overlaps.Count > 0) throw new GitToolException(GitText.PullOverlap + List(s.Overlaps));
        if (s.Ahead == 0)
        {
            Text("merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", RemoteRef);
        }
        else
        {
            if (s.Conflicts.Count > 0) throw new GitToolException(GitText.PullConflict + List(s.Conflicts));
            if (s.Files.Exists(delegate(FileChange f) { return !f.Untracked; })) throw new GitToolException(GitText.PullCommitFirst);
            var merge = Run(LocalTimeout, null, "merge", "--no-ff", "--no-edit", "--no-autostash", RemoteRef);
            if (merge.Code != 0)
            {
                // The tracked files were clean before the merge, so aborting only undoes the merge itself.
                if (Unfinished() != null) Text("merge", "--abort");
                throw new GitToolException(GitText.PullFailed + Describe(merge));
            }
        }
        log(string.Format(GitText.PullDone, s.Behind, ReadLocalVersion()));
    }

    public void Commit(List<string> paths, string message)
    {
        ValidateRepository();
        RequireReady();
        var selected = CheckSelection(paths, message, false);
        message = message.Trim();
        var newFiles = selected.FindAll(delegate(FileChange f) { return f.Untracked; });
        var file = Path.GetTempFileName();
        var added = Path.GetTempFileName();
        var all = Path.GetTempFileName();
        try
        {
            File.WriteAllText(file, message + "\n", new UTF8Encoding(false));
            File.WriteAllBytes(added, PathList(newFiles));
            File.WriteAllBytes(all, PathList(selected));
            if (newFiles.Count > 0) Check(Run(LocalTimeout, null, "add", "--pathspec-from-file=" + added, "--pathspec-file-nul"));
            // --only commits exactly the listed files, even when something else was already staged.
            var result = Run(LocalTimeout, null, "commit", "--only", "-F", file, "--pathspec-from-file=" + all, "--pathspec-file-nul");
            if (result.Code != 0)
            {
                if (newFiles.Count > 0) Run(LocalTimeout, null, "reset", "-q", "--pathspec-from-file=" + added, "--pathspec-file-nul");
                Check(result);
            }
        }
        finally { File.Delete(file); File.Delete(added); File.Delete(all); }
        log(string.Format(GitText.CommitDone, Text("rev-parse", "--short", "HEAD"), selected.Count));
    }

    // Returns the selected changes, or explains why they may not be saved. everything also refuses changes left out.
    public List<FileChange> CheckSelection(List<string> paths, string message, bool everything)
    {
        message = (message ?? "").Trim();
        if (message.Length == 0) throw new GitToolException(GitText.MessageRequired);
        if (UploadRules.HasNewSecret(message, "")) throw new GitToolException(GitText.MessageSecret);
        var wanted = new HashSet<string>(paths, StringComparer.Ordinal);
        var changes = Changes();
        var selected = changes.FindAll(delegate(FileChange f) { return wanted.Contains(f.Path); });
        if (everything && selected.Count < changes.Count) throw new GitToolException(GitText.ReleaseNeedsAll);
        if (selected.Count == 0 && !everything) throw new GitToolException(GitText.NothingSelected);
        var blocked = new List<string>();
        foreach (var f in selected)
        {
            if (f.Kind == ChangeKind.Conflict) throw new GitToolException(GitText.UnfinishedConflict);
            var reason = CheckWorkingFile(f);
            if (reason != null) blocked.Add(f.Path + " - " + reason);
        }
        if (blocked.Count > 0) throw new GitToolException(GitText.CommitBlocked + List(blocked));
        return selected;
    }

    public void Push()
    {
        ValidateRepository();
        RequireReady();
        RequireFetch();
        RequireNotBehind();
        var head = Text("rev-parse", "HEAD");
        if (head == RemoteCommit()) { log(GitText.PushNothing); return; }
        CheckOutgoing(head);
        // The exact commit that was checked, without "+" or --force: GitHub refuses anything that would drop history.
        Check(Run(NetworkTimeout, null, "push", "--no-follow-tags", "--recurse-submodules=no", "origin", head + ":refs/heads/main"));
        RequireFetch();
        if (RemoteCommit() != head) throw new GitToolException(GitText.PushUnverified);
        log(string.Format(GitText.PushDone, head.Substring(0, 7)));
    }

    public void CommitAndPush(List<string> paths, string message)
    {
        ValidateRepository();
        RequireReady();
        RequireFetch();
        RequireNotBehind();
        Commit(paths, message);
        try { Push(); }
        catch (GitToolException e) { throw new GitToolException(GitText.CommittedNotPushed + e.Message); }
    }

    // ---- For releases (GitRelease.cs) ----

    public void RequireRepository() { ValidateRepository(); RequireReady(); }

    public void RequireUpToDate() { RequireRepository(); RequireFetch(); RequireNotBehind(); }

    // The current commit, or null while anything in the folder is not saved in it.
    public string CleanCommit() { return Changes().Count == 0 ? Text("rev-parse", "HEAD") : null; }

    // The commit a tag points to on GitHub, or null when it does not exist there.
    public string RemoteTag(string tag)
    {
        var rows = Lines(Check(Run(NetworkTimeout, null, "ls-remote", "origin", "refs/tags/" + tag, "refs/tags/" + tag + "^{}")).Out);
        return rows.Length == 0 ? null : rows[rows.Length - 1].Split('\t')[0];
    }

    public void RequireOnGitHub(string commit, string version)
    {
        RequireFetch();
        if (Run(LocalTimeout, null, "merge-base", "--is-ancestor", commit, RemoteRef).Code != 0) throw new GitToolException(GitText.PushFirst);
        if (VersionsOf(new List<string> { commit })[commit] != version) throw new GitToolException(GitText.PackageChanged);
    }

    // ---- Checks ----

    private void ValidateRepository()
    {
        var top = Text("rev-parse", "--show-toplevel").Replace('/', '\\');
        if (!string.Equals(top, repo, StringComparison.OrdinalIgnoreCase)) throw new GitToolException(GitText.WrongFolder);
        foreach (var push in new[] { false, true })
        {
            var urls = push ? Text("remote", "get-url", "--push", "--all", "origin") : Text("remote", "get-url", "--all", "origin");
            foreach (var url in Lines(urls))
                if (NormalizeUrl(url) != expectedUrl) throw new GitToolException(GitText.WrongRemote);
        }
    }

    private void RequireReady()
    {
        if (Branch() != "main") throw new GitToolException(GitText.WrongBranch);
        var unfinished = Unfinished();
        if (unfinished != null) throw new GitToolException(string.Format(GitText.InProgress, unfinished));
    }

    private void RequireFetch()
    {
        var error = Fetch();
        if (error != null) throw new GitToolException(GitText.FetchFailed + error);
        if (RemoteCommit() == null) throw new GitToolException(GitText.NoRemoteMain);
    }

    private void RequireNotBehind()
    {
        if (Text("rev-list", "--count", "HEAD.." + RemoteRef) != "0") throw new GitToolException(GitText.PushBehind);
    }

    private string CheckWorkingFile(FileChange f)
    {
        if (f.Kind == ChangeKind.Deleted || f.Kind == ChangeKind.Conflict) return null;
        var reason = UploadRules.CheckPath(f.Path);
        if (reason != null) return reason;
        try
        {
            var info = new FileInfo(Path.Combine(repo, f.Path.Replace('/', '\\')));
            if (!info.Exists) return GitText.BlockedUnreadable;
            if ((info.Attributes & FileAttributes.ReparsePoint) != 0) return GitText.BlockedLink;
            if (info.Length > 5 * 1024 * 1024) return GitText.BlockedLarge;
            var data = File.ReadAllBytes(info.FullName);
            reason = UploadRules.CheckContent(data, null);
            if (reason != GitText.BlockedSecret || f.Untracked) return reason;
            var before = Run(LocalTimeout, null, "cat-file", "blob", "HEAD:" + f.Path);
            return UploadRules.CheckContent(data, before.Code == 0 ? before.Raw : null);
        }
        catch (IOException) { return GitText.BlockedUnreadable; }
        catch (UnauthorizedAccessException) { return GitText.BlockedUnreadable; }
    }

    // Checks every commit that would be uploaded, including commits made outside this window
    // and files that a later commit removed again.
    private void CheckOutgoing(string head)
    {
        var problems = new List<string>();
        var range = RemoteRef + ".." + head;
        if (UploadRules.HasNewSecret(Text("log", "--format=%B", range), "")) problems.Add(GitText.MessageSecret);
        var seen = new HashSet<string>();
        foreach (var commit in Lines(Text("rev-list", range)))
        {
            var parts = Text("diff-tree", "-r", "-m", "--root", "--no-commit-id", "--no-renames", "--diff-filter=d", "-z", commit).Split('\0');
            for (var i = 0; i + 1 < parts.Length; i += 2)
            {
                var meta = parts[i].TrimStart(':').Split(' ');
                var path = parts[i + 1];
                if (meta.Length < 5) throw new GitToolException(GitText.UnexpectedGit);
                if (!seen.Add(meta[2] + meta[3] + path)) continue;
                var reason = UploadRules.CheckPath(path);
                if (reason == null && meta[1] == "160000") reason = GitText.BlockedNested;
                if (reason == null && meta[1] == "120000") reason = GitText.BlockedLink;
                if (reason == null && long.Parse(Text("cat-file", "-s", meta[3]), CultureInfo.InvariantCulture) > 5 * 1024 * 1024) reason = GitText.BlockedLarge;
                if (reason == null)
                {
                    var data = Check(Run(LocalTimeout, null, "cat-file", "blob", meta[3])).Raw;
                    reason = UploadRules.CheckContent(data, null);
                    if (reason == GitText.BlockedSecret && !Regex.IsMatch(meta[2], "^0+$"))
                        reason = UploadRules.CheckContent(data, Check(Run(LocalTimeout, null, "cat-file", "blob", meta[2])).Raw);
                }
                if (reason != null) problems.Add(commit.Substring(0, 7) + "  " + path + " - " + reason);
            }
        }
        if (problems.Count > 0) throw new GitToolException(GitText.PushBlocked + List(problems));
    }

    // Uncommitted or ignored local files that GitHub's version would write over.
    private List<string> Overlaps(List<FileChange> files)
    {
        var local = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        foreach (var f in files) local.Add(f.Path.TrimEnd('/'));
        var tracked = new HashSet<string>(Items(Text("ls-files", "-z")), StringComparer.OrdinalIgnoreCase);
        var found = new List<string>();
        foreach (var path in Items(Text("diff", "--name-only", "--no-renames", "-z", "HEAD..." + RemoteRef)))
        {
            var full = Path.Combine(repo, path.Replace('/', '\\'));
            if (local.Contains(path) || (!tracked.Contains(path) && File.Exists(full))) found.Add(path);
        }
        return found;
    }

    private List<string> MergeConflicts()
    {
        // Computes the merge without touching the folder or the index.
        var r = Run(LocalTimeout, null, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", "HEAD", RemoteRef);
        if (r.Code == 0) return new List<string>();
        if (r.Code != 1) Check(r);
        var items = Items(r.Out);
        items.RemoveAt(0); // tree id
        return items;
    }

    // ---- Reading ----

    private string Fetch()
    {
        try
        {
            var r = Run(NetworkTimeout, null, "fetch", "--no-tags", "--recurse-submodules=no", "origin", "+refs/heads/main:" + RemoteRef);
            return r.Code == 0 ? null : Describe(r);
        }
        catch (GitToolException e) { return e.Message; }
    }

    private string Branch()
    {
        var r = Run(LocalTimeout, null, "symbolic-ref", "--short", "-q", "HEAD");
        return r.Code == 0 ? r.Out.Trim() : "";
    }

    private string RemoteCommit()
    {
        var r = Run(LocalTimeout, null, "rev-parse", "--verify", "-q", RemoteRef);
        return r.Code == 0 ? r.Out.Trim() : null;
    }

    private string Unfinished()
    {
        var dir = Text("rev-parse", "--absolute-git-dir");
        if (File.Exists(Path.Combine(dir, "MERGE_HEAD"))) return "merge";
        if (Directory.Exists(Path.Combine(dir, "rebase-merge")) || Directory.Exists(Path.Combine(dir, "rebase-apply"))) return "rebase";
        if (File.Exists(Path.Combine(dir, "CHERRY_PICK_HEAD"))) return "cherry-pick";
        if (File.Exists(Path.Combine(dir, "REVERT_HEAD"))) return "revert";
        return null;
    }

    public string ReadLocalVersion()
    {
        var path = Path.Combine(repo, "VERSION");
        return File.Exists(path) ? File.ReadAllText(path).Trim() : "?";
    }

    private List<FileChange> Changes()
    {
        var found = new Dictionary<string, FileChange>(StringComparer.Ordinal);
        foreach (var item in Items(Text("status", "--porcelain=v1", "--untracked-files=all", "--no-renames", "-z")))
        {
            var code = item.Substring(0, 2);
            var f = new FileChange { Path = item.Substring(3), Kind = ChangeKind.Modified };
            if (code == "??") { f.Kind = ChangeKind.Added; f.Untracked = true; }
            else if (code.IndexOf('U') >= 0 || code == "AA" || code == "DD") f.Kind = ChangeKind.Conflict;
            else if (code.IndexOf('D') >= 0) f.Kind = ChangeKind.Deleted;
            else if (code[0] == 'A') f.Kind = ChangeKind.Added;
            // A file staged as deleted and then created again is listed twice; the later entry is the file on disk.
            found[f.Path] = f;
        }
        return new List<FileChange>(found.Values);
    }

    private List<CommitInfo> History(bool remote)
    {
        var args = new List<string> { "log", "--max-count=300", "--date=format-local:%Y-%m-%d %H:%M", "--format=%H%x1f%ad%x1f%an%x1f%s", "HEAD" };
        if (remote) args.Add(RemoteRef);
        var local = new HashSet<string>();
        var incoming = new HashSet<string>();
        if (remote)
        {
            local.UnionWith(Lines(Text("rev-list", RemoteRef + "..HEAD")));
            incoming.UnionWith(Lines(Text("rev-list", "HEAD.." + RemoteRef)));
        }
        var list = new List<CommitInfo>();
        var ids = new List<string>();
        foreach (var line in Lines(Text(args.ToArray())))
        {
            var p = line.Split('\x1f');
            if (p.Length < 4) continue;
            list.Add(new CommitInfo { Id = p[0], Date = p[1], Author = p[2], Subject = p[3], Local = !remote || local.Contains(p[0]), Incoming = incoming.Contains(p[0]) });
            ids.Add(p[0]);
        }
        var versions = VersionsOf(ids);
        foreach (var c in list) c.Version = versions[c.Id];
        return list;
    }

    private Dictionary<string, string> VersionsOf(List<string> commits)
    {
        // .NET may put a byte order mark before the input, depending on the console. The empty first line absorbs it.
        var input = new StringBuilder("\n");
        foreach (var id in commits) input.Append(id).Append(":VERSION\n");
        var raw = Check(Run(LocalTimeout, Encoding.ASCII.GetBytes(input.ToString()), "cat-file", "--batch")).Raw;
        var result = new Dictionary<string, string>();
        var at = Array.IndexOf(raw, (byte)'\n') + 1;
        foreach (var id in commits)
        {
            var end = Array.IndexOf(raw, (byte)'\n', at);
            if (end < 0) throw new GitToolException(GitText.UnexpectedGit);
            var header = Encoding.ASCII.GetString(raw, at, end - at).Split(' ');
            at = end + 1;
            result[id] = "";
            int size;
            if (header.Length != 3 || !int.TryParse(header[2], out size)) continue; // no VERSION file in that commit
            result[id] = Encoding.UTF8.GetString(raw, at, size).Trim('\uFEFF', ' ', '\r', '\n');
            at += size + 1;
        }
        return result;
    }

    // ---- Running git ----

    private string Text(params string[] args) { return Check(Run(LocalTimeout, null, args)).Out.TrimEnd('\r', '\n'); }

    private GitResult Check(GitResult r)
    {
        if (r.Code != 0) throw new GitToolException(Describe(r));
        return r;
    }

    private GitResult Run(int timeout, byte[] input, params string[] args)
    {
        var command = args[0];
        if (command == "fetch" || command == "push" || command == "merge" || command == "add" || command == "commit") log("> git " + command);
        var line = new StringBuilder("-c core.quotepath=false -c color.ui=false");
        foreach (var a in args) line.Append(' ').Append(Quote(a));
        var info = new ProcessStartInfo(FindGit(), line.ToString())
        {
            WorkingDirectory = repo, UseShellExecute = false, CreateNoWindow = true,
            RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true
        };
        foreach (var name in new[] { "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT" })
            info.EnvironmentVariables.Remove(name);
        info.EnvironmentVariables["GIT_TERMINAL_PROMPT"] = "0";
        info.EnvironmentVariables["GIT_LITERAL_PATHSPECS"] = "1";
        info.EnvironmentVariables["GIT_EDITOR"] = "true";
        info.EnvironmentVariables["LC_ALL"] = "C.UTF-8";
        if (command == "status" || command == "diff") info.EnvironmentVariables["GIT_OPTIONAL_LOCKS"] = "0";
        using (var p = Process.Start(info))
        {
            var output = new MemoryStream();
            var errors = new MemoryStream();
            var readOut = Reader(p.StandardOutput.BaseStream, output);
            var readErr = Reader(p.StandardError.BaseStream, errors);
            try
            {
                if (input != null) p.StandardInput.BaseStream.Write(input, 0, input.Length);
                p.StandardInput.Close();
            }
            catch (IOException) { } // git ended early; its exit code tells why
            if (!p.WaitForExit(timeout))
            {
                try { p.Kill(); } catch (InvalidOperationException) { }
                throw new GitToolException(string.Format(GitText.TimedOut, command));
            }
            readOut.Join(10000);
            readErr.Join(10000);
            var raw = output.ToArray();
            return new GitResult { Code = p.ExitCode, Raw = raw, Out = Encoding.UTF8.GetString(raw), Err = Encoding.UTF8.GetString(errors.ToArray()) };
        }
    }

    private static Thread Reader(Stream from, Stream to)
    {
        var t = new Thread(delegate() { try { from.CopyTo(to); } catch (IOException) { } catch (ObjectDisposedException) { } });
        t.IsBackground = true;
        t.Start();
        return t;
    }

    private string FindGit()
    {
        if (gitExe == null) gitExe = FindProgram("git.exe", @"Git\cmd");
        if (gitExe == null) throw new GitToolException(GitText.GitMissing);
        return gitExe;
    }

    internal static string FindProgram(string file, string folderName)
    {
        var folders = new List<string>((Environment.GetEnvironmentVariable("PATH") ?? "").Split(';'));
        folders.Add(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), folderName));
        folders.Add(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Programs", folderName));
        foreach (var folder in folders)
        {
            try
            {
                var path = Path.Combine(folder.Trim().Trim('"'), file);
                if (Path.IsPathRooted(path) && File.Exists(path)) return path;
            }
            catch (ArgumentException) { }
        }
        return null;
    }

    // Standard Windows command line quoting.
    internal static string Quote(string arg)
    {
        if (arg.Length > 0 && arg.IndexOfAny(new[] { ' ', '\t', '"' }) < 0) return arg;
        return "\"" + Regex.Replace(Regex.Replace(arg, @"(\\*)""", @"$1$1\"""), @"(\\+)$", "$1$1") + "\"";
    }

    private static string Describe(GitResult r)
    {
        var text = (r.Err.Trim() + "\n" + r.Out.Trim()).Trim();
        if (text.Length > 3000) text = text.Substring(0, 3000) + "...";
        text = UploadRules.Redact(text);
        if (Regex.IsMatch(text, "Authentication failed|could not read Username|Permission denied|403|terminal prompts disabled", RegexOptions.IgnoreCase)) return GitText.HintAuth + text;
        if (Regex.IsMatch(text, "Could not resolve host|Failed to connect|timed out|Connection was reset", RegexOptions.IgnoreCase)) return GitText.HintNetwork + text;
        if (Regex.IsMatch(text, @"index\.lock", RegexOptions.IgnoreCase)) return GitText.HintLock + text;
        if (Regex.IsMatch(text, "non-fast-forward|fetch first", RegexOptions.IgnoreCase)) return GitText.PushBehind + "\n" + text;
        return text.Length == 0 ? string.Format(GitText.ExitCode, r.Code) : text;
    }

    private static string NormalizeUrl(string url)
    {
        url = url.Trim().TrimEnd('/').ToLowerInvariant();
        return url.EndsWith(".git") ? url.Substring(0, url.Length - 4) : url;
    }

    private static byte[] PathList(List<FileChange> files)
    {
        var text = new StringBuilder();
        foreach (var f in files) text.Append(f.Path).Append('\0');
        return new UTF8Encoding(false).GetBytes(text.ToString());
    }

    private static List<string> Items(string text) { return new List<string>(text.Split(new[] { '\0' }, StringSplitOptions.RemoveEmptyEntries)); }
    private static string[] Lines(string text) { return text.Split(new[] { '\r', '\n' }, StringSplitOptions.RemoveEmptyEntries); }

    private static string List(List<string> items)
    {
        var shown = items.Count > 20 ? items.GetRange(0, 20) : items;
        return "\n" + string.Join("\n", shown.ToArray()) + (items.Count > 20 ? "\n(+" + (items.Count - 20) + ")" : "");
    }
}
