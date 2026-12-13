using System;
using System.IO;
using System.Security.AccessControl;
using System.Security.Principal;
using System.Security.Cryptography.X509Certificates;
using System.Runtime.InteropServices;
internal static class TransportCheck {
 static void Private(string path, bool directory) {
  var a=File.GetAttributes(path);
  if((a & FileAttributes.ReparsePoint)!=0 || ((a & FileAttributes.Directory)!=0)!=directory) throw new Exception();
  var acl=directory ? (FileSystemSecurity)Directory.GetAccessControl(path) : File.GetAccessControl(path);
  string me=WindowsIdentity.GetCurrent().User.Value;
  foreach(FileSystemAccessRule r in acl.GetAccessRules(true,true,typeof(SecurityIdentifier)))
   if(r.AccessControlType==AccessControlType.Allow && r.IdentityReference.Value!=me && r.IdentityReference.Value!="S-1-5-18") throw new Exception();
 }
 static void Signature(string path) {
  // Invoke the built-in signature cmdlet directly; no script or execution-policy override.
  // It verifies both embedded Authenticode and Windows catalog signatures.
  using(var ps=System.Management.Automation.PowerShell.Create()) {
   ps.AddCommand("Get-AuthenticodeSignature").AddParameter("LiteralPath",path);
   var results=ps.Invoke();
   if(ps.HadErrors || results.Count!=1) throw new Exception();
   var result=results[0];
   var cert=result.Properties["SignerCertificate"].Value as X509Certificate2;
   if(result.Properties["Status"].Value.ToString()!="Valid" || cert==null ||
      !System.Text.RegularExpressions.Regex.IsMatch(cert.Subject,@"(^|,\s*)O=Microsoft Corporation(,|$)")) throw new Exception();
  }
 }
 public static int Main(string[] args) {
  string stage="private files";
  try {
   if(args.Length!=1) return 2;
   Private(args[0],true);
   foreach(string n in new[]{"connection.json","device","known_hosts","adapter.crt","adapter.key","native.token","bridge.sha256"}) Private(Path.Combine(args[0],n),false);
   stage="SSH signature";
   Signature(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.Windows),"System32","OpenSSH","ssh.exe"));
   return 0;
  } catch { Console.Error.WriteLine("Validation failed: "+stage+".");return 2; }
 }
}
