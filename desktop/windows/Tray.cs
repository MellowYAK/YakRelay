using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;
using System.Runtime.InteropServices;

[assembly: System.Reflection.AssemblyTitle("YakRelay Client")]
[assembly: System.Reflection.AssemblyProduct("YakRelay")]
// Version attributes are generated from the VERSION file by build-client-windows.ps1.

internal sealed class TrayContext : ApplicationContext
{
    private readonly NotifyIcon tray;
    private readonly Icon icon;
    private readonly System.Windows.Forms.Timer timer;
    private readonly EventWaitHandle reopen;
    private readonly EventWaitHandle leave;
    private Process child;
    private IntPtr childJob;
    private string url;
    private bool closing;
    private ToolStripMenuItem status;
    private readonly ToolStripMenuItem updateItem;
    private readonly ToolStripMenuItem autoItem;
    private readonly string clientRoot;       // null when not running from an installed release
    private readonly string autoOffFile;
    private UpdateInfo update;
    private Task<UpdateInfo> checking;
    private Task<string> installing;
    private bool askedByUser;
    private bool balloonOffersUpdate;
    private bool confirming;
    private DateTime nextCheck = DateTime.UtcNow.AddSeconds(30);

    internal TrayContext(EventWaitHandle signal, EventWaitHandle exit)
    {
        reopen = signal;
        leave = exit;
        icon = MakeIcon();
        tray = new NotifyIcon { Icon = icon, Text = "YakRelay " + Program.Version, Visible = true };
        var menu = new ContextMenuStrip();
        status = new ToolStripMenuItem("Starting local client") { Enabled = false };
        menu.Items.Add(status);
        menu.Items.Add("Open YakRelay", null, delegate { Open(); });
        menu.Items.Add("Copy dashboard address (for another browser)", null, delegate { CopyAddress(); });
        menu.Items.Add("About / release history", null, delegate { Open("about"); });
        menu.Items.Add(new ToolStripSeparator());
        updateItem = new ToolStripMenuItem("Check for updates", null, delegate { UpdateClicked(); });
        menu.Items.Add(updateItem);
        var folder = AppDomain.CurrentDomain.BaseDirectory.TrimEnd(Path.DirectorySeparatorChar);
        var expected = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "YakRelayClient");
        if (string.Equals(Path.GetDirectoryName(folder), Path.Combine(expected, "releases"), StringComparison.OrdinalIgnoreCase)) clientRoot = expected;
        autoOffFile = Path.Combine(expected, "automatic-update-check-off");
        autoItem = new ToolStripMenuItem("Check for updates automatically", null, delegate { ToggleAutomatic(); }) { Checked = !File.Exists(autoOffFile) };
        menu.Items.Add(autoItem);
        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add("Stop client and exit", null, delegate { ExitThread(); });
        tray.ContextMenuStrip = menu;
        tray.BalloonTipClicked += delegate { if (balloonOffersUpdate) UpdateClicked(); };
        tray.MouseClick += delegate(object sender, MouseEventArgs e) { if (e.Button == MouseButtons.Left) Open(); };
        timer = new System.Windows.Forms.Timer { Interval = 300 };
        timer.Tick += delegate {
            if (leave.WaitOne(0)) { ExitThread(); return; }
            if (reopen.WaitOne(0)) Open();
            if (child != null && child.HasExited) { status.Text = "Local client stopped"; url = null; }
            UpdateTick();
        };
        timer.Start();
        if (Start()) Open();
    }

    private static Icon MakeIcon()
    {
        using (var bmp = new Bitmap(32, 32))
        using (var g = Graphics.FromImage(bmp))
        using (var pen = new Pen(Color.FromArgb(16, 36, 33), 3.6f))
        {
            g.SmoothingMode = System.Drawing.Drawing2D.SmoothingMode.AntiAlias;
            g.Clear(Color.Transparent);
            using (var brush = new SolidBrush(Color.FromArgb(74, 215, 176))) g.FillEllipse(brush, 1, 1, 30, 30);
            pen.StartCap = System.Drawing.Drawing2D.LineCap.Round;
            pen.EndCap = System.Drawing.Drawing2D.LineCap.Round;
            g.DrawLines(pen, new[] { new PointF(8, 8), new PointF(16, 16), new PointF(24, 8) });
            g.DrawLine(pen, 16, 16, 16, 25);
            IntPtr h = bmp.GetHicon();
            try { using (var borrowed = Icon.FromHandle(h)) return (Icon)borrowed.Clone(); }
            finally { DestroyIcon(h); }
        }
    }
    [DllImport("user32.dll")] private static extern bool DestroyIcon(IntPtr hIcon);

    private bool Start()
    {
        try
        {
            string exe = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "yakrelay.exe");
            if (!File.Exists(exe)) throw new InvalidOperationException("Client executable missing.");
            child = new Process { StartInfo = new ProcessStartInfo(exe, "desktop") {
                UseShellExecute = false, CreateNoWindow = true,
                RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true
            }};
            childJob = CreateOwnedJob();
            child.StartInfo.EnvironmentVariables["YAKRELAY_TRAY_HANDSHAKE"] = "1";
            if (!child.Start()) throw new InvalidOperationException("Dashboard process did not start.");
            if (!AssignProcessToJobObject(childJob, child.Handle))
                throw new InvalidOperationException("Cannot contain dashboard process tree.");
            child.StandardInput.Write("Y");
            child.StandardInput.Flush();
            child.BeginErrorReadLine();
            Task<string> ready = child.StandardOutput.ReadLineAsync();
            if (!ready.Wait(10000)) throw new InvalidOperationException("Local client did not start.");
            Uri target;
            if (!Uri.TryCreate(ready.Result, UriKind.Absolute, out target) ||
                target.Scheme != "http" || target.Host != "127.0.0.1" || target.Port != 18779 ||
                target.UserInfo != "" || target.Query != "" || target.Fragment != "" ||
                !System.Text.RegularExpressions.Regex.IsMatch(target.AbsolutePath, @"^/local/[A-Za-z0-9_-]{43}/$"))
                throw new InvalidOperationException("Local client did not return a valid dashboard address.");
            if (child.HasExited) throw new InvalidOperationException("Local client exited.");
            url = target.AbsoluteUri;
            status.Text = "Local dashboard running";
            tray.Text = "YakRelay " + Program.Version + " - running";
            return true;
        }
        catch (Exception ex)
        {
            StopOwned();
            status.Text = "Local client unavailable";
            MessageBox.Show("YakRelay dashboard startup failed: " + ex.Message + "\nNo unrelated process was stopped.", "YakRelay", MessageBoxButtons.OK, MessageBoxIcon.Warning);
            return false;
        }
    }

    private bool Ready()
    {
        if (closing) return false;
        if (url == null && (child == null || child.HasExited)) { if (!StopOwned() || !Start()) return false; }
        return url != null;
    }

    // ---- Updates: checking is automatic, installing always needs a click ----

    private void UpdateTick()
    {
        if (installing != null) {
            if (!installing.IsCompleted) return;
            var done = installing;
            installing = null;
            if (done.IsFaulted) {
                ShowUpdateItem();
                MessageBox.Show("The update was not installed: " + done.Exception.GetBaseException().Message + "\nThis version keeps running.", "YakRelay", MessageBoxButtons.OK, MessageBoxIcon.Warning);
                return;
            }
            Program.StartAfterExit = done.Result;
            ExitThread();
            return;
        }
        if (checking != null) {
            if (!checking.IsCompleted) return;
            var done = checking;
            checking = null;
            var byUser = askedByUser;
            askedByUser = false;
            if (done.IsFaulted) {
                var reason = done.Exception.GetBaseException().Message; // an automatic check stays silent and tries again later
                ShowUpdateItem();
                if (byUser) MessageBox.Show("Could not check for updates: " + reason, "YakRelay");
                return;
            }
            var before = update;
            update = done.Result;
            ShowUpdateItem();
            if (byUser) {
                if (update != null) InstallUpdate();
                else MessageBox.Show("YakRelay " + Program.Version + " is the latest version.", "YakRelay");
            }
            else if (update != null && (before == null || before.Version != update.Version)) {
                balloonOffersUpdate = true;
                tray.ShowBalloonTip(10000, "YakRelay " + update.Version + " is available", "Click here to install it, or use the tray menu.", ToolTipIcon.Info);
            }
            return;
        }
        if (autoItem.Checked && DateTime.UtcNow >= nextCheck) StartCheck(false);
    }

    private void StartCheck(bool byUser)
    {
        askedByUser = byUser;
        nextCheck = DateTime.UtcNow.AddHours(6);
        updateItem.Enabled = false;
        updateItem.Text = "Checking for updates";
        checking = Task.Factory.StartNew(delegate { return Updater.Check(Program.Version); });
    }

    private void ShowUpdateItem()
    {
        updateItem.Enabled = true;
        updateItem.Text = update == null ? "Check for updates" : "Install YakRelay " + update.Version;
    }

    private void UpdateClicked()
    {
        if (checking != null || installing != null || confirming) return;
        if (update != null) InstallUpdate(); else StartCheck(true);
    }

    private void InstallUpdate()
    {
        if (clientRoot == null) { // a copy that was not installed; the owner decides where to put the new one
            try { Process.Start(new ProcessStartInfo(Updater.ReleasesPage) { UseShellExecute = true }); }
            catch (System.ComponentModel.Win32Exception) { MessageBox.Show("Could not open the default browser.", "YakRelay"); }
            return;
        }
        var chosen = update;
        confirming = true;
        var answer = MessageBox.Show("Install YakRelay " + chosen.Version + " and restart?\nActive connections stop and you may need to sign in again. Version " + Program.Version + " stays on this computer.",
            "YakRelay", MessageBoxButtons.YesNo, MessageBoxIcon.Question);
        confirming = false;
        if (answer != DialogResult.Yes || closing) return;
        updateItem.Enabled = false;
        updateItem.Text = "Installing YakRelay " + chosen.Version;
        installing = Task.Factory.StartNew(delegate { return Updater.Install(chosen, clientRoot); });
    }

    private void ToggleAutomatic()
    {
        try {
            if (autoItem.Checked) { Directory.CreateDirectory(Path.GetDirectoryName(autoOffFile)); File.WriteAllText(autoOffFile, ""); }
            else { File.Delete(autoOffFile); nextCheck = DateTime.UtcNow; }
            autoItem.Checked = !autoItem.Checked;
        }
        catch (IOException) { MessageBox.Show("The setting could not be saved.", "YakRelay"); }
        catch (UnauthorizedAccessException) { MessageBox.Show("The setting could not be saved.", "YakRelay"); }
    }

    // The address contains this session's local access key. It works in any browser
    // on this computer until the client stops.
    private void CopyAddress()
    {
        if (!Ready()) return;
        try {
            Clipboard.SetDataObject(url, true, 5, 100);
            balloonOffersUpdate = false;
            tray.ShowBalloonTip(4000, "YakRelay", "Dashboard address copied. Paste it into any browser on this computer. Do not share it.", ToolTipIcon.Info);
        }
        catch (ExternalException) { MessageBox.Show("The clipboard is in use by another program. Try again.", "YakRelay"); }
    }

    private void Open(string suffix = "")
    {
        if (!Ready()) return;
        try { Process.Start(new ProcessStartInfo(url + suffix) { UseShellExecute = true }); }
        catch { MessageBox.Show("Could not open the default browser.", "YakRelay"); }
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct JobBasic {
        public long PerProcess, PerJob;
        public uint Flags;
        public UIntPtr MinWS, MaxWS;
        public uint Active;
        public UIntPtr Affinity;
        public uint Priority, Scheduling;
    }
    [StructLayout(LayoutKind.Sequential)]
    private struct JobExtended {
        public JobBasic Basic;
        public ulong ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes;
        public UIntPtr ProcessMemory, JobMemory, PeakProcess, PeakJob;
    }
    [StructLayout(LayoutKind.Sequential)]
    private struct JobAccounting {
        public long UserTime, KernelTime, PeriodUser, PeriodKernel;
        public uint PageFaults, TotalProcesses, ActiveProcesses, TerminatedProcesses;
    }
    [DllImport("kernel32.dll", SetLastError=true)] private static extern IntPtr CreateJobObject(IntPtr attributes, string name);
    [DllImport("kernel32.dll", SetLastError=true)] private static extern bool SetInformationJobObject(IntPtr job, int infoClass, ref JobExtended info, uint size);
    [DllImport("kernel32.dll", SetLastError=true)] private static extern bool AssignProcessToJobObject(IntPtr job, IntPtr process);
    [DllImport("kernel32.dll", SetLastError=true)] private static extern bool QueryInformationJobObject(IntPtr job, int infoClass, out JobAccounting info, uint size, IntPtr returned);
    [DllImport("kernel32.dll", SetLastError=true)] private static extern bool TerminateJobObject(IntPtr job, uint code);
    [DllImport("kernel32.dll")] private static extern bool CloseHandle(IntPtr handle);

    private static IntPtr CreateOwnedJob()
    {
        IntPtr job = CreateJobObject(IntPtr.Zero, null);
        if (job == IntPtr.Zero) throw new InvalidOperationException("Cannot create dashboard lifetime container.");
        var info = new JobExtended();
        info.Basic.Flags = 0x2000; // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        if (!SetInformationJobObject(job, 9, ref info, (uint)Marshal.SizeOf(typeof(JobExtended)))) {
            CloseHandle(job);
            throw new InvalidOperationException("Cannot configure dashboard lifetime container.");
        }
        return job;
    }

    private static bool WaitEmpty(IntPtr job, int milliseconds)
    {
        var deadline = Stopwatch.StartNew();
        do {
            JobAccounting a;
            if (!QueryInformationJobObject(job, 1, out a, (uint)Marshal.SizeOf(typeof(JobAccounting)), IntPtr.Zero)) return false;
            if (a.ActiveProcesses == 0) return true;
            Thread.Sleep(25);
        } while (deadline.ElapsedMilliseconds < milliseconds);
        return false;
    }

    private bool StopOwned()
    {
        var p = child;
        var job = childJob;
        child = null;
        childJob = IntPtr.Zero;
        url = null;
        bool complete = true;
        try {
            if (p != null) {
                try { p.StandardInput.Close(); } catch { }
                try { if (!p.HasExited) p.WaitForExit(7000); } catch { }
            }
            if (job != IntPtr.Zero && !WaitEmpty(job, 200)) {
                TerminateJobObject(job, 1);
                complete = WaitEmpty(job, 3000);
            }
            // A failed assignment never passed the startup handshake.
            // Stop only the exact Process object created by this tray.
            if (p != null) {
                try {
                    if (!p.HasExited) { p.Kill(); complete = p.WaitForExit(3000) && complete; }
                } catch (InvalidOperationException) { /* process never started */ }
            }
        } catch { complete = false; }
        finally {
            if (job != IntPtr.Zero) CloseHandle(job);
            if (p != null) p.Dispose();
        }
        return complete;
    }

    protected override void ExitThreadCore()
    {
        if (closing) return;
        closing = true;
        timer.Stop();
        tray.Visible = false;
        StopOwned();
        tray.Dispose(); icon.Dispose(); timer.Dispose();
        base.ExitThreadCore();
    }
}

internal static class Program
{
    internal static readonly string Version = Application.ProductVersion;
    internal static string StartAfterExit; // the updated tray program, started once this one has released its lock

    // Another version holds the single-instance lock. Without this, opening an
    // updated client would only show the old one again.
    private static bool Replace(Mutex mutex, EventWaitHandle signal, EventWaitHandle leave)
    {
        string own = Application.ExecutablePath;
        string root = Path.GetDirectoryName(Path.GetDirectoryName(own)) + Path.DirectorySeparatorChar;
        int session = Process.GetCurrentProcess().SessionId;
        Process other = null;
        string running = null;
        foreach (var p in Process.GetProcessesByName("YakRelayTray")) {
            try {
                string path = p.MainModule.FileName;
                if (p.SessionId != session || !path.StartsWith(root, StringComparison.OrdinalIgnoreCase) ||
                    string.Equals(path, own, StringComparison.OrdinalIgnoreCase)) continue;
                other = p;
                running = Path.GetFileName(Path.GetDirectoryName(path));
                break;
            } catch (System.ComponentModel.Win32Exception) { } catch (InvalidOperationException) { }
        }
        if (other == null) { signal.Set(); return false; }
        if (MessageBox.Show("YakRelay " + running + " is still running. Close it and start " + Version + "?\nActive connections stop and you may need to sign in again.",
            "YakRelay", MessageBoxButtons.YesNo, MessageBoxIcon.Question) != DialogResult.Yes) { signal.Set(); return false; }
        leave.Set();
        if (Acquire(mutex, 12000)) { leave.Reset(); return true; }
        leave.Reset();
        // Versions before dev.44 do not listen for this request. Ending the tray also
        // ends its dashboard, which is bound to it by a kill-on-close job.
        try { if (!other.HasExited) other.Kill(); }
        catch (System.ComponentModel.Win32Exception) { } catch (InvalidOperationException) { }
        if (Acquire(mutex, 5000)) return true;
        MessageBox.Show("The running version did not close. Use Stop client and exit in its tray menu, then open YakRelay again.", "YakRelay");
        return false;
    }
    private static bool Acquire(Mutex mutex, int milliseconds)
    {
        try { return mutex.WaitOne(milliseconds); }
        catch (AbandonedMutexException) { return true; }
    }

    [STAThread] private static void Main()
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        bool created;
        using (var mutex = new Mutex(true, "Local\\YakRelay.Desktop.v1", out created))
        using (var signal = new EventWaitHandle(false, EventResetMode.AutoReset, "Local\\YakRelay.Desktop.Open.v1"))
        using (var leave = new EventWaitHandle(false, EventResetMode.AutoReset, "Local\\YakRelay.Desktop.Exit.v1"))
        {
            if (!created && !Replace(mutex, signal, leave)) return;
            try { Application.Run(new TrayContext(signal, leave)); }
            finally { mutex.ReleaseMutex(); }
        }
        if (StartAfterExit != null) {
            try { Process.Start(new ProcessStartInfo(StartAfterExit) { UseShellExecute = false, WorkingDirectory = Path.GetDirectoryName(StartAfterExit) }); }
            catch (System.ComponentModel.Win32Exception) { MessageBox.Show("YakRelay was updated. Open it from the desktop shortcut.", "YakRelay"); }
        }
    }
}
