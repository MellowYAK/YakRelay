// All text shown by the YakRelay Git window. Keep user-facing text here, not in the code.
internal static class GitText
{
    // Window
    public const string Title = "YakRelay Git";
    public const string Local = "במחשב";
    public const string Remote = "ב-GitHub";
    public const string Version = "גרסה";
    public const string CommitRow = "Commit";
    public const string Unknown = "לא ידוע";
    public const string TabFiles = "קבצים שהשתנו ({0})";
    public const string TabPending = "ממתינים להעלאה ({0})";
    public const string TabHistory = "היסטוריה";
    public const string ColFile = "קובץ";
    public const string ColChange = "שינוי";
    public const string ColNote = "הערה";
    public const string ColDate = "תאריך";
    public const string ColDescription = "תיאור";
    public const string ColAuthor = "מחבר";
    public const string ColState = "מצב";
    public const string KindAdded = "חדש";
    public const string KindModified = "שונה";
    public const string KindDeleted = "נמחק";
    public const string KindConflict = "התנגשות";
    public const string StateLocal = "רק במחשב";
    public const string StateRemote = "רק ב-GitHub";
    public const string StateBoth = "הועלה";
    public const string MessageLabel = "תיאור העדכון:";
    public const string LogLabel = "תוצאות:";
    public const string BtnRefresh = "רענון";
    public const string BtnGitHub = "פתיחת GitHub";
    public const string Footer = "Push מעלה קוד בלבד. בנייה ופרסום הם כפתורים נפרדים. הכלי לא פורס את השרת ולא מתקין את הלקוח.";
    public const string ReleaseLabel = "גרסה להורדה:";
    public const string BtnBuild = "בניית חבילה";
    public const string BtnPublish = "פרסום Release";
    public const string BtnRelease = "הוצאת גרסה חדשה";
    public const string BtnReleases = "דף ההורדות";
    public const string Hint = "לחיצה כפולה על שורה מציגה את פרטי השינוי.";

    // Status line
    public const string StatusLoading = "בודק מול GitHub...";
    public const string StatusWorking = "מבצע {0}...";
    public const string StatusSynced = "הכול מעודכן. המחשב ו-GitHub זהים.";
    public const string StatusUncommitted = "יש {0} קבצים שהשתנו ועדיין לא נשמרו ב-Commit.";
    public const string StatusAhead = "{0} עדכונים ממתינים ל-Push.";
    public const string StatusBehind = "ב-GitHub יש {0} עדכונים שאינם במחשב. לחץ Pull.";
    public const string StatusDiverged = "יש עדכונים שונים בשני הצדדים ({0} במחשב, {1} ב-GitHub). אפשר לשלב אותם עם Pull.";
    public const string StatusConflict = "התנגשות: אותם קבצים השתנו גם במחשב וגם ב-GitHub. שום דבר לא נדרס.";
    public const string StatusOffline = "אין גישה ל-GitHub. הנתונים של GitHub הם מהבדיקה האחרונה.";
    public const string StatusError = "הפעולה לא הושלמה. הפרטים בתוצאות.";
    public const string StatusBranch = "הכלי עובד רק ב-main. כרגע פתוח: {0}";

    // Questions
    public const string AskPush = "להעלות ל-GitHub {0} עדכונים?\n\nגרסה: {1}\n\nהשרת והלקוח לא ישתנו.";
    public const string AskCommitPush = "לשמור {0} קבצים ולהעלות ל-GitHub?\n\nגרסה: {1}\nתיאור: {2}\n\nהשרת והלקוח לא ישתנו.";
    public const string AskMerge = "יש עדכונים שונים במחשב וב-GitHub, והם לא מתנגשים.\nלשלב אותם? ייווצר Commit משלב, ושום עדכון לא יימחק.";
    public const string BusyClose = "פעולה עדיין רצה. חכה לסיומה ואז סגור.";
    public const string AlreadyOpen = "YakRelay Git כבר פתוח.";

    // Results
    public const string PullDone = "Pull הושלם: התקבלו {0} עדכונים. הגרסה במחשב: {1}";
    public const string PullNothing = "אין עדכונים חדשים ב-GitHub.";
    public const string CommitDone = "Commit {0} נשמר במחשב ({1} קבצים).";
    public const string PushDone = "Push הושלם. GitHub נמצא עכשיו ב-{0}.";
    public const string PushNothing = "אין מה להעלות. GitHub כבר מעודכן.";
    public const string Refreshed = "המצב עודכן.";
    public const string NewFileNoDiff = "קובץ חדש. אין גרסה קודמת להשוואה.";

    // Errors
    public const string GitMissing = "Git לא נמצא במחשב. התקן Git for Windows ונסה שוב.";
    public const string WrongFolder = "התיקייה אינה תיקיית הפרויקט של YakRelay.";
    public const string WrongRemote = "הכתובת origin אינה המאגר של YakRelay ב-GitHub. לא בוצעה שום פעולה.";
    public const string WrongBranch = "הפעולה מותרת רק ב-main. לא השתנה דבר.";
    public const string InProgress = "פעולת {0} קודמת לא הסתיימה. יש לסיים או לבטל אותה לפני שממשיכים.";
    public const string UnfinishedConflict = "יש קבצים עם התנגשות שלא נפתרה.";
    public const string NoRemoteMain = "לא נמצא main ב-GitHub.";
    public const string FetchFailed = "לא ניתן לבדוק את GitHub, ולכן לא השתנה דבר.\n";
    public const string PullOverlap = "Pull נעצר כדי לא לדרוס קבצים במחשב שהשתנו גם ב-GitHub. לא השתנה דבר:";
    public const string PullConflict = "Pull נעצר בגלל התנגשות בין המחשב ל-GitHub. לא השתנה דבר. צריך לשלב ידנית את הקבצים:";
    public const string PullCommitFirst = "יש עדכונים שונים בשני הצדדים וגם קבצים שלא נשמרו. בצע קודם Commit ואז Pull.";
    public const string PullFailed = "השילוב נכשל והוחזר למצב הקודם.\n";
    public const string PushBehind = "ב-GitHub יש עדכונים שאינם במחשב. בצע קודם Pull. לא הועלה דבר.";
    public const string PushUnverified = "ה-Push נשלח, אבל GitHub מציג Commit אחר. לחץ רענון ובדוק.";
    public const string CommittedNotPushed = "ה-Commit נשמר במחשב, אבל ההעלאה לא הושלמה. אפשר לנסות שוב עם Push.\n";
    public const string MessageRequired = "כתוב תיאור לעדכון.";
    public const string MessageSecret = "תיאור העדכון מכיל מפתח או סיסמה.";
    public const string NothingSelected = "לא סומנו קבצים לשמירה.";
    public const string CommitBlocked = "ה-Commit נעצר. הקבצים האלה אסורים להעלאה:";
    public const string PushBlocked = "ה-Push נעצר. עדכונים שממתינים להעלאה מכילים תוכן אסור:";
    public const string TimedOut = "הפעולה git {0} נמשכה יותר מדי זמן ונעצרה. לחץ רענון כדי לראות את המצב.";
    public const string UnexpectedGit = "התקבלה תשובה לא צפויה מ-Git.";
    public const string ExitCode = "Git הסתיים עם קוד {0}.";
    public const string HintAuth = "GitHub דחה את ההזדהות. התחבר מחדש ל-GitHub דרך Git ונסה שוב.\n";
    public const string HintNetwork = "אין חיבור ל-GitHub. בדוק את האינטרנט ונסה שוב.\n";
    public const string HintLock = "תוכנה אחרת משתמשת כרגע ב-Git בתיקייה הזאת. חכה שתסיים ונסה שוב.\n";

    // Why a file may not be uploaded
    public const string BlockedPrivate = "קובץ סודי או תצורה פרטית";
    public const string BlockedLog = "קובץ לוג";
    public const string BlockedBinary = "קובץ בינארי";
    public const string BlockedFolder = "תיקיית תוצרים או נתונים מקומיים";
    public const string BlockedLarge = "קובץ גדול מ-5MB";
    public const string BlockedSecret = "מכיל מפתח, אסימון או סיסמה";
    public const string BlockedNested = "מאגר Git נפרד";
    public const string BlockedLink = "קישור לקובץ אחר";
    public const string BlockedUnreadable = "לא ניתן לקרוא את הקובץ";

    // Building and publishing a version
    public const string AskPublish = "לפרסם את {0} ב-GitHub Releases?\n\nהמאגר ציבורי, וכל אחד יוכל להוריד את החבילה.";
    public const string AskRelease = "להוציא גרסה חדשה?\n\nגרסה נוכחית: {0}\nתיאור: {1}\n\nהכלי יקדם את מספר הגרסה, ישמור את כל הקבצים שהשתנו, יבנה, יעלה ל-GitHub, יחכה לבדיקות ויפרסם חבילה פתוחה להורדה לכולם. זה נמשך כמה דקות.";
    public const string VersionFormat = "מספר הגרסה {0} אינו בתבנית שהכלי יודע לקדם.";
    public const string VersionFile = "לא ניתן לעדכן את מספר הגרסה ב-{0}. לא השתנה דבר.";
    public const string VersionStarted = "מספר הגרסה קודם ל-{0}.";
    public const string ReleaseNeedsAll = "הוצאת גרסה כוללת את כל הקבצים שהשתנו. סמן את כולם, או שמור והסר קודם את מה שלא שייך.";
    public const string BuildPublished = "גרסה {0} כבר פורסמה, ואי אפשר לבנות אותה שוב עם תוכן אחר. בחר בהוצאת גרסה חדשה.";
    public const string BuildDone = "החבילה מוכנה: {0}";
    public const string BuildLocalOnly = "יש שינויים שלא נשמרו ב-Commit, ולכן החבילה הזאת מיועדת לבדיקה במחשב בלבד. לפרסום צריך Commit ובנייה מחדש.";
    public const string BuildFirst = "אין חבילה של {0} שמוכנה לפרסום. שמור את כל השינויים ב-Commit ואז בנה.";
    public const string AlreadyPublished = "גרסה {0} כבר פורסמה. גרסה שפורסמה אינה משתנה.";
    public const string PackageChanged = "החבילה השתנתה מאז שנבנתה, או אינה תואמת לגרסה. בנה אותה מחדש.";
    public const string PushFirst = "הקוד של החבילה עוד לא נמצא ב-GitHub. בצע קודם Push.";
    public const string WaitingChecks = "מחכה לבדיקות האוטומטיות של GitHub. בדרך כלל זה לוקח כ-3 דקות...";
    public const string ChecksPassed = "הבדיקות ב-GitHub עברו.";
    public const string ChecksFailed = "הבדיקות ב-GitHub נכשלו, ולכן הגרסה לא פורסמה.";
    public const string ChecksMissing = "GitHub לא הריץ בדיקות לקוד הזה, ולכן הגרסה לא פורסמה.";
    public const string ChecksSlow = "הבדיקות ב-GitHub עוד לא הסתיימו. הגרסה לא פורסמה. נסה לפרסם שוב מאוחר יותר.";
    public const string Uploading = "מעלה את {0}...";
    public const string DraftDiffers = "ב-GitHub יש כבר טיוטה של {0} מקוד אחר. בדוק אותה בדף ההורדות.";
    public const string DraftMissing = "הטיוטה נוצרה, אבל GitHub עוד לא מציג אותה. נסה לפרסם שוב.";
    public const string UploadDiffers = "הקבצים שהתקבלו ב-GitHub אינם זהים לקבצים במחשב. הגרסה נשארה טיוטה ולא פורסמה.";
    public const string PublishUnverified = "הגרסה פורסמה, אבל התג שלה מצביע על קוד אחר. בדוק בדף ההורדות.";
    public const string PublishDone = "גרסה {0} פורסמה להורדה.";
    public const string NoNotes = "אין ב-CHANGELOG.md תיאור לגרסה {0}.";
    public const string GhMissing = "GitHub CLI לא נמצא במחשב. הוא נדרש רק לפרסום גרסה.";
    public const string HintGh = "צריך להתחבר ל-GitHub CLI עם gh auth login.\n";
    public const string ProgramTimedOut = "{0} נמשך יותר מדי זמן ונעצר.";
    public const string ProgramFailed = "{0} הסתיים עם קוד {1}.";

    // Command line
    public const string CliNeedsMerge = "יש עדכונים שונים במחשב וב-GitHub, והם לא מתנגשים. לא השתנה דבר. כדי לשלב אותם: pull --merge";
    public const string CliNotChanged = "הקובץ לא השתנה או לא נמצא: {0}";
    public const string CliUsage =
        "YakRelay-Git-CLI.cmd <command>\n" +
        "  status\n" +
        "  history [count]\n" +
        "  pull [--merge]\n" +
        "  commit      (-m <text> | -F <file>) (--all | <path>...)\n" +
        "  push\n" +
        "  commit-push (-m <text> | -F <file>) (--all | <path>...)\n" +
        "  build\n" +
        "  publish\n" +
        "  release     (-m <text> | -F <file>)\n" +
        "  help";
}
