// The YakRelay Git window. See docs/GIT_TOOL_HE.md. Git work is in GitEngine.cs, text in GitText.cs.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Windows.Forms;

[assembly: System.Reflection.AssemblyTitle("YakRelay Git")]
[assembly: System.Reflection.AssemblyProduct("YakRelay")]

internal sealed class GitWindow : Form
{
    internal const string RepositoryUrl = "https://github.com/MellowYAK/YakRelay";
    private static readonly Color Dark = Color.FromArgb(23, 41, 52);
    private static readonly Color Green = Color.FromArgb(0, 110, 96);
    private static readonly Color Amber = Color.FromArgb(156, 90, 0);
    private static readonly Color Red = Color.FromArgb(170, 32, 32);

    private readonly GitEngine engine;
    private readonly ReleaseEngine releases;
    private readonly string logFile;
    private readonly HashSet<string> skipped = new HashSet<string>(); // files the owner unticked
    private RepoState state;
    private bool busy;
    private bool filling;
    private bool keepTicks; // a double click on a row must not change its box

    private readonly Label localVersion = Cell(true), remoteVersion = Cell(true), localCommit = Cell(false), remoteCommit = Cell(false);
    private readonly Label status = new Label { Dock = DockStyle.Fill, AutoSize = true, ForeColor = Color.White, BackColor = Dark, Padding = new Padding(10, 8, 10, 8), Margin = new Padding(0, 8, 0, 8) };
    private readonly TabControl tabs = new TabControl { Dock = DockStyle.Fill, RightToLeftLayout = true };
    private readonly TabPage filesTab = new TabPage(), pendingTab = new TabPage(), historyTab = new TabPage(GitText.TabHistory);
    private readonly ListView files = MakeList(), pending = MakeList(), history = MakeList();
    private readonly TextBox message = new TextBox { Multiline = true, Dock = DockStyle.Fill, ScrollBars = ScrollBars.Vertical, AcceptsReturn = true };
    private readonly TextBox output = new TextBox { Multiline = true, Dock = DockStyle.Fill, ScrollBars = ScrollBars.Vertical, ReadOnly = true, BackColor = Dark, ForeColor = Color.FromArgb(220, 239, 240) };
    private readonly Button refresh, pull, commit, push, commitPush, build, publish, release;

    internal GitWindow(string repo, string logFile)
    {
        this.logFile = logFile;
        engine = new GitEngine(repo, RepositoryUrl, Log);
        releases = new ReleaseEngine(repo, RepositoryUrl, engine, Log);
        Text = GitText.Title;
        Font = new Font("Segoe UI", 10f);
        AutoScaleMode = AutoScaleMode.Dpi;
        AutoScaleDimensions = new SizeF(96f, 96f);
        RightToLeft = RightToLeft.Yes;
        RightToLeftLayout = true;
        BackColor = Color.FromArgb(244, 246, 248);
        ClientSize = new Size(980, 800);
        MinimumSize = new Size(780, 620);
        StartPosition = FormStartPosition.CenterScreen;

        refresh = MakeButton(GitText.BtnRefresh, Dark, delegate { Reload(); });
        pull = MakeButton("Pull", Dark, delegate { DoPull(); });
        commit = MakeButton("Commit", Dark, delegate { DoCommit(); });
        push = MakeButton("Push", Green, delegate { DoPush(); });
        commitPush = MakeButton("Commit && Push", Green, delegate { DoCommitPush(); });
        var github = MakeButton(GitText.BtnGitHub, Color.Gray, delegate { Process.Start(RepositoryUrl); });

        build = MakeButton(GitText.BtnBuild, Dark, delegate { Work(string.Format(GitText.StatusWorking, GitText.BtnBuild), releases.Build, false, null); });
        publish = MakeButton(GitText.BtnPublish, Dark, delegate { DoPublish(); });
        release = MakeButton(GitText.BtnRelease, Amber, delegate { DoRelease(); });
        var downloads = MakeButton(GitText.BtnReleases, Color.Gray, delegate { Process.Start(RepositoryUrl + "/releases"); });

        files.CheckBoxes = true;
        Columns(files, GitText.ColFile, 470, GitText.ColChange, 90, GitText.ColNote, 320);
        Columns(pending, GitText.ColDate, 140, GitText.Version, 130, GitText.CommitRow, 90, GitText.ColDescription, 520);
        Columns(history, GitText.ColDate, 140, GitText.Version, 130, GitText.CommitRow, 90, GitText.ColState, 110, GitText.ColDescription, 320, GitText.ColAuthor, 100);
        files.ItemCheck += delegate(object sender, ItemCheckEventArgs e)
        {
            var f = (FileChange)files.Items[e.Index].Tag;
            if (keepTicks) e.NewValue = e.CurrentValue;
            else if (f.Blocked != null || f.Kind == ChangeKind.Conflict) e.NewValue = CheckState.Unchecked;
            else if (!filling && e.NewValue == CheckState.Checked) skipped.Remove(f.Path);
            else if (!filling) skipped.Add(f.Path);
        };
        files.MouseDown += delegate(object sender, MouseEventArgs e) { keepTicks = e.Clicks == 2 && files.HitTest(e.Location).Location != ListViewHitTestLocations.StateImage; };
        files.MouseUp += delegate { keepTicks = false; };
        files.MouseDoubleClick += delegate(object sender, MouseEventArgs e)
        {
            var hit = files.HitTest(e.Location);
            if (hit.Item == null || hit.Location == ListViewHitTestLocations.StateImage) return;
            var f = (FileChange)hit.Item.Tag;
            ShowText(delegate { return engine.Diff(f); });
        };
        foreach (var list in new[] { pending, history })
        {
            var source = list;
            source.ItemActivate += delegate
            {
                if (source.SelectedItems.Count == 0) return;
                var id = ((CommitInfo)source.SelectedItems[0].Tag).Id;
                ShowText(delegate { return engine.Details(id); });
            };
        }

        var summary = Grid(3, SizeType.AutoSize);
        summary.ColumnStyles.Add(new ColumnStyle(SizeType.AutoSize));
        summary.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 50));
        summary.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 50));
        summary.Controls.Add(Caption(""), 0, 0); summary.Controls.Add(Caption(GitText.Local), 1, 0); summary.Controls.Add(Caption(GitText.Remote), 2, 0);
        summary.Controls.Add(Caption(GitText.Version), 0, 1); summary.Controls.Add(localVersion, 1, 1); summary.Controls.Add(remoteVersion, 2, 1);
        summary.Controls.Add(Caption(GitText.CommitRow), 0, 2); summary.Controls.Add(localCommit, 1, 2); summary.Controls.Add(remoteCommit, 2, 2);

        filesTab.Controls.Add(files); pendingTab.Controls.Add(pending); historyTab.Controls.Add(history);
        tabs.TabPages.AddRange(new[] { filesTab, pendingTab, historyTab });

        var buttons = new FlowLayoutPanel { Dock = DockStyle.Fill, AutoSize = true, Margin = new Padding(0, 6, 0, 6) };
        buttons.Controls.AddRange(new Control[] { commitPush, commit, push, pull, refresh, github });

        var versionButtons = new FlowLayoutPanel { Dock = DockStyle.Fill, AutoSize = true, Margin = new Padding(0, 0, 0, 6) };
        versionButtons.Controls.AddRange(new Control[] { Caption(GitText.ReleaseLabel), release, build, publish, downloads });

        var page = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 1, Padding = new Padding(16, 12, 16, 10) };
        page.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
        AddRow(page, summary, new RowStyle(SizeType.AutoSize));
        AddRow(page, status, new RowStyle(SizeType.AutoSize));
        AddRow(page, tabs, new RowStyle(SizeType.Percent, 60));
        AddRow(page, Note(GitText.Hint), new RowStyle(SizeType.AutoSize));
        AddRow(page, Caption(GitText.MessageLabel), new RowStyle(SizeType.AutoSize));
        AddRow(page, message, new RowStyle(SizeType.Absolute, 62));
        AddRow(page, buttons, new RowStyle(SizeType.AutoSize));
        AddRow(page, versionButtons, new RowStyle(SizeType.AutoSize));
        AddRow(page, Caption(GitText.LogLabel), new RowStyle(SizeType.AutoSize));
        AddRow(page, output, new RowStyle(SizeType.Percent, 40));
        AddRow(page, Note(GitText.Footer), new RowStyle(SizeType.AutoSize));
        Controls.Add(page);

        SetTabs(0, 0);
        Shown += delegate { Reload(); };
        FormClosing += delegate(object sender, FormClosingEventArgs e)
        {
            if (!busy || e.CloseReason != CloseReason.UserClosing) return;
            e.Cancel = true;
            Tell(GitText.BusyClose);
        };
    }

    // ---- Actions ----

    private void Reload() { Work(GitText.StatusLoading, delegate { }, true, null); }

    private void DoPull()
    {
        if (state != null && state.Ahead > 0 && state.Behind > 0 && state.Conflicts.Count == 0 && !Ask(GitText.AskMerge)) return;
        Work(string.Format(GitText.StatusWorking, "Pull"), engine.Pull, false, null);
    }

    private void DoCommit()
    {
        var paths = Selected();
        var text = message.Text;
        if (!Ready(paths, text)) return;
        Work(string.Format(GitText.StatusWorking, "Commit"), delegate { engine.Commit(paths, text); }, false, ClearAfterCommit());
    }

    private void DoPush()
    {
        if (state != null && state.Ahead > 0 && !Ask(string.Format(GitText.AskPush, state.Ahead, state.LocalVersion))) return;
        Work(string.Format(GitText.StatusWorking, "Push"), engine.Push, false, null);
    }

    private void DoCommitPush()
    {
        var paths = Selected();
        var text = message.Text;
        if (!Ready(paths, text)) return;
        if (!Ask(string.Format(GitText.AskCommitPush, paths.Count, state.LocalVersion, text.Trim()))) return;
        Work(string.Format(GitText.StatusWorking, "Commit && Push"), delegate { engine.CommitAndPush(paths, text); }, false, ClearAfterCommit());
    }

    private void DoPublish()
    {
        if (Ask(string.Format(GitText.AskPublish, state.LocalVersion))) Work(string.Format(GitText.StatusWorking, GitText.BtnPublish), releases.Publish, false, null);
    }

    private void DoRelease()
    {
        var paths = Selected();
        var text = message.Text;
        if (text.Trim().Length == 0) { Tell(GitText.MessageRequired); message.Focus(); return; }
        if (!Ask(string.Format(GitText.AskRelease, state.LocalVersion, text.Trim()))) return;
        Work(string.Format(GitText.StatusWorking, GitText.BtnRelease), delegate { releases.Release(paths, text); }, false, ClearAfterCommit());
    }

    // Keeps the typed description unless a commit was really created, even when the push after it failed.
    private Action ClearAfterCommit()
    {
        var before = state.LocalCommit;
        return delegate { if (state.LocalCommit != before) message.Clear(); };
    }

    private bool Ready(List<string> paths, string text)
    {
        if (paths.Count == 0) { Tell(GitText.NothingSelected); return false; }
        if (text.Trim().Length == 0) { Tell(GitText.MessageRequired); message.Focus(); return false; }
        return true;
    }

    private List<string> Selected()
    {
        var paths = new List<string>();
        foreach (ListViewItem item in files.CheckedItems) paths.Add(((FileChange)item.Tag).Path);
        return paths;
    }

    // Runs one action away from the window, then always reads the real state again.
    private void Work(string title, Action action, bool isRefresh, Action done)
    {
        if (busy) return;
        SetBusy(true);
        SetStatus(title, Dark);
        ThreadPool.QueueUserWorkItem(delegate
        {
            string error = null;
            RepoState next = null;
            try { action(); }
            catch (Exception e) { error = e is GitToolException ? e.Message : e.ToString(); }
            try { next = engine.Load(true); }
            catch (Exception e) { error = (error == null ? "" : error + "\n") + (e is GitToolException ? e.Message : e.ToString()); }
            BeginInvoke((Action)delegate
            {
                if (next != null) { state = next; Render(); }
                else state = null;
                SetBusy(false);
                if (error != null) { Log(error); SetStatus(GitText.StatusError, Red); }
                else if (isRefresh && next.FetchError == null) Log(GitText.Refreshed);
                if (next != null && next.FetchError != null) Log(next.FetchError);
                if (done != null && next != null) done();
                if (error != null && !isRefresh) Tell(error);
            });
        });
    }

    private void ShowText(Func<string> read)
    {
        if (busy) return;
        try { Log(read()); }
        catch (GitToolException e) { Log(e.Message); }
    }

    // ---- Display ----

    private void Render()
    {
        localVersion.Text = Ltr(state.LocalVersion);
        remoteVersion.Text = Ltr(string.IsNullOrEmpty(state.RemoteVersion) ? GitText.Unknown : state.RemoteVersion);
        localCommit.Text = Describe(state.LocalCommit);
        remoteCommit.Text = Describe(state.RemoteCommit);

        filling = true;
        Fill(files, delegate
        {
            foreach (var f in state.Files)
            {
                var kind = f.Kind == ChangeKind.Added ? GitText.KindAdded : f.Kind == ChangeKind.Deleted ? GitText.KindDeleted : f.Kind == ChangeKind.Conflict ? GitText.KindConflict : GitText.KindModified;
                var note = f.Blocked ?? (state.Overlaps.Contains(f.Path) ? GitText.StateRemote + ": " + GitText.KindModified : "");
                var item = Row(files, f, Ltr(f.Path), kind, note);
                if (f.Blocked != null || f.Kind == ChangeKind.Conflict) item.ForeColor = Red;
                item.Checked = f.Blocked == null && f.Kind != ChangeKind.Conflict && !skipped.Contains(f.Path);
            }
        });
        filling = false;
        Fill(pending, delegate
        {
            foreach (var c in state.History)
                if (c.Local) Row(pending, c, c.Date, Ltr(c.Version), c.Id.Substring(0, 7), Ltr(c.Subject));
        });
        Fill(history, delegate
        {
            foreach (var c in state.History)
            {
                var item = Row(history, c, c.Date, Ltr(c.Version), c.Id.Substring(0, 7), c.Local ? GitText.StateLocal : c.Incoming ? GitText.StateRemote : GitText.StateBoth, Ltr(c.Subject), c.Author);
                if (c.Local) item.ForeColor = Green;
                if (c.Incoming) item.ForeColor = Amber;
            }
        });
        SetTabs(state.Files.Count, state.Ahead);
        RenderStatus();
    }

    private void RenderStatus()
    {
        if (state.Branch != "main") { SetStatus(string.Format(GitText.StatusBranch, state.Branch), Red); return; }
        if (state.InProgress != null) { SetStatus(string.Format(GitText.InProgress, state.InProgress), Red); return; }
        if (state.Conflicts.Count > 0 || state.Overlaps.Count > 0)
        {
            var names = new List<string>(state.Conflicts);
            foreach (var p in state.Overlaps) if (!names.Contains(p)) names.Add(p);
            var shown = names.Count > 5 ? names.GetRange(0, 5) : names;
            SetStatus(GitText.StatusConflict + "\n" + Ltr(string.Join(", ", shown.ToArray())) + (names.Count > 5 ? " (+" + (names.Count - 5) + ")" : ""), Red);
            return;
        }
        var lines = new List<string>();
        var color = Green;
        if (state.FetchError != null) { lines.Add(GitText.StatusOffline); color = Amber; }
        if (state.Ahead > 0 && state.Behind > 0) lines.Add(string.Format(GitText.StatusDiverged, state.Ahead, state.Behind));
        else if (state.Behind > 0) lines.Add(string.Format(GitText.StatusBehind, state.Behind));
        else if (state.Ahead > 0) lines.Add(string.Format(GitText.StatusAhead, state.Ahead));
        if (state.Files.Count > 0) lines.Add(string.Format(GitText.StatusUncommitted, state.Files.Count));
        if (lines.Count == 0) lines.Add(GitText.StatusSynced);
        else color = Amber;
        SetStatus(string.Join("\n", lines.ToArray()), color);
    }

    private string Describe(string id)
    {
        if (id == null) return GitText.Unknown;
        var c = state.History.Find(delegate(CommitInfo x) { return x.Id == id; });
        return Ltr(id.Substring(0, 7)) + (c == null ? "" : "   " + c.Date + "\n" + Ltr(c.Subject));
    }

    private void SetTabs(int changed, int waiting)
    {
        filesTab.Text = string.Format(GitText.TabFiles, changed);
        pendingTab.Text = string.Format(GitText.TabPending, waiting);
    }

    private void SetStatus(string text, Color color) { status.Text = text; status.BackColor = color; }

    private void SetBusy(bool value)
    {
        busy = value;
        UseWaitCursor = value;
        refresh.Enabled = !value;
        var usable = !value && state != null && state.Branch == "main" && state.InProgress == null;
        foreach (var b in new[] { pull, commit, push, commitPush, build, publish, release }) b.Enabled = usable;
        files.Enabled = !value;
        message.ReadOnly = value;
    }

    private void Log(string text)
    {
        if (InvokeRequired) { BeginInvoke((Action)delegate { Log(text); }); return; }
        text = UploadRules.Redact(text).Replace("\r\n", "\n");
        var entry = DateTime.Now.ToString("HH:mm:ss") + "  " + text.Replace("\n", "\r\n") + "\r\n";
        if (output.TextLength > 300000) output.Clear();
        output.AppendText(entry);
        try { File.AppendAllText(logFile, DateTime.Now.ToString("yyyy-MM-dd ") + entry, new UTF8Encoding(false)); }
        catch (IOException) { } // the window still shows the result
        catch (UnauthorizedAccessException) { }
    }

    private const MessageBoxOptions Rtl = MessageBoxOptions.RtlReading | MessageBoxOptions.RightAlign;
    private bool Ask(string text) { return MessageBox.Show(this, text, GitText.Title, MessageBoxButtons.YesNo, MessageBoxIcon.Question, MessageBoxDefaultButton.Button2, Rtl) == DialogResult.Yes; }
    private void Tell(string text) { MessageBox.Show(this, text, GitText.Title, MessageBoxButtons.OK, MessageBoxIcon.Warning, MessageBoxDefaultButton.Button1, Rtl); }

    // ---- Controls ----

    // Keeps paths, versions and English text in order inside the right-to-left window.
    private static string Ltr(string text) { return "\u200E" + text + "\u200E"; }

    private static ListView MakeList()
    {
        return new ListView { Dock = DockStyle.Fill, View = View.Details, FullRowSelect = true, MultiSelect = false, HideSelection = false, RightToLeftLayout = true, BorderStyle = BorderStyle.None };
    }

    private static void Columns(ListView list, params object[] columns)
    {
        for (var i = 0; i < columns.Length; i += 2) list.Columns.Add((string)columns[i], (int)columns[i + 1]);
    }

    private static void Fill(ListView list, Action fill)
    {
        list.BeginUpdate();
        list.Items.Clear();
        fill();
        list.EndUpdate();
    }

    private static ListViewItem Row(ListView list, object tag, params string[] cells)
    {
        var item = new ListViewItem(cells) { Tag = tag };
        list.Items.Add(item);
        return item;
    }

    private static Button MakeButton(string text, Color color, EventHandler click)
    {
        var b = new Button { Text = text, AutoSize = true, FlatStyle = FlatStyle.Flat, BackColor = color, ForeColor = Color.White, Padding = new Padding(8, 3, 8, 3), Margin = new Padding(0, 0, 8, 0), Cursor = Cursors.Hand };
        b.FlatAppearance.BorderSize = 0;
        b.EnabledChanged += delegate { b.BackColor = b.Enabled ? color : Color.Silver; };
        b.Click += click;
        return b;
    }

    private static TableLayoutPanel Grid(int columns, SizeType rows)
    {
        return new TableLayoutPanel { Dock = DockStyle.Fill, AutoSize = true, ColumnCount = columns, BackColor = Color.White, Padding = new Padding(8, 6, 8, 6), Margin = new Padding(0) };
    }

    private static Label Cell(bool large)
    {
        return new Label { AutoSize = true, Margin = new Padding(6, 3, 6, 3), Font = new Font("Segoe UI", large ? 13f : 9.5f, large ? FontStyle.Bold : FontStyle.Regular), ForeColor = Dark };
    }

    private static Label Caption(string text)
    {
        return new Label { Text = text, AutoSize = true, Margin = new Padding(3, 4, 3, 2), Font = new Font("Segoe UI", 10f, FontStyle.Bold), ForeColor = Dark };
    }

    private static Label Note(string text) { return new Label { Text = text, AutoSize = true, ForeColor = Color.DimGray, Margin = new Padding(3, 3, 3, 3) }; }

    private static void AddRow(TableLayoutPanel page, Control control, RowStyle style)
    {
        page.RowStyles.Add(style);
        page.Controls.Add(control, 0, page.RowStyles.Count - 1);
    }
}

internal static class GitProgram
{
    [DllImport("user32.dll")] private static extern bool SetProcessDPIAware();

    [STAThread]
    private static void Main(string[] args)
    {
        SetProcessDPIAware();
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        bool first;
        using (new Mutex(true, @"Local\YakRelayGitWindow", out first))
        {
            if (!first || args.Length != 1)
            {
                MessageBox.Show(first ? GitText.WrongFolder : GitText.AlreadyOpen, GitText.Title, MessageBoxButtons.OK, MessageBoxIcon.Information, MessageBoxDefaultButton.Button1, MessageBoxOptions.RtlReading | MessageBoxOptions.RightAlign);
                return;
            }
            var folder = AppDomain.CurrentDomain.BaseDirectory;
            var window = new GitWindow(args[0], Path.Combine(folder, "YakRelayGit.log"));
            try { window.Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); } catch (ArgumentException) { }
            Application.Run(window);
        }
    }
}
