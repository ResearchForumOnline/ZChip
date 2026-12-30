@echo off
setlocal EnableExtensions DisableDelayedExpansion
set "tool=%~dp0ZChip Auto.exe"
set "ZCHIP_DATA_DIR=%~dp0ZChip workspace\profile"
set "TEMP=%~dp0ZChip workspace\temp"
set "TMP=%TEMP%"
set "TMPDIR=%TEMP%"
set "output=%~dp0ZChip archives"
if "%~1"=="" goto usage
if not "%~9"=="" goto tooMany
if not exist "%tool%" goto missing
if not exist "%ZCHIP_DATA_DIR%\" mkdir "%ZCHIP_DATA_DIR%"
if not exist "%TEMP%\" mkdir "%TEMP%"
if not exist "%output%\" mkdir "%output%"
if not exist "%ZCHIP_DATA_DIR%\" goto directoryError
if not exist "%TEMP%\" goto directoryError
if not exist "%output%\" goto directoryError
echo ZChip Auto  -  Quiet ZIPs
echo Only this ZIP job runs at below-normal priority. It may take longer.
echo Saving one verified ZIP per file in "%output%"
rem Quote each path individually. The end-of-options marker keeps filenames
rem separate from switches. Never interpret dropped input as another command.
if "%~2"=="" goto files1
if "%~3"=="" goto files2
if "%~4"=="" goto files3
if "%~5"=="" goto files4
if "%~6"=="" goto files5
if "%~7"=="" goto files6
if "%~8"=="" goto files7
:files8
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3" "%~4" "%~5" "%~6" "%~7" "%~8"
goto result
:files7
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3" "%~4" "%~5" "%~6" "%~7"
goto result
:files6
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3" "%~4" "%~5" "%~6"
goto result
:files5
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3" "%~4" "%~5"
goto result
:files4
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3" "%~4"
goto result
:files3
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2" "%~3"
goto result
:files2
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1" "%~2"
goto result
:files1
start "" /b /wait /belownormal "%tool%" archive -o "%output%" -- "%~1"
goto result
:result
set "rc=%errorlevel%"
if not "%rc%"=="0" goto failed
echo Done. Earlier ZIPs and original files are kept.
exit /b 0

:usage
echo ZChip Auto  -  Quiet ZIPs
echo Drop one to eight local files onto this launcher to create verified ZIPs.
echo Each file gets its own ZIP. Existing files are never overwritten.
echo Open "%output%" to find the results.
echo Quiet ZIPs gives other work priority. ZIPs may finish later.
echo This command has no effect on other tasks after it finishes.
pause
exit /b 0

:tooMany
echo Select no more than eight files at a time.
pause
exit /b 2
:missing
echo Extract the full portable kit. Keep this command next to ZChip Auto.exe.
pause
exit /b 2
:directoryError
echo Could not prepare the profile, temporary folder or output folder beside this command.
pause
exit /b 1
:failed
echo ZChip stopped. Check the message above. Earlier verified ZIPs are kept.
pause
exit /b %rc%
