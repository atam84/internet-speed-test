; installer.nsi — NSIS installer for Internet Speed Test
; Compile: makensis installer.nsi
; Requires: NSIS 3.x + EnVar plugin (https://nsis.sourceforge.io/EnVar_plug-in)

Unicode True

!define APPNAME    "Internet Speed Test"
!define APPID      "com.speedtest"
!define PUBLISHER  "speedtest"
!define INSTDIR_REG "Software\${APPID}"

; VERSION and OUTDIR are injected by package.sh via -D flags:
;   makensis -DVERSION=1.0.0 -DBINDIR=path\to\bins installer.nsi

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef BINDIR
  !define BINDIR "."
!endif

Name            "${APPNAME} ${VERSION}"
OutFile         "speedtest-${VERSION}-windows-amd64-setup.exe"
InstallDir      "$PROGRAMFILES64\SpeedTest"
InstallDirRegKey HKCU "${INSTDIR_REG}" "InstallPath"
RequestExecutionLevel admin
SetCompressor   /SOLID lzma

!include "MUI2.nsh"
!include "Sections.nsh"

; ── MUI pages ─────────────────────────────────────────────────────────────
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE  "Welcome to ${APPNAME} ${VERSION}"
!define MUI_FINISHPAGE_RUN     "$INSTDIR\speedtest-gui.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Launch Speed Test GUI"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE   "..\..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

; ── Sections ──────────────────────────────────────────────────────────────
SectionGroup /e "Applications" SecGrpApps

Section "CLI (speedtest.exe)" SecCLI
    SectionIn RO   ; always installed
    SetOutPath "$INSTDIR"
    File "${BINDIR}\speedtest-windows-amd64.exe"
    Rename "$INSTDIR\speedtest-windows-amd64.exe" "$INSTDIR\speedtest.exe"

    ; Add install dir to user PATH
    EnVar::SetHKCU
    EnVar::AddValue "PATH" "$INSTDIR"

    ; Uninstaller
    WriteUninstaller "$INSTDIR\Uninstall.exe"
    WriteRegStr HKCU "${INSTDIR_REG}" "InstallPath" "$INSTDIR"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}" \
        "DisplayName"    "${APPNAME}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}" \
        "UninstallString" "$INSTDIR\Uninstall.exe"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}" \
        "DisplayVersion"  "${VERSION}"
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}" \
        "Publisher"       "${PUBLISHER}"
SectionEnd

Section "GUI (speedtest-gui.exe)" SecGUI
    SetOutPath "$INSTDIR"
    File "${BINDIR}\speedtest-gui-windows-amd64.exe"
    Rename "$INSTDIR\speedtest-gui-windows-amd64.exe" "$INSTDIR\speedtest-gui.exe"

    CreateDirectory "$SMPROGRAMS\SpeedTest"
    CreateShortCut  "$SMPROGRAMS\SpeedTest\SpeedTest GUI.lnk"    "$INSTDIR\speedtest-gui.exe"
    CreateShortCut  "$DESKTOP\SpeedTest GUI.lnk"                  "$INSTDIR\speedtest-gui.exe"
SectionEnd

Section "Widget (speedtest-widget.exe)" SecWidget
    SetOutPath "$INSTDIR"
    File "${BINDIR}\speedtest-widget-windows-amd64.exe"
    Rename "$INSTDIR\speedtest-widget-windows-amd64.exe" "$INSTDIR\speedtest-widget.exe"

    CreateDirectory "$SMPROGRAMS\SpeedTest"
    CreateShortCut  "$SMPROGRAMS\SpeedTest\SpeedTest Widget.lnk" "$INSTDIR\speedtest-widget.exe"
    CreateShortCut  "$SMSTARTUP\SpeedTest Widget.lnk"            "$INSTDIR\speedtest-widget.exe"
SectionEnd

SectionGroupEnd

; ── Component descriptions ────────────────────────────────────────────────
!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCLI}    "Command-line speed test with --text, --tui, gaming, and streaming modes."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecGUI}    "Full graphical interface with Standard, Gaming, and Streaming test tabs."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecWidget} "Compact desktop widget that auto-refreshes every 5 minutes."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; ── Uninstaller ───────────────────────────────────────────────────────────
Section "Uninstall"
    Delete "$INSTDIR\speedtest.exe"
    Delete "$INSTDIR\speedtest-gui.exe"
    Delete "$INSTDIR\speedtest-widget.exe"
    Delete "$INSTDIR\Uninstall.exe"

    Delete "$DESKTOP\SpeedTest GUI.lnk"
    Delete "$SMPROGRAMS\SpeedTest\*.lnk"
    Delete "$SMSTARTUP\SpeedTest Widget.lnk"
    RMDir  "$SMPROGRAMS\SpeedTest"
    RMDir  "$INSTDIR"

    EnVar::SetHKCU
    EnVar::DeleteValue "PATH" "$INSTDIR"

    DeleteRegKey HKCU "${INSTDIR_REG}"
    DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}"
SectionEnd
