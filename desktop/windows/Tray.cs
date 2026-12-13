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
[assembly: System.Reflection.AssemblyVersion("0.1.0.13")]

internal sealed class TrayContext : ApplicationContext
{
    private readonly NotifyIcon tray;
    private readonly Icon icon;
    private readonly System.Windows.Forms.Timer timer;
    private readonly EventWaitHandle reopen;
    private Process child;
    private string url;
    private bool closing;
    private ToolStripMenuItem status;

    internal TrayContext(EventWaitHandle signal)
    {
        reopen = signal;
        icon = MakeIcon();
        tray = new NotifyIcon { Icon = icon, Text = "YakRelay 0.1.0-dev.16", Visible = true };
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
        Start();
        Open();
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

    private void Start()
    {
        try
        {
            string exe = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "yakrelay.exe");
            if (!File.Exists(exe)) throw new InvalidOperationException("Client executable missing.");
            child = new Process { StartInfo = new ProcessStartInfo(exe, "desktop") {
                UseShellExecute = false, CreateNoWindow = true,
                RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true
            }};
            child.Start();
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
            tray.Text = "YakRelay 0.1.0-dev.16 - running";
        }
        catch (Exception)
        {
            StopOwned();
            status.Text = "Local client unavailable";
            MessageBox.Show("YakRelay could not start its local dashboard. Port 18779 may be in use. No external service was stopped.", "YakRelay", MessageBoxButtons.OK, MessageBoxIcon.Warning);
        }
    }

    private void Open(string suffix = "")
    {
        if (closing) return;
        if (url == null && (child == null || child.HasExited)) { StopOwned(); Start(); }
        if (url == null) return;
        try { Process.Start(new ProcessStartInfo(url + suffix) { UseShellExecute = true }); }
        catch { MessageBox.Show("Could not open the default browser.", "YakRelay"); }
    }

    private void StopOwned()
    {
        var p = child;
        child = null;
        url = null;
        if (p == null) return;
        try {
            if (!p.HasExited) {
                try { p.StandardInput.Close(); } catch { }
                if (!p.WaitForExit(5000)) {
                    // Only the Process object created here. Never search by name or port.
                    if (!p.HasExited) p.Kill();
                    p.WaitForExit(3000);
                }
            }
        } catch { } finally { p.Dispose(); }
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
