# Windows transport security review

Status 2026-12-13: BLOCKED_SECURITY_POLICY for the official FRP Windows transport. YakRelay's dashboard package is separate and does not include frpc.exe. Linux loopback WSS success does not clear Windows transport.

## Verified evidence
- Official pinned FRP 0.72.0 Windows amd64 archive digest: see build/locks/frp.json.
- Microsoft Defender classification PUA:Win32/FRProxy, ThreatID 335323, active, DidThreatExecute=False.
- Defender product 4.18.26100.4, security intelligence 1.465.58.0, antivirus and real-time protection enabled (2026-12-13 read-only check).
- This is a PUA determination, not proof of malware or proof of an incorrect detection. Archive integrity alone does not establish safety.

## Supported resolution
1. Keep Defender, PUA protection and existing policies unchanged. Preserve the original upstream release identity and digest. Do not restore, run, disguise, repack or rebuild blocked artifacts to avoid detection.
2. Submit the official upstream artifact and exact detection details to Microsoft as a software developer for PUA classification review. Official portal: https://www.microsoft.com/en-us/wdsi/filesubmission . Choose Incorrectly detected as PUA only if requesting review of a suspected misclassification. Explain the legitimate user-consented MCP use and restricted routing. Do not include user tokens, configuration, databases, logs containing secrets or private data. Obtain the submission ID and result through the official channel.
3. Coordinate with FRP upstream: https://github.com/fatedier/frp/issues . Link the public release and digest, sanitized detection and review result, with consent before posting.
4. For YakRelay's own binaries and installer, establish a stable publisher identity, standard Authenticode signing and trusted timestamping, reproducible build evidence, SBOM and signed release manifest. Signing identifies the publisher; it does not remove a PUA classification or guarantee no future detections.
5. Only after the security vendor/administrator has legitimately resolved the classification, repeat the approved Windows acceptance on a clean machine with normal protections enabled. Record actual file hashes, Defender version, result, launch, real MCP/FRP/OAuth and reconnect evidence. Do not publish the Windows transport as ready if the check is unresolved.

## Read-only diagnostic

Run `powershell -NoProfile -File scripts/check-windows-transport-security.ps1` from the repository. It reads machine-wide FRProxy records and antivirus status only; it does not inspect the quarantine or launch the client. Exit 3: active FRProxy record. Exit 4: status unavailable or review required. Exit 0: no matching active record observed with protection enabled; **not** a clean scan, execution approval or a replacement for vendor review. It can report unrelated FRProxy detections on the same machine. The application remains not ready.

## Release gate

No Windows managed transport/customer acceptance while this classification is unresolved. Keep the current public MCP route closed. If Microsoft maintains the classification, reassess the product's actual transport requirements and permitted functionality with an independent security review; do not choose or transform a binary merely to defeat detection.

Official references:
- https://www.microsoft.com/en-us/wdsi/threats/malware-encyclopedia-description?Name=PUA%3AWin32%2FFRProxy&ThreatID=335323
- https://learn.microsoft.com/en-us/defender-xdr/criteria
- https://learn.microsoft.com/en-us/defender-endpoint/defender-endpoint-false-positives-negatives

Upstream maintainer discussion: https://github.com/fatedier/frp/issues/5571 (the FRProxy classification is tool-wide; upstream does not plan a submission). This release does not include or enable the blocked transport. No vendor decision has been received. Package the diagnostic and guide only.
