!include "MUI2.nsh"

!ifndef APP_VERSION
  !define APP_VERSION "0.1.0"
!endif

Name "Myaaw"
OutFile "${OUT_INSTALLER}"
Unicode True
InstallDir "$LOCALAPPDATA\Programs\Myaaw"
InstallDirRegKey HKCU "Software\Myaaw" "InstallDir"
RequestExecutionLevel user

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\Myaaw.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Launch Myaaw"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Section "Install"
  SetOutPath "$INSTDIR"
  File "/oname=Myaaw.exe" "${SOURCE_EXE}"

  WriteRegStr HKCU "Software\Myaaw" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "DisplayName" "Myaaw"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "Publisher" "Myaaw"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "DisplayIcon" "$INSTDIR\Myaaw.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw" "NoRepair" 1

  CreateDirectory "$SMPROGRAMS\Myaaw"
  CreateShortcut "$SMPROGRAMS\Myaaw\Myaaw.lnk" "$INSTDIR\Myaaw.exe"
  CreateShortcut "$DESKTOP\Myaaw.lnk" "$INSTDIR\Myaaw.exe"

  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$DESKTOP\Myaaw.lnk"
  Delete "$SMPROGRAMS\Myaaw\Myaaw.lnk"
  RMDir "$SMPROGRAMS\Myaaw"
  Delete "$INSTDIR\Myaaw.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Myaaw"
  DeleteRegKey HKCU "Software\Myaaw"
SectionEnd
