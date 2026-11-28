param(
    [string]$Device = 'emulator-5554',
    [int]$HostPort = 8080,
    [string]$Screenshots
)

$ErrorActionPreference = 'Stop'
$adb = (Get-Command adb -ErrorAction SilentlyContinue).Source
if (-not $adb -and $env:ANDROID_HOME) {
    $adb = Join-Path $env:ANDROID_HOME 'platform-tools/adb.exe'
}
if (-not $adb -and $env:LOCALAPPDATA) {
    $adb = Join-Path $env:LOCALAPPDATA 'Android/Sdk/platform-tools/adb.exe'
}
if (-not $adb) { throw 'ADB не найден. Добавьте platform-tools в PATH.' }

function DeviceCommand {
    $result = & $adb -s $Device @args
    if ($LASTEXITCODE -ne 0) { throw "ADB $($args[0]) завершился с кодом $LASTEXITCODE" }
    $result
}

function UiNode([string]$Pattern, [switch]$Scroll) {
    for ($attempt = 0; $attempt -lt 5; $attempt++) {
        DeviceCommand shell uiautomator dump /sdcard/vyruchi-smoke.xml | Out-Null
        $tree = [xml]((DeviceCommand shell cat /sdcard/vyruchi-smoke.xml) -join '')
        $match = $tree.SelectNodes('//node') | Where-Object {
            $_.'content-desc' -match $Pattern -or $_.text -match $Pattern -or $_.hint -match $Pattern
        } | Select-Object -First 1
        if ($match) { return $match }
        if ($Scroll) {
            DeviceCommand shell input swipe ($script:width / 2) ([int]($script:height * 0.80)) ($script:width / 2) ([int]($script:height * 0.35)) 360 | Out-Null
        } else {
            Start-Sleep -Milliseconds 300
        }
    }
    throw "На Android не найден элемент $Pattern"
}

function Tap([string]$Pattern, [switch]$Scroll) {
    $node = UiNode $Pattern -Scroll:$Scroll
    $bounds = [regex]::Match($node.bounds, '\[(\d+),(\d+)\]\[(\d+),(\d+)\]')
    $x = [int](([int]$bounds.Groups[1].Value + [int]$bounds.Groups[3].Value) / 2)
    $y = [int](([int]$bounds.Groups[2].Value + [int]$bounds.Groups[4].Value) / 2)
    DeviceCommand shell input tap $x $y | Out-Null
}

function Capture([string]$Name) {
    if (-not $Screenshots) { return }
    $target = Join-Path (Resolve-Path $Screenshots).Path $Name
    DeviceCommand shell screencap -p /sdcard/vyruchi-smoke.png | Out-Null
    DeviceCommand pull /sdcard/vyruchi-smoke.png $target | Out-Null
}

$size = [regex]::Match(((DeviceCommand shell wm size) -join ' '), '(\d+)x(\d+)(?!.*\d+x\d+)')
$script:width = [int]$size.Groups[1].Value
$script:height = [int]$size.Groups[2].Value
DeviceCommand reverse tcp:8080 "tcp:$HostPort" | Out-Null
DeviceCommand shell am force-stop ru.vyruchi.vyruchi | Out-Null
DeviceCommand shell am start -W -n ru.vyruchi.vyruchi/.MainActivity | Out-Null
Tap '^Открыть приложение$'
UiNode '^Ваши поручения$' | Out-Null
Capture '18-android-orders.png'
Tap '^Новое поручение$'
Tap '^Список покупок'
DeviceCommand shell input text 'Granola%s450%sg' | Out-Null
DeviceCommand shell input keyevent 4 | Out-Null
Tap '^Проверить поручение$' -Scroll
Tap '^К демо-оплате$' -Scroll
Tap '^Подтвердить демо-оплату$' -Scroll
UiNode '^Ищем помощника$' | Out-Null
Capture '19-android-funded.png'
Tap '^Отменить поручение$' -Scroll
UiNode '^Поручение закрыто$' | Out-Null
Write-Output 'Android: приложение открылось, создало, оплатило и отменило поручение через API.'
