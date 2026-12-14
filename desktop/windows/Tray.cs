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
[assembly: System.Reflection.AssemblyVersion("0.1.0.34")]

internal sealed class TrayContext : ApplicationContext
{
    private readonly NotifyIcon tray;
    private readonly Icon icon;
    private readonly System.Windows.Forms.Timer timer;
    private readonly EventWaitHandle reopen;
    private Process child;
    private IntPtr childJob;
    private string url;
    private bool closing;
    private ToolStripMenuItem status;

    internal TrayContext(EventWaitHandle signal)
    {
        reopen = signal;
        icon = MakeIcon();
        tray = new NotifyIcon { Icon = icon, Text = "YakRelay 0.1.0-dev.36", Visible = true };
        var menu = new ContextMenuStrip();
        status = new ToolStripMenuItem("Starting local client") { Enabled = false };
        menu.Items.Add(status);
        menu.Items.Add("Open YakRelay", null, delegate { Open(); });
        menu.Items.Add("About / release history", null, delegate { Open("about"); });
        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add("Stop client and exit", null, delegate { ExitThread(); });
        tray.ContextMenuStrip = menu;
        tray.MouseClick += delegate(object sender, MouseEventArgs e) { if (e.Button == MouseButtons.Left) Open(); };
        timer = new System.Windows.Forms.Timer { Interval = 300 };
        timer.Tick += delegate {
            if (reopen.WaitOne(0)) Open();
            if (child != null && child.HasExited) { status.Text = "Local client stopped"; url = null; }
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
            tray.Text = "YakRelay 0.1.0-dev.36 - running";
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

    private void Open(string suffix = "")
    {
        if (closing) return;
        if (url == null && (child == null || child.HasExited)) { if (!StopOwned() || !Start()) return; }
        if (url == null) return;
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
    [STAThread] private static void Main()
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        bool created;
        using (var mutex = new Mutex(true, "Local\\YakRelay.Desktop.v1", out created))
        using (var signal = new EventWaitHandle(false, EventResetMode.AutoReset, "Local\\YakRelay.Desktop.Open.v1"))
        {
            if (!created) { signal.Set(); return; }
            try { Application.Run(new TrayContext(signal)); }
            finally { mutex.ReleaseMutex(); }
        }
    }
}
