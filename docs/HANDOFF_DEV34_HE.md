# YakRelay — Handoff dev.34

מאגר MellowYAK/YakRelay, ענף main. בסיס dev.33: faaff8f551cb5ef1850f1074f240f7808b0cd913. הפריסה האחרונה שאומתה היא dev.33 בשני הצדדים. dev.34 הוא מועמד קוד בענן בלבד; אין הוכחה שעבר קומפילציה או בדיקות. אין לפרוס לפני בדיקות.

## עובדות מההרצה האמיתית
- OAuth ציבורי הצליח: consent, callback, PKCE, token issuance.
- הבקשה הגיעה ל-YakIndex דרך המנהרה. בלוג בפועל native_bearer_configured=false, origin_response status=403. אין הוכחה לתקלה ב-YakIndex עצמו.
- YakIndex דורש מפתח גישה מקומי, ללא WWW-Authenticate בבדיקה הלא מאומתת. אין דרך אוניברסלית להסיק מפתח סודי שלא נמסר על ידי יישום.
- dev.33 נבנה ב-Windows וב-Linux, 11 חבילות עברו בשניהם, הותקן, לוגים קבועים פעילים.
- ניסיון dev.34 מקומי החל בתיקייה D:\YakRelay, אך כלי MellowCodex נכשל באמצע. בדוק git status ו-git diff לפני סנכרון; אל תאבד שינויים מקומיים.

## דרישת המשתמש
חוויית Connect פשוטה ואוטומטית ככל שהיישום מאפשר, אוניברסלית ללא קוד מקור של צד שלישי, לא להסתמך על YakIndex, לא לסרוק סודות או לבטל אימות. לוגים בלי פרטי גישה. פריסה מחר בלבד.

## מועמד dev.34
- native_oauth.go, native_setup.go: גילוי OAuth מקומי לפי metadata, הרשמת לקוח ציבורי, מעבר לדפדפן עם PKCE, state חד-פעמי, בדיקת MCP לפני פתיחת מנהרה, רענון אסימון מקומי.
- local_probe.go, connection_actions.go: זיהוי דחיית גישה ועצירת פתיחת מנהרה לא תקינה. מסלול מפתח חיבור במקרה שאין OAuth תואם, כולל ייבוא JSON מקומי שנבחר בידי המשתמש ללא העלאת הקובץ.
- desktop.go: מסך המראה מצב גישה, כפתור כניסה ליישום כשהתגלה OAuth ומפתח מוסתר בהגדרות מתקדמות. reverse.go/client.go: העברת אסימון מקומי ורענון בצד הלקוח.
- לא הושלמו: תמיכה ב-CIMD/רישום מראש, מספר ספקים, ספקים שאינם מאפשרים DCR, שמירה מאובטחת בין הפעלות, HTTPS/stdio מקומי, UI i18n, בדיקת תוקף חי לאסימון סטטי שנדחה אחרי preflight. אסימון סטטי עדיין דורש פעולה מורשית של המשתמש. לא לטעון אוניברסליות מלאה.
- אבטחה: metadata קשור לכתובת שנבחרה; אין proxy/redirect ברשת האימות; ללא דליפת קוד/אסימון/סיסמה ללוג. יש לבדוק גם הגבלת ניווט דפדפן לכתובת ספק מאומתת, פקיעת OAuth, רענון, שגיאות והפרדת משתמש/פרויקט/revision.

## מחר: סדר ביצוע
1. במחשב הקיים D:\YakRelay קרא AGENTS.md, git status/diff, fetch origin main. שמור תיקון מקומי שלא נמצא במאגר אם יש; אל תבצע reset קשיח או clone חדש. השווה למועמד בענן.
2. השלם review של השינויים, gofmt, go vet ./..., go test ./... באמצעות .tools\go1.26.12\go\bin. נוספו בדיקות fixture בקוד (טרם הורצו). בדוק fixture מקומי ללא אימות, עם bearer ועם OAuth כולל PKCE, replay, URL לא בטוח, timeout ו-refresh. תקן כשלים. הוסף בדיקה אמיתית של readiness לפני פרסום.
3. בנה Windows באמצעות scripts/build-client-windows.ps1 עם GoExe הקיים. Commit/push של תיקונים. פרוס לשרת Linux רק אחרי הצלחת בדיקות ואימות commit. השתמש ב-scripts/serverctl.sh update --restart תחת חשבון yakrelay והפעל/אמת את yakrelay-management.service ו-yakrelay-mcp-private.service. התקן Windows באמצעות scripts/install-client-windows.ps1 -PackageDir dist/windows-client-0.1.0-dev.34, החלף רק תהליכי YakRelay.
4. בצע בדיקה מעשית עם YakIndex 127.0.0.1:2000/mcp (מפתח מורשה מקומי), חיבור דרך relay.mellowyak.com/mike/index1/mcp ו-ChatGPT tool discovery + כלי קריאה בלבד. ללא פתיחת פורט, ללא שינוי הגנות YakIndex. אם אין מפתח מורשה, דווח על החסם, אל תעקוף.
5. תעד docs/VALIDATION.md, PROGRESS.md, registry רק לפי ראיות. DEVELOPMENT_COMPLETE רק לאחר בנייה, פריסה ובדיקות רלוונטיות. CUSTOMER_ACCEPTED רק לאחר אישור המשתמש.

לוג Windows: %LOCALAPPDATA%/YakRelayClient/logs/operations.log. Linux: journalctl -u yakrelay-management.service -u yakrelay-mcp-private.service. Dashboard 127.0.0.1:18779. לא נפרסה dev.34 בלילה.

עדכון אחרון: כשל רענון OAuth מבטל חיווי מוכנות בממשק; תיקון נתיב polling אחרי callback, ביטול copy בעת שגיאת status, ניקוי מפתח מייבוא כושל, ללא referrer מה-callback. לא הורצו בדיקות על שינויים אלו.
