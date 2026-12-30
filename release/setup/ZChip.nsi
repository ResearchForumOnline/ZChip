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
BrandingText "ZChip Auto  0.3.8   •   TalkToAI"
VIProductVersion "0.3.8.0"
VIAddVersionKey /LANG=1033 "ProductName" "ZChip Auto"
VIAddVersionKey /LANG=1033 "FileDescription" "ZChip Auto per-user setup"
VIAddVersionKey /LANG=1033 "FileVersion" "0.3.8"
VIAddVersionKey /LANG=1033 "ProductVersion" "0.3.8"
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

!include "digest.nsh"
!include "payload.nsh"
!insertmacro HashFunction ""
!insertmacro HashFunction "un."

!macro ReadManaged file id
 StrCpy $Old${id} ""
 ${If} $InstallType == "update"
   ReadRegStr $Old${id} HKCU "${REGKEY}" "${file}"
   ${If} ${FileExists} "$INSTDIR\${file}"
     StrCpy $R0 "$INSTDIR\${file}"
     Call Digest
     StrCmp $R1 "" conflict
     StrCmpS $R1 $Old${id} 0 conflict
   ${EndIf}
 ${EndIf}
!macroend

!macro RecordManaged file id
 ClearErrors
 WriteRegStr HKCU "${REGKEY}" "${file}" $New${id}
 IfErrors rollback
 StrCpy $Recorded${id} "yes"
!macroend

!macro RestoreManaged file id
 ${If} $Recorded${id} == "yes"
   ReadRegStr $3 HKCU "${REGKEY}" "${file}"
   ${If} $3 S== $New${id}
     ClearErrors
     ${If} $Old${id} == ""
       DeleteRegValue HKCU "${REGKEY}" "${file}"
     ${Else}
       WriteRegStr HKCU "${REGKEY}" "${file}" $Old${id}
     ${EndIf}
     ${If} ${Errors}
       StrCpy $RestoreFailed "yes"
     ${EndIf}
   ${Else}
     StrCpy $RestoreFailed "yes"
   ${EndIf}
 ${EndIf}
!macroend

!macro MakeLink folder key
 ${IfNot} ${FileExists} "${folder}\ZChip Auto.lnk"
   ClearErrors
   CreateShortcut "${folder}\ZChip Auto.lnk" "$INSTDIR\${APP}"
   ${IfNot} ${Errors}
     StrCpy $R0 "${folder}\ZChip Auto.lnk"
     Call Digest
     ${If} $R1 != ""
       WriteRegStr HKCU "${REGKEY}" "${key}" $R1
     ${EndIf}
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
   StrCpy $InstallType "new"
   IfFileExists "$INSTDIR\*.*" conflict
 ${Else}
   StrCmp $2 0 0 conflict
   System::Call 'advapi32::RegCloseKey(p r3)'
   ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
   ReadRegStr $3 HKCU "${REGKEY}" "SetupOwner"
   StrCmp $0 "$INSTDIR" 0 conflict
   StrCmp $3 "TalkToAI.ZChipAuto" 0 conflict
   StrCpy $InstallType "update"
 ${EndIf}
 !insertmacro EachPayload ReadManaged
 StrCpy $NewRegistration ""
 ClearErrors
 SetOutPath "$INSTDIR"
 IfErrors prepare_failed
 GetTempFileName $Stage "$INSTDIR"
 IfErrors prepare_failed
 Delete "$Stage"
 IfErrors prepare_failed
 System::Call 'kernel32::CreateDirectoryW(w "$Stage",p 0)i.r2'
 StrCmp $2 0 prepare_failed
 SetOutPath "$Stage"
 IfErrors rollback
 SetOverwrite on
 DetailPrint "Preparing all six managed files"
 File "/oname=new-${APP}" "${PAYLOAD}"
 File /oname=new-zchip-readback.dll "${READBACK}"
 File /oname=new-LICENSE-GO.txt "..\LICENSE-GO.txt"
 File /oname=new-NOTICE.txt "..\NOTICE.txt"
 File /oname=new-LICENSE.md "..\..\LICENSE.md"
 WriteUninstaller "$Stage\new-Uninstall.exe"
 IfErrors rollback
 SetOutPath "$INSTDIR"
 IfErrors rollback
 !insertmacro EachPayload PrepareItem
 ; Keep the program unavailable during the swap. A running copy will
 ; prevent the first move and leave the old installation in place.
 !insertmacro BackupPayload
 !insertmacro EachPayload CommitItem

 ; Updates keep the existing registration and sign-in preferences.
 ; DisplayVersion is the final mandatory write.
 !insertmacro EachPayload RecordManaged
 ClearErrors
 ${If} $InstallType == "new"
   StrCpy $NewRegistration "yes"
   WriteRegStr HKCU "${REGKEY}" "SetupOwner" "TalkToAI.ZChipAuto"
   WriteRegStr HKCU "${REGKEY}" "DisplayName" "ZChip Auto"
   WriteRegStr HKCU "${REGKEY}" "Publisher" "TalkToAI"
   WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\${APP}"
   WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
   WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
   WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
   WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
   WriteRegDWORD HKCU "${REGKEY}" "EstimatedSize" 20500
   IfErrors rollback
 ${EndIf}
 WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "0.3.8"
 IfErrors rollback
 !insertmacro EachPayload CleanItem
 RMDir "$Stage"
 ${If} $InstallType == "new"
   ; Keep all existing values, including empty strings and non-string data.
   System::Call 'advapi32::RegOpenKeyExW(p 0x80000001,w "${RUNKEY}",i 0,i 0x101,*p .r3)i.r2'
   ${If} $2 == 0
     System::Call 'advapi32::RegQueryValueExW(p r3,w "ZChip",p 0,p 0,p 0,p 0)i.r2'
     System::Call 'advapi32::RegCloseKey(p r3)'
   ${EndIf}
   ${If} $2 == 2
     ClearErrors
     WriteRegStr HKCU "${RUNKEY}" "ZChip" '"$INSTDIR\${APP}" run'
     IfErrors +2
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
 rollback:
   SetOutPath "$INSTDIR"
   StrCpy $RestoreFailed ""
   !insertmacro EachPayload RestoreItem
   !insertmacro EachPayload RestoreManaged
   ${If} $NewRegistration == "yes"
     DeleteRegValue HKCU "${REGKEY}" "SetupOwner"
     DeleteRegValue HKCU "${REGKEY}" "DisplayName"
     DeleteRegValue HKCU "${REGKEY}" "Publisher"
     DeleteRegValue HKCU "${REGKEY}" "DisplayIcon"
     DeleteRegValue HKCU "${REGKEY}" "InstallLocation"
     DeleteRegValue HKCU "${REGKEY}" "UninstallString"
     DeleteRegValue HKCU "${REGKEY}" "NoModify"
     DeleteRegValue HKCU "${REGKEY}" "NoRepair"
     DeleteRegValue HKCU "${REGKEY}" "EstimatedSize"
   ${EndIf}
   ${If} $InstallType == "new"
     DeleteRegKey /ifempty HKCU "${REGKEY}"
   ${EndIf}
   SetErrorLevel 1
   ${If} $RestoreFailed == "yes"
     MessageBox MB_ICONSTOP "Setup could not restore every item. Close ZChip and preserve the recovery folder: $Stage" /SD IDOK
     Abort
   ${EndIf}
   !insertmacro EachPayload CleanItem
   RMDir "$Stage"
   ${If} $InstallType == "new"
     SetOutPath "$TEMP"
     RMDir "$INSTDIR"
   ${EndIf}
   MessageBox MB_ICONSTOP "Setup could not finish. Changes to the application files were undone. Quit ZChip from the tray and close any running copy before trying again." /SD IDOK
   Abort
 prepare_failed:
   SetErrorLevel 1
   Abort "Setup could not prepare a temporary folder for ZChip Auto."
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
