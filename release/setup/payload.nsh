; A private, same-volume stage holds both versions until ownership
; metadata has been committed. All renames refuse to replace a file.
Var Stage
Var RestoreFailed
Var InstallType
Var NewRegistration

!macro EachPayload operation
 !insertmacro ${operation} "LICENSE-GO.txt" GoNotice
 !insertmacro ${operation} "NOTICE.txt" Notice
 !insertmacro ${operation} "LICENSE.md" License
 !insertmacro ${operation} "Uninstall.exe" Uninst
 !insertmacro ${operation} "zchip-readback.dll" Library
 !insertmacro ${operation} "${APP}" Program
!macroend

!macro DeclareItem file id
 Var Old${id}
 Var New${id}
 Var Copied${id}
 Var Recorded${id}
!macroend
!insertmacro EachPayload DeclareItem

; Move the application first to detect a running copy before touching
; supporting files. Commit and restore the program last.
!macro BackupPayload
 !insertmacro BackupItem "${APP}" Program
 !insertmacro BackupItem "Uninstall.exe" Uninst
 !insertmacro BackupItem "zchip-readback.dll" Library
 !insertmacro BackupItem "LICENSE-GO.txt" GoNotice
 !insertmacro BackupItem "NOTICE.txt" Notice
 !insertmacro BackupItem "LICENSE.md" License
!macroend

!macro PrepareItem file id
 StrCpy $Copied${id} ""
 StrCpy $Recorded${id} ""
 StrCpy $R0 "$Stage\new-${file}"
 Call Digest
 StrCmp $R1 "" rollback
 StrCpy $New${id} $R1
!macroend

!macro BackupItem file id
 ${If} ${FileExists} "$INSTDIR\${file}"
   StrCpy $R0 "$INSTDIR\${file}"
   Call Digest
   StrCmp $R1 "" rollback
   StrCmpS $R1 $Old${id} 0 rollback
   System::Call 'kernel32::MoveFileExW(w "$INSTDIR\${file}", w "$Stage\old-${file}", i 8)i.r2'
   StrCmp $2 0 rollback
 ${EndIf}
!macroend

!macro CommitItem file id
 System::Call 'kernel32::MoveFileExW(w "$Stage\new-${file}", w "$INSTDIR\${file}", i 8)i.r2'
 StrCmp $2 0 rollback
 StrCpy $Copied${id} "yes"
 StrCpy $R0 "$INSTDIR\${file}"
 Call Digest
 StrCmpS $R1 $New${id} 0 rollback
!macroend

!macro RestoreItem file id
 ; Never roll back over a different file created after the swap.
 ${If} $Copied${id} == "yes"
   StrCpy $R0 "$INSTDIR\${file}"
   Call Digest
   ${If} $R1 S== $New${id}
     System::Call 'kernel32::MoveFileExW(w "$INSTDIR\${file}", w "$Stage\new-${file}", i 8)i.r2'
     ${If} $2 == 0
       StrCpy $RestoreFailed "yes"
     ${EndIf}
   ${Else}
     StrCpy $RestoreFailed "yes"
   ${EndIf}
 ${EndIf}
 ${If} ${FileExists} "$Stage\old-${file}"
   StrCpy $R0 "$Stage\old-${file}"
   Call Digest
   ${If} $R1 S== $Old${id}
     System::Call 'kernel32::MoveFileExW(w "$Stage\old-${file}", w "$INSTDIR\${file}", i 8)i.r2'
     ${If} $2 == 0
       StrCpy $RestoreFailed "yes"
     ${EndIf}
   ${Else}
     StrCpy $RestoreFailed "yes"
   ${EndIf}
 ${EndIf}
!macroend

!macro CleanItem file id
 Delete "$Stage\new-${file}"
 Delete "$Stage\old-${file}"
!macroend
