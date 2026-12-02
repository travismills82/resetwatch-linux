param (
    [Parameter(Mandatory)]
    [string] $Executable
)

$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path -LiteralPath $Executable).Path

Add-Type @'
using System;
using System.Runtime.InteropServices;

public static class ResetWatchSmokeNative {
    [DllImport("user32.dll", SetLastError = true)]
    public static extern IntPtr GetDlgItem(IntPtr window, int control);

    [DllImport("user32.dll")]
    public static extern bool IsWindowVisible(IntPtr window);

    [DllImport("user32.dll", SetLastError = true)]
    public static extern bool PostMessageW(IntPtr window, uint message, UIntPtr wParam, IntPtr lParam);
}
'@

function Wait-ForCondition {
    param ([scriptblock] $Condition, [string] $Description)
    $deadline = [DateTime]::UtcNow.AddSeconds(15)
    do {
        if (& $Condition) { return }
        Start-Sleep -Milliseconds 100
    } while ([DateTime]::UtcNow -lt $deadline)
    throw "Timed out waiting for $Description"
}

function Send-AppCommand {
    param ([IntPtr] $Window, [uint32] $Command)
    # WM_COMMAND carries the menu or control identifier in the low word.
    if (-not [ResetWatchSmokeNative]::PostMessageW($Window, 0x0111, [UIntPtr]::new($Command), [IntPtr]::Zero)) {
        throw "Could not post ResetWatch command $Command"
    }
}

$sandbox = Join-Path ([IO.Path]::GetTempPath()) ("resetwatch-win-smoke-" + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $sandbox
$start = [Diagnostics.ProcessStartInfo]::new($exe)
$start.UseShellExecute = $false
$start.WorkingDirectory = $sandbox
$start.Environment['LOCALAPPDATA'] = $sandbox
$start.Environment['HTTP_PROXY'] = 'http://127.0.0.1:1'
$start.Environment['HTTPS_PROXY'] = 'http://127.0.0.1:1'
$start.Environment['NO_PROXY'] = ''

$app = $null
$duplicate = $null
try {
    $app = [Diagnostics.Process]::Start($start)
    Wait-ForCondition -Description 'the visible ResetWatch dashboard' -Condition {
        $app.Refresh()
        if ($app.HasExited) { throw "ResetWatch exited before creating a window with code $($app.ExitCode)" }
        $app.MainWindowHandle -ne [IntPtr]::Zero
    }
    $window = $app.MainWindowHandle
    if ($app.MainWindowTitle -ne 'ResetWatch - AI usage reset alerts') {
        throw "Unexpected main window title: $($app.MainWindowTitle)"
    }

    $dashboardList = [ResetWatchSmokeNative]::GetDlgItem($window, 100)
    $settingsButton = [ResetWatchSmokeNative]::GetDlgItem($window, 109)
    $saveSettings = [ResetWatchSmokeNative]::GetDlgItem($window, 104)
    if ($dashboardList -eq [IntPtr]::Zero -or $settingsButton -eq [IntPtr]::Zero -or $saveSettings -eq [IntPtr]::Zero) {
        throw 'The Windows dashboard or settings controls were not created.'
    }
    if (-not [ResetWatchSmokeNative]::IsWindowVisible($dashboardList) -or [ResetWatchSmokeNative]::IsWindowVisible($saveSettings)) {
        throw 'Unexpected initial Windows dashboard visibility.'
    }

    Send-AppCommand -Window $window -Command 109
    Wait-ForCondition -Description 'the visible settings controls' -Condition {
        [ResetWatchSmokeNative]::IsWindowVisible($saveSettings) -and -not [ResetWatchSmokeNative]::IsWindowVisible($dashboardList)
    }
    Send-AppCommand -Window $window -Command 109
    Wait-ForCondition -Description 'the restored dashboard controls' -Condition {
        [ResetWatchSmokeNative]::IsWindowVisible($dashboardList) -and -not [ResetWatchSmokeNative]::IsWindowVisible($saveSettings)
    }

    $duplicate = [Diagnostics.Process]::Start($start)
    if (-not $duplicate.WaitForExit(5000) -or $duplicate.ExitCode -ne 0) {
        throw 'A second ResetWatch launch did not exit cleanly.'
    }
    $app.Refresh()
    if ($app.HasExited -or $app.MainWindowHandle -ne $window) {
        throw 'The original ResetWatch dashboard did not survive the duplicate launch.'
    }

    Send-AppCommand -Window $window -Command 108
    if (-not $app.WaitForExit(5000) -or $app.ExitCode -ne 0) {
        throw 'ResetWatch did not exit cleanly from its Quit command.'
    }
    if (-not (Test-Path -LiteralPath (Join-Path $sandbox 'ResetWatch/config.json') -PathType Leaf)) {
        throw 'ResetWatch did not write an isolated Windows configuration.'
    }
    Write-Output 'Windows GUI launch, settings, single instance, and quit passed.'
} finally {
    foreach ($process in @($duplicate, $app)) {
        if ($null -ne $process) {
            if (-not $process.HasExited) {
                $process.Kill()
                $null = $process.WaitForExit(5000)
            }
            $process.Dispose()
        }
    }
    Remove-Item -LiteralPath $sandbox -Recurse -Force
}
