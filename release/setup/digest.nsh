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
