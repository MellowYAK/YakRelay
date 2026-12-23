// Finds, downloads and installs newer YakRelay versions from this project's GitHub releases.
// See docs/WINDOWS_CLIENT.md. Trust is the HTTPS connection to GitHub, the SHA-256 GitHub reports for the
// file, and the package's own checksum list. Packages are not signed, so nothing is installed without a click.
using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.IO.Compression;
using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;

public sealed class UpdateInfo
{
    public string Version;
    public string Url;
    public string Sha256;
    public long Size;
}

public static class Updater
{
    public const string ReleasesPage = "https://github.com/MellowYAK/YakRelay/releases";
    private const string Api = "https://api.github.com/repos/MellowYAK/YakRelay/releases?per_page=30";
    private const long MaxPackage = 100L * 1024 * 1024;
    private const long MaxUnpacked = 300L * 1024 * 1024;

    // The newest published version above the given one, or null.
    public static UpdateInfo Check(string current)
    {
        string text;
        using (var body = new MemoryStream())
        {
            Get(Api, body, 4L * 1024 * 1024);
            text = Encoding.UTF8.GetString(body.ToArray());
        }
        return Pick(text, current);
    }

    public static UpdateInfo Pick(string json, string current)
    {
        UpdateInfo best = null;
        var releases = new JavaScriptSerializer { MaxJsonLength = 8 * 1024 * 1024 }.DeserializeObject(json) as object[];
        if (releases == null) throw new InvalidOperationException("GitHub returned an unexpected answer.");
        foreach (var entry in releases)
        {
            var release = entry as Dictionary<string, object>;
            if (release == null || !false.Equals(Value(release, "draft"))) continue;
            var tag = Value(release, "tag_name") as string;
            if (tag == null || !tag.StartsWith("v", StringComparison.Ordinal)) continue;
            var version = tag.Substring(1);
            if (Parse(version) == null || Compare(version, current) <= 0 || (best != null && Compare(version, best.Version) <= 0)) continue;
            var name = "YakRelay-" + version + "-windows-amd64.zip";
            foreach (var item in (Value(release, "assets") as IEnumerable) ?? new object[0])
            {
                var asset = item as Dictionary<string, object>;
                if (asset == null || (Value(asset, "name") as string) != name) continue;
                var digest = Value(asset, "digest") as string;
                var size = Convert.ToInt64(Value(asset, "size"), CultureInfo.InvariantCulture);
                if (digest == null || !Regex.IsMatch(digest, "^sha256:[a-f0-9]{64}$") || size <= 0 || size > MaxPackage) continue;
                // The address is built here, not taken from the answer.
                best = new UpdateInfo { Version = version, Sha256 = digest.Substring(7), Size = size, Url = ReleasesPage + "/download/" + tag + "/" + name };
            }
        }
        return best;
    }

    // Downloads and unpacks into a new folder under work, after the size and SHA-256 match.
    public static string Fetch(UpdateInfo update, string work)
    {
        var folder = Path.Combine(work, "update-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(folder);
        try
        {
            var zip = Path.Combine(folder, "package.zip");
            using (var file = new FileStream(zip, FileMode.CreateNew)) Get(update.Url, file, update.Size);
            string hash;
            using (var sha = SHA256.Create())
            using (var file = File.OpenRead(zip)) hash = BitConverter.ToString(sha.ComputeHash(file)).Replace("-", "").ToLowerInvariant();
            if (new FileInfo(zip).Length != update.Size || hash != update.Sha256) throw new InvalidOperationException("The download does not match the published SHA-256.");
            var package = Path.Combine(folder, "package");
            Directory.CreateDirectory(package);
            long total = 0;
            using (var archive = ZipFile.OpenRead(zip))
                foreach (var entry in archive.Entries)
                {
                    total += entry.Length;
                    if (!Regex.IsMatch(entry.FullName, @"^[A-Za-z0-9][A-Za-z0-9_.-]*$") || total > MaxUnpacked) throw new InvalidOperationException("Unexpected package contents.");
                    entry.ExtractToFile(Path.Combine(package, entry.FullName), false);
                }
            if (File.ReadAllText(Path.Combine(package, "VERSION")).Trim() != update.Version) throw new InvalidOperationException("The package contains a different version.");
            return folder;
        }
        catch { Remove(folder); throw; }
    }

    // Runs the package's own installer, which checks every file and keeps earlier versions. Returns the new tray program.
    public static string Install(UpdateInfo update, string clientRoot)
    {
        var folder = Fetch(update, clientRoot);
        try
        {
            var shell = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.System), @"WindowsPowerShell\v1.0\powershell.exe");
            var package = Path.Combine(folder, "package");
            var info = new ProcessStartInfo(shell, "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"" + Path.Combine(package, "install-client.ps1") + "\"")
            { UseShellExecute = false, CreateNoWindow = true, RedirectStandardError = true, WorkingDirectory = package };
            using (var p = Process.Start(info))
            {
                var errors = p.StandardError.ReadToEndAsync();
                if (!p.WaitForExit(120000)) { p.Kill(); throw new InvalidOperationException("The installer did not finish."); }
                if (p.ExitCode != 0) throw new InvalidOperationException("The installer stopped: " + errors.Result.Trim());
            }
            var exe = Path.Combine(clientRoot, "releases", update.Version, "YakRelayTray.exe");
            if (!File.Exists(exe) || FileVersionInfo.GetVersionInfo(exe).ProductVersion != update.Version) throw new InvalidOperationException("The new version was not installed.");
            return exe;
        }
        finally { Remove(folder); }
    }

    public static int Compare(string a, string b)
    {
        var x = Parse(a);
        var y = Parse(b);
        if (x == null || y == null) throw new InvalidOperationException("Unknown version format.");
        for (var i = 0; i < x.Length; i++) if (x[i] != y[i]) return x[i].CompareTo(y[i]);
        return 0;
    }

    private static int[] Parse(string version)
    {
        var m = Regex.Match(version ?? "", @"^(\d{1,6})\.(\d{1,6})\.(\d{1,6})(?:-dev\.(\d{1,6}))?$");
        if (!m.Success) return null;
        var parts = new int[4];
        for (var i = 0; i < 3; i++) parts[i] = int.Parse(m.Groups[i + 1].Value, CultureInfo.InvariantCulture);
        parts[3] = m.Groups[4].Success ? int.Parse(m.Groups[4].Value, CultureInfo.InvariantCulture) : int.MaxValue; // a final version follows its dev versions
        return parts;
    }

    private static object Value(Dictionary<string, object> from, string key)
    {
        object value;
        return from.TryGetValue(key, out value) ? value : null;
    }

    private static void Get(string url, Stream to, long limit)
    {
        ServicePointManager.SecurityProtocol = (SecurityProtocolType)3072; // TLS 1.2, not the older .NET default
        var request = (HttpWebRequest)WebRequest.Create(url);
        request.UserAgent = "YakRelay-Updater";
        request.Timeout = 30000;
        request.ReadWriteTimeout = 30000;
        using (var response = (HttpWebResponse)request.GetResponse())
        {
            if (response.StatusCode != HttpStatusCode.OK || response.ResponseUri.Scheme != "https") throw new InvalidOperationException("GitHub returned an unexpected answer.");
            using (var from = response.GetResponseStream())
            {
                var buffer = new byte[81920];
                long total = 0;
                int read;
                while ((read = from.Read(buffer, 0, buffer.Length)) > 0)
                {
                    total += read;
                    if (total > limit) throw new InvalidOperationException("The download is larger than expected.");
                    to.Write(buffer, 0, read);
                }
            }
        }
    }

    // Only ever called with the folder created by Fetch.
    private static void Remove(string folder)
    {
        try { Directory.Delete(folder, true); }
        catch (IOException) { } catch (UnauthorizedAccessException) { }
    }
}
