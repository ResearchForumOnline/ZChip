; File-only fixture. It cannot install ZChip, edit startup or open the registry.
Unicode true
RequestExecutionLevel user
SilentInstall silent
AutoCloseWindow true
OutFile "${TEST_OUTPUT}"
Name "ZChip payload rollback test"
!include "LogicLib.nsh"
!include "digest.nsh"
!define APP "ZChip Auto.exe"
!include "payload.nsh"
!insertmacro HashFunction ""

!macro FixtureOwner file id
 StrCpy $R0 "$INSTDIR\${file}"
 Call Digest
 StrCpy $Old${id} $R1
!macroend

Section
 StrCpy $INSTDIR "$EXEDIR\synthetic"
 StrCpy $Stage "$INSTDIR\stage"
 StrCpy $InstallType "test"
 StrCpy $NewRegistration ""
 StrCpy $RestoreFailed ""
 IfFileExists "$Stage\fixture-marker.txt" +3
 SetErrorLevel 9
 Quit
 !insertmacro EachPayload FixtureOwner
 !insertmacro EachPayload PrepareItem
 !insertmacro BackupPayload
 ${If} ${FileExists} "$INSTDIR\simulate-partial.txt"
   ; Lose the fourth staged file after the original has been backed up.
   ; The first three replacements will already be live when commit fails.
   Delete "$Stage\new-Uninstall.exe"
 ${EndIf}
 !insertmacro EachPayload CommitItem
 ${If} ${FileExists} "$INSTDIR\simulate-changed.txt"
   FileOpen $5 "$INSTDIR\NOTICE.txt" w
   FileWrite $5 "changed by another writer"
   FileClose $5
   Goto rollback
 ${EndIf}
 IfFileExists "$INSTDIR\simulate-failure.txt" rollback
 !insertmacro EachPayload CleanItem
 SetErrorLevel 0
 Quit

 rollback:
 !insertmacro EachPayload RestoreItem
 ${If} $RestoreFailed == "yes"
   SetErrorLevel 2
 ${Else}
   !insertmacro EachPayload CleanItem
   SetErrorLevel 1
 ${EndIf}
SectionEnd
