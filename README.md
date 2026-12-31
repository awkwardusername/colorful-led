# colorful-led

Zero-dependency, pure-userspace Windows HID CLI tool for controlling static ARGB/RGB lighting on the **Colorful CVN B650M GAMING FROZEN V14** motherboard (`USB\VID_2F4C&PID_1000`, `iGameMBoard_JW_X570`).

- **Zero kernel drivers** (pure Win32 `setupapi.dll` + `hid.dll` + `kernel32.dll` `WriteFile`, loaded from `System32`)
- **Zero background daemon** (sets hardware-latched frame and exits in `<50ms`)
- **Zero CGO / runtime dependencies** (single static Go binary)

## Compatible Windows Versions

Supports **64-bit (x64) Windows 10, Windows 11, and Windows Server 2016 or newer** (minimum OS build `10240` for client, `14393` for server, per Go 1.24+). Because no kernel driver (`WinRing0`, etc.) is used, it works with **Secure Boot**, **Core Isolation / Memory Integrity (HVCI)**, and the **Microsoft Vulnerable Driver Blocklist** enabled.

| Edition | Compatible Versions & OS Builds (x64) |
| --- | --- |
| **Windows 10** | `1507` (10240 / LTSB 2015), `1511` (10586), `1607` (14393 / LTSB 2016), `1703` (15063), `1709` (16299), `1803` (17134), `1809` (17763 / LTSC 2019), `1903` (18362), `1909` (18363), `2004` (19041), `20H2` (19042), `21H1` (19043), `21H2` (19044 / LTSC 2021), `22H2` (19045) |
| **Windows 11** | `21H2` (22000), `22H2` (22621), `23H2` (22631), `24H2` (26100 / LTSC 2024), `25H2` (26200) and newer |
| **Windows Server** | `2016` (14393), `2019` (17763), `2022` (20348), `2025` (26100) and newer |

Windows 8.1 / Server 2012 R2 (build `9600`) and earlier are not supported (Go 1.21+ runtime minimum is Windows 10 / Server 2016).

## Build

Requires Go 1.24+ on Windows:

```powershell
$env:CGO_ENABLED = "0"
go test -v ./...
go build -ldflags="-s -w" -o colorful-led.exe .
```

## Usage

### Inspect connected Colorful HID interfaces
```powershell
.\colorful-led.exe list
```

### Set static color
```powershell
# Static white at 39% brightness across all 200 LED slots (12V/5V headers + onboard)
.\colorful-led.exe static --color FFFFFF --brightness 39

# Accepts RRGGBB, #RRGGBB, 0xRRGGBB, or R,G,B
.\colorful-led.exe static --color "#00FBFF" --brightness 50
.\colorful-led.exe static --color "255,255,255" --brightness 39 --leds 100

# Preview exact 65-byte HID Output Reports without writing to hardware
.\colorful-led.exe static --color FFFFFF --brightness 39 --dry-run

# Optional: persist to motherboard EEPROM across full power-off (100ms delay + save command)
.\colorful-led.exe static --color FFFFFF --brightness 39 --save
```

### Turn motherboard LEDs off
```powershell
.\colorful-led.exe off
.\colorful-led.exe off --dry-run
```

## Protocol Summary (`VID_2F4C&PID_1000`)

- **Target HID interface**: `MI_02` (`Product="COLORFUL"`, `UsagePage=0xFF01`, `Usage=0x0001`, `OutputReportByteLength=65`, `FeatureReportByteLength=0`). `MI_01` (`UsagePage=0xFF00`) and `MI_00` (keyboard) are ignored.
- **Transport**: 65-byte HID Output Reports via Win32 `WriteFile` (Report ID `0x00` + 64-byte zero-padded payload).
- **Static color (`CMD 0x88`)**: 10 data packets (`00 01 00 88 <00..09>` + `20 × [R, G, B]`, host-scaled brightness) + 1 latch packet (`00 01 00 88 FF` + 60 zero bytes). The MCU holds the last committed frame after process exit.
  - 200-LED zone layout: `12V_1` `[0]`, `12V_2` `[1]`, onboard `[2..19]`, `5V_1` `[20..79]`, `5V_2` `[80..139]`, `5V_3` `[140..199]`.
- **Hardware OFF (`CMD 0x00`)**: 1 packet (`00 01 00 00` + 61 zero bytes).
- **Save to EEPROM (`--save`)**: `100ms` delay + 1 packet (`00 05 01 33 55 77 AA CC FF` + 56 zero bytes).

## Sample Windows Task Scheduler Logon Task

Runs silently at logon and exits immediately (no console window, no background service):

```powershell
$action    = New-ScheduledTaskAction -Execute "C:\Tools\RGB\colorful-led.exe" `
                 -Argument "static --color FFFFFF --brightness 39"
$trigger   = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -UserId "NT AUTHORITY\SYSTEM" -LogonType ServiceAccount -RunLevel Highest
$settings  = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries `
                 -ExecutionTimeLimit (New-TimeSpan -Minutes 1)

Register-ScheduledTask -TaskName "Colorful-Motherboard-RGB" `
    -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force
```
