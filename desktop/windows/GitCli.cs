// Command line for the same Git engine as the window. See docs/GIT_TOOL_HE.md.
// Never asks questions, so scripts and agents can run it. Exit codes: 0 done, 1 refused or failed, 2 wrong usage.
using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;

[assembly: System.Reflection.AssemblyTitle("YakRelay Git command line")]
[assembly: System.Reflection.AssemblyProduct("YakRelay")]

internal static class GitCli
{
    private const string RepositoryUrl = "https://github.com/MellowYAK/YakRelay";

    private sealed class UsageException : Exception { }

    private static int Main(string[] args)
    {
        Console.OutputEncoding = new UTF8Encoding(false);
        try
        {
            if (args.Length < 2) throw new UsageException();
            var engine = new GitEngine(args[0], RepositoryUrl, Console.WriteLine);
            var releases = new ReleaseEngine(args[0], RepositoryUrl, engine, Console.WriteLine);
            var rest = new List<string>(args).GetRange(2, args.Length - 2);
            switch (args[1])
            {
                case "status": None(rest); return Status(engine);
                case "history": return History(engine, rest);
                case "pull": return Pull(engine, rest);
                case "push": None(rest); engine.Push(); return 0;
                case "commit": Commit(engine, rest, false); return 0;
                case "commit-push": Commit(engine, rest, true); return 0;
                case "build": None(rest); releases.Build(); return 0;
                case "publish": None(rest); releases.Publish(); return 0;
                case "release": Release(engine, releases, rest); return 0;
                case "help": Console.WriteLine(GitText.CliUsage); return 0;
                default: throw new UsageException();
            }
        }
        catch (UsageException) { Console.Error.WriteLine(GitText.CliUsage); return 2; }
        catch (GitToolException e) { Console.Error.WriteLine("ERROR: " + UploadRules.Redact(e.Message)); return 1; }
        catch (IOException e) { Console.Error.WriteLine("ERROR: " + e.Message); return 1; }
        catch (UnauthorizedAccessException e) { Console.Error.WriteLine("ERROR: " + e.Message); return 1; }
    }

    private static void None(List<string> args) { if (args.Count > 0) throw new UsageException(); }

    // Field names are stable, so scripts can read them.
    private static int Status(GitEngine engine)
    {
        var s = engine.Load(true);
        Console.WriteLine("branch: " + s.Branch);
        Console.WriteLine("local: " + s.LocalVersion + " " + s.LocalCommit);
        Console.WriteLine("github: " + s.RemoteVersion + " " + s.RemoteCommit + (s.FetchError == null ? "" : " (last known)"));
        Console.WriteLine("ahead: " + s.Ahead);
        Console.WriteLine("behind: " + s.Behind);
        if (s.InProgress != null) Console.WriteLine("unfinished: " + s.InProgress);
        foreach (var f in s.Files) Console.WriteLine(f.Kind.ToString().ToLowerInvariant() + ": " + f.Path + (f.Blocked == null ? "" : "  [blocked: " + f.Blocked + "]"));
        foreach (var c in s.History) if (c.Local) Console.WriteLine("pending: " + c.Id.Substring(0, 7) + " " + c.Subject);
        foreach (var p in s.Conflicts) Console.WriteLine("merge-conflict: " + p);
        foreach (var p in s.Overlaps) Console.WriteLine("would-overwrite: " + p);
        if (s.FetchError == null) return 0;
        Console.Error.WriteLine("ERROR: " + s.FetchError);
        return 1;
    }

    private static int History(GitEngine engine, List<string> args)
    {
        var count = 20;
        if (args.Count > 1 || (args.Count == 1 && (!int.TryParse(args[0], NumberStyles.None, CultureInfo.InvariantCulture, out count) || count == 0))) throw new UsageException();
        var s = engine.Load(true);
        foreach (var c in s.History.GetRange(0, Math.Min(count, s.History.Count)))
            Console.WriteLine(c.Id.Substring(0, 7) + "  " + c.Date + "  " + c.Version + "  " + (c.Local ? "local" : c.Incoming ? "github" : "both") + "  " + c.Subject);
        if (s.FetchError == null) return 0;
        Console.Error.WriteLine("ERROR: " + s.FetchError);
        return 1;
    }

    private static int Pull(GitEngine engine, List<string> args)
    {
        var merge = args.Count == 1 && args[0] == "--merge";
        if (args.Count > 0 && !merge) throw new UsageException();
        var s = engine.Load(true);
        // The window asks before combining both sides; here the caller has to say so.
        if (s.Ahead > 0 && s.Behind > 0 && s.Conflicts.Count == 0 && !merge) throw new GitToolException(GitText.CliNeedsMerge);
        engine.Pull();
        return 0;
    }

    // Includes every changed file, so the package matches the saved code. A forbidden file stops the release.
    private static void Release(GitEngine engine, ReleaseEngine releases, List<string> args)
    {
        if (args.Count != 2 || (args[0] != "-m" && args[0] != "-F")) throw new UsageException();
        var message = args[0] == "-m" ? args[1] : File.ReadAllText(args[1]);
        var paths = new List<string>();
        foreach (var f in engine.Load(false).Files) paths.Add(f.Path);
        releases.Release(paths, message);
    }

    private static void Commit(GitEngine engine, List<string> args, bool push)
    {
        string message = null;
        var all = false;
        var paths = new List<string>();
        for (var i = 0; i < args.Count; i++)
        {
            if (args[i] == "--all") all = true;
            else if (args[i] == "-m" || args[i] == "-F")
            {
                if (message != null || i + 1 >= args.Count) throw new UsageException();
                message = args[i] == "-m" ? args[i + 1] : File.ReadAllText(args[i + 1]);
                i++;
            }
            else if (args[i] == "--") { paths.AddRange(args.GetRange(i + 1, args.Count - i - 1)); break; }
            else if (args[i].StartsWith("-")) throw new UsageException();
            else paths.Add(args[i]);
        }
        if (message == null || all == (paths.Count > 0)) throw new UsageException();
        var changed = engine.Load(false).Files;
        if (all)
        {
            // Like the window, which leaves forbidden files unticked.
            foreach (var f in changed)
                if (f.Blocked == null) paths.Add(f.Path);
                else Console.WriteLine("skipped: " + f.Path + "  [blocked: " + f.Blocked + "]");
        }
        else
        {
            for (var i = 0; i < paths.Count; i++)
            {
                var path = paths[i].Replace('\\', '/');
                if (path.StartsWith("./")) path = path.Substring(2);
                paths[i] = path;
                if (!changed.Exists(delegate(FileChange f) { return f.Path == path; })) throw new GitToolException(string.Format(GitText.CliNotChanged, path));
            }
        }
        if (push) engine.CommitAndPush(paths, message);
        else engine.Commit(paths, message);
    }
}
