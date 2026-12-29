Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID zlib
CRCCheck force
!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"

Name "ZChip Auto"
OutFile "${OUTPUT}"
BrandingText "ZChip Auto  0.3.7   •   TalkToAI"
VIProductVersion "0.3.7.0"
VIAddVersionKey /LANG=1033 "ProductName" "ZChip Auto"
VIAddVersionKey /LANG=1033 "FileDescription" "ZChip Auto per-user setup"
VIAddVersionKey /LANG=1033 "FileVersion" "0.3.7"
VIAddVersionKey /LANG=1033 "ProductVersion" "0.3.7"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright 2026 Shafaet Brady Hussain"
VIAddVersionKey /LANG=1033 "CompanyName" "TalkToAI"
!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define APP "ZChip Auto.exe"
!ifdef QA_ROOT
 !define HOME "${QA_ROOT}\Programs\ZChip Auto"
 !define START "${QA_ROOT}\Start Menu"
 !define DESK "${QA_ROOT}\Desktop"
 !define REGKEY "Software\ZChipSetupQA\${QA_ID}\App"
 !define RUNKEY "Software\ZChipSetupQA\${QA_ID}\Start"
!else
 !define HOME "$LOCALAPPDATA\Programs\ZChip Auto"
 !define START "$SMPROGRAMS"
 !define DESK "$DESKTOP"
 !define REGKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TalkToAI.ZChipAuto"
 !define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!endif
InstallDir "${HOME}"
!define MUI_WELCOMEPAGE_TITLE "Install ZChip Auto"
!define MUI_WELCOMEPAGE_TEXT "ZChip Auto protects its own AI weights and checks supported local models while your PC is idle. Recovery creates a verified copy and keeps your model untouched.$\r$\n$\r$\nInstall once for this Windows account. Setup opens the monitor and enables startup at sign-in unless an entry already exists. No administrator access or downloads are needed.$\r$\n$\r$\nUse the monitor to pause or resume checks. To exit, choose Quit from the tray icon. Uninstall in Windows Settings whenever you like.$\r$\n$\r$\nFree for noncommercial use. Commercial terms apply."
!define MUI_WELCOMEPAGE_BUTTON "Install"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "ZChip Auto is ready"
!define MUI_FINISHPAGE_TEXT "Choose Finish to open the local monitor. You can open it again from the desktop, the Start menu or the ZChip tray icon.$\r$\n$\r$\nClosing the monitor leaves the app in the tray. Right-click its tray icon and choose Create verified ZIPs to archive local files."
!insertmacro MUI_PAGE_FINISH
!define MUI_UNWELCOMEPAGE_TITLE "Remove ZChip Auto?"
!define MUI_UNWELCOMEPAGE_TEXT "First, choose Quit from the ZChip tray icon.$\r$\n$\r$\nUninstall removes the app, its shortcuts and its sign-in entry. Your data, recovery records, model copies and backups stay on disk."
!insertmacro MUI_UNPAGE_WELCOME
!insertmacro MUI_UNPAGE_INSTFILES
!define MUI_UNFINISHPAGE_TITLE "ZChip Auto removed"
!define MUI_UNFINISHPAGE_TEXT "Local data and backups have been kept. Model files, recovery records and recovered copies stay in their original folders."
!insertmacro MUI_UNPAGE_FINISH
!insertmacro MUI_LANGUAGE "English"

; Hash only ordinary managed files using Windows' SHA-256 provider. An
; unreadable file or reparse point is never treated as owned by setup.
; Input: $R0 path. Output: $R1 Base64 digest or an empty string on error.
!macro HashFunction prefix
Function ${prefix}Digest
 StrCpy $R1 ""
 System::Call 'kernel32::GetFileAttributesW(w R0)i.R2'
 IntOp $R2 $R2 & 0x410
 StrCmp $R2 0 0 done
 System::Call 'kernel32::CreateFileW(w R0,i 0x80000000,i 1,p 0,i 3,i 0x80,p 0)p.R2'
 StrCmp $R2 -1 done
 System::Call 'kernel32::GetFileSizeEx(p R2,*l .R3)i.R4'
 StrCmp $R4 0 close
 ; Bound the file mapping even if a different file has replaced the original.
 System::Int64Op $R3 > 67108864
 Pop $R4
 StrCmp $R4 1 close
 System::Call 'kernel32::CreateFileMappingW(p R2,p 0,i 2,i 0,i 0,p 0)p.R4'
 StrCmp $R4 0 close
 System::Call 'kernel32::MapViewOfFile(p R4,i 4,i 0,i 0,i 0)p.R5'
 StrCmp $R5 0 unmap
 System::Alloc 32
 Pop $R6
 StrCmp $R6 0 release
 System::Call 'crypt32::CryptHashCertificate2(w "SHA256",i 0,p 0,p R5,i R3,p R6,*i 32)i.R7'
 ${If} $R7 != 0
   System::Call 'crypt32::CryptBinaryToStringW(p R6,i 32,i 0x40000001,w .R8,*i ${NSIS_MAX_STRLEN})i.R7'
   StrCmp $R7 0 +2
   StrCpy $R1 $R8
 ${EndIf}
 System::Free $R6
 release:
 System::Call 'kernel32::UnmapViewOfFile(p R5)'
 unmap:
 System::Call 'kernel32::CloseHandle(p R4)'
 close:
 System::Call 'kernel32::CloseHandle(p R2)'
 done:
FunctionEnd
!macroend
!insertmacro HashFunction ""
!insertmacro HashFunction "un."

!macro Remember path key
 StrCpy $R0 "${path}"
 Call Digest
 StrCmp $R1 "" write_failed
 ClearErrors
 WriteRegStr HKCU "${REGKEY}" "${key}" $R1
 IfErrors write_failed
!macroend

!macro CheckFile file
 ${If} ${FileExists} "$INSTDIR\${file}"
   StrCpy $R0 "$INSTDIR\${file}"
   Call Digest
   ReadRegStr $3 HKCU "${REGKEY}" "${file}"
   StrCmp $R1 "" conflict
   StrCmpS $R1 $3 0 conflict
 ${EndIf}
!macroend

!macro MakeLink folder key
 ${IfNot} ${FileExists} "${folder}\ZChip Auto.lnk"
   ClearErrors
   CreateShortcut "${folder}\ZChip Auto.lnk" "$INSTDIR\${APP}"
   ${IfNot} ${Errors}
     !insertmacro Remember "${folder}\ZChip Auto.lnk" "${key}"
   ${EndIf}
 ${EndIf}
!macroend

!macro RemoveOwned path key
 ReadRegStr $3 HKCU "${REGKEY}" "${key}"
 ${If} $3 != ""
   StrCpy $R0 "${path}"
   Call un.Digest
   ${If} $R1 S== $3
     Delete "${path}"
   ${EndIf}
 ${EndIf}
 DeleteRegValue HKCU "${REGKEY}" "${key}"
!macroend

!macro RejectJunction
 System::Call 'kernel32::GetFileAttributesW(w "$INSTDIR")i.r4'
 ${If} $4 != -1
   IntOp $4 $4 & 0x400
   StrCmp $4 0 0 conflict
 ${EndIf}
!macroend

Function .onInit
 ${IfNot} ${RunningX64}
   MessageBox MB_ICONSTOP "This installer requires 64-bit Windows." /SD IDOK
   Abort
 ${EndIf}
 SetRegView 64
 SetShellVarContext current
 StrCpy $INSTDIR "${HOME}"
FunctionEnd
Function un.onInit
 SetRegView 64
 SetShellVarContext current
 ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
 ReadRegStr $1 HKCU "${REGKEY}" "SetupOwner"
 ${If} $INSTDIR != "${HOME}"
 ${OrIf} $0 != $INSTDIR
 ${OrIf} $1 != "TalkToAI.ZChipAuto"
   MessageBox MB_ICONSTOP "This copy does not match the installation for your account." /SD IDOK
   Abort
 ${EndIf}
FunctionEnd

Section "ZChip Auto"
 StrCpy $INSTDIR "${HOME}"
 !insertmacro RejectJunction
 ; Distinguish a missing key from a foreign or inaccessible registration.
 System::Call 'advapi32::RegOpenKeyExW(p 0x80000001,w "${REGKEY}",i 0,i 0x101,*p .r3)i.r2'
 ${If} $2 == 2
   StrCpy $0 "new"
   IfFileExists "$INSTDIR\*.*" conflict
 ${Else}
   StrCmp $2 0 0 conflict
   System::Call 'advapi32::RegCloseKey(p r3)'
   ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
   ReadRegStr $3 HKCU "${REGKEY}" "SetupOwner"
   StrCmp $0 "$INSTDIR" 0 conflict
   StrCmp $3 "TalkToAI.ZChipAuto" 0 conflict
   !insertmacro CheckFile "${APP}"
   !insertmacro CheckFile "Uninstall.exe"
   !insertmacro CheckFile "zchip-readback.dll"
   !insertmacro CheckFile "LICENSE-GO.txt"
   !insertmacro CheckFile "NOTICE.txt"
   !insertmacro CheckFile "LICENSE.md"
 ${EndIf}
 ClearErrors
 SetOutPath "$INSTDIR"
 IfErrors write_failed
 SetOverwrite on
 DetailPrint "Preparing ZChip Auto for this account"
 ; Stage separately. Never truncate the live executable on a failed update.
 GetTempFileName $1 "$INSTDIR"
 IfErrors write_failed
 File /oname=$1 "${PAYLOAD}"
 IfErrors install_failed
 StrCpy $4 8
 StrCmp $0 "new" +2
 StrCpy $4 9
 retry:
 System::Call 'kernel32::MoveFileExW(w r1, w "$INSTDIR\${APP}", i r4)i.r2'
 ${If} $2 == 0
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Choose Quit from the ZChip tray icon and close any running copy before updating. Then select Retry." /SD IDCANCEL IDRETRY retry
    Goto install_failed
 ${EndIf}
 File /oname=zchip-readback.dll "${READBACK}"
 IfErrors write_failed
 File /oname=LICENSE-GO.txt "..\LICENSE-GO.txt"
 File /oname=NOTICE.txt "..\NOTICE.txt"
 File /oname=LICENSE.md "..\..\LICENSE.md"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 IfErrors write_failed
 !insertmacro Remember "$INSTDIR\${APP}" "${APP}"
 !insertmacro Remember "$INSTDIR\Uninstall.exe" "Uninstall.exe"
 !insertmacro Remember "$INSTDIR\zchip-readback.dll" "zchip-readback.dll"
 !insertmacro Remember "$INSTDIR\LICENSE-GO.txt" "LICENSE-GO.txt"
 !insertmacro Remember "$INSTDIR\NOTICE.txt" "NOTICE.txt"
 !insertmacro Remember "$INSTDIR\LICENSE.md" "LICENSE.md"
 ClearErrors
 WriteRegStr HKCU "${REGKEY}" "SetupOwner" "TalkToAI.ZChipAuto"
 WriteRegStr HKCU "${REGKEY}" "DisplayName" "ZChip Auto"
 WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "0.3.7"
 WriteRegStr HKCU "${REGKEY}" "Publisher" "TalkToAI"
 WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\${APP}"
 WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
 WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
 WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
 WriteRegDWORD HKCU "${REGKEY}" "EstimatedSize" 20500
 IfErrors write_failed
 ${If} $0 == "new"
   ; Keep all existing values, including empty strings and non-string data.
   System::Call 'advapi32::RegOpenKeyExW(p 0x80000001,w "${RUNKEY}",i 0,i 0x101,*p .r3)i.r2'
   ${If} $2 == 0
     System::Call 'advapi32::RegQueryValueExW(p r3,w "ZChip",p 0,p 0,p 0,p 0)i.r2'
     System::Call 'advapi32::RegCloseKey(p r3)'
   ${EndIf}
   ${If} $2 == 2
     ClearErrors
     WriteRegStr HKCU "${RUNKEY}" "ZChip" '"$INSTDIR\${APP}" run'
     IfErrors write_failed
     WriteRegDWORD HKCU "${REGKEY}" "OwnRun" 1
   ${EndIf}
   !ifdef QA_ROOT
     CreateDirectory "${START}"
     CreateDirectory "${DESK}"
   !endif
   !insertmacro MakeLink "${START}" "StartLink"
   !insertmacro MakeLink "${DESK}" "DeskLink"
 ${EndIf}
 Goto installed
 conflict:
   MessageBox MB_ICONSTOP "Setup found other files, a changed file or an open copy of ZChip Auto. Quit ZChip from the tray and check the installation folder before trying again. Setup left your files untouched." /SD IDOK
   SetErrorLevel 1
   Abort
 install_failed:
   Delete "$1"
 write_failed:
   SetErrorLevel 1
   Abort "Setup could not finish writing ZChip Auto."
 installed:
SectionEnd

!ifndef QA_ROOT
Function .onInstSuccess
 IfSilent +2
 ExecShell "open" "$INSTDIR\${APP}"
FunctionEnd
!endif

Section "Uninstall"
 !insertmacro RejectJunction
 remove_app:
 ${If} ${FileExists} "$INSTDIR\${APP}"
   ReadRegStr $3 HKCU "${REGKEY}" "${APP}"
   StrCpy $R0 "$INSTDIR\${APP}"
   Call un.Digest
   StrCmp $R1 "" locked
   StrCmpS $R1 $3 0 remove_links
   ClearErrors
   Delete "$INSTDIR\${APP}"
   IfErrors 0 remove_links
   locked:
   MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Choose Quit from the ZChip tray icon. Then select Retry." /SD IDCANCEL IDRETRY remove_app
   SetErrorLevel 1
   Abort
 ${EndIf}
 remove_links:
 ReadRegDWORD $1 HKCU "${REGKEY}" "OwnRun"
 ReadRegStr $0 HKCU "${RUNKEY}" "ZChip"
 ${If} $1 == 1
 ${AndIf} $0 S== '"$INSTDIR\${APP}" run'
   DeleteRegValue HKCU "${RUNKEY}" "ZChip"
 ${EndIf}
 !insertmacro RemoveOwned "${START}\ZChip Auto.lnk" "StartLink"
 !insertmacro RemoveOwned "${DESK}\ZChip Auto.lnk" "DeskLink"
 !insertmacro RemoveOwned "$INSTDIR\zchip-readback.dll" "zchip-readback.dll"
 !insertmacro RemoveOwned "$INSTDIR\LICENSE-GO.txt" "LICENSE-GO.txt"
 !insertmacro RemoveOwned "$INSTDIR\NOTICE.txt" "NOTICE.txt"
 !insertmacro RemoveOwned "$INSTDIR\LICENSE.md" "LICENSE.md"
 !insertmacro RemoveOwned "$INSTDIR\Uninstall.exe" "Uninstall.exe"
 DeleteRegValue HKCU "${REGKEY}" "${APP}"
 DeleteRegValue HKCU "${REGKEY}" "OwnRun"
 DeleteRegValue HKCU "${REGKEY}" "SetupOwner"
 DeleteRegValue HKCU "${REGKEY}" "DisplayName"
 DeleteRegValue HKCU "${REGKEY}" "DisplayVersion"
 DeleteRegValue HKCU "${REGKEY}" "Publisher"
 DeleteRegValue HKCU "${REGKEY}" "DisplayIcon"
 DeleteRegValue HKCU "${REGKEY}" "InstallLocation"
 DeleteRegValue HKCU "${REGKEY}" "UninstallString"
 DeleteRegValue HKCU "${REGKEY}" "NoModify"
 DeleteRegValue HKCU "${REGKEY}" "NoRepair"
 DeleteRegValue HKCU "${REGKEY}" "EstimatedSize"
 DeleteRegKey /ifempty HKCU "${REGKEY}"
 !ifdef QA_ROOT
   DeleteRegKey /ifempty HKCU "${RUNKEY}"
   DeleteRegKey /ifempty HKCU "Software\ZChipSetupQA\${QA_ID}"
   DeleteRegKey /ifempty HKCU "Software\ZChipSetupQA"
 !endif
 RMDir "$INSTDIR"
 Goto done
 conflict:
 SetErrorLevel 1
 Abort "Cannot remove ZChip Auto from a redirected install folder."
 done:
SectionEnd
