# colorful-led

Zero-dependency, pure-userspace Windows HID CLI for controlling static ARGB/RGB lighting on the **Colorful CVN B650M GAMING FROZEN V14** motherboard (`USB\VID_2F4C&PID_1000`, `iGameMBoard_JW_X570`).

- **No kernel drivers** — uses Win32 `setupapi.dll`, `hid.dll`, and `kernel32.dll` (`WriteFile`) loaded explicitly from `System32` (`LOAD_LIBRARY_SEARCH_SYSTEM32`).
- **No background daemon** — writes a hardware-latched frame and exits in `<50 ms`.
- **Single static binary** — pure Go (`CGO_ENABLED=0`), no runtime dependencies.

## Compatibility

Targets **64-bit (x64) Windows** only (Go 1.24+ requires Windows 10 build `10240` or Windows Server 2016 build `14393` and newer). Works with **Secure Boot**, **Core Isolation / Memory Integrity (HVCI)**, and the **Microsoft Vulnerable Driver Blocklist** enabled.

### Windows 11 (x64)

| Version | OS Build | Channel |
| --- | --- | --- |
| `21H2` | `22000` | General Availability |
| `22H2` | `22621` | General Availability |
| `23H2` | `22631` | General Availability |
| `24H2` | `26100` | General Availability / LTSC 2024 |
| `25H2`+ | `26200`+ | General Availability |

### Windows 10 (x64)

| Version | OS Build | Channel |
| --- | --- | --- |
| `1507` | `10240` | General Availability / LTSB 2015 |
| `1511` | `10586` | General Availability |
| `1607` | `14393` | General Availability / LTSB 2016 |
| `1703` | `15063` | General Availability |
| `1709` | `16299` | General Availability |
| `1803` | `17134` | General Availability |
| `1809` | `17763` | General Availability / LTSC 2019 |
| `1903` | `18362` | General Availability |
| `1909` | `18363` | General Availability |
| `2004` | `19041` | General Availability |
| `20H2` | `19042` | General Availability |
| `21H1` | `19043` | General Availability |
| `21H2` | `19044` | General Availability / LTSC 2021 |
| `22H2` | `19045` | General Availability |

### Windows Server (x64)

| Edition | OS Build |
| --- | --- |
| Windows Server 2016 | `14393` |
| Windows Server 2019 | `17763` |
| Windows Server 2022 | `20348` |
| Windows Server 2025+ | `26100`+ |

> **Unsupported:** Windows 8.1 / Windows Server 2012 R2 (build `9600`) and earlier.

## Build

Requires Go 1.24+ on Windows:

```powershell
$env:CGO_ENABLED = "0"
go test -v ./...
go build -ldflags="-s -w" -o colorful-led.exe .
```

## Usage

| Command | Flags | Description |
| --- | --- | --- |
| `list` | `--all`, `--vid <hex>`, `--pid <hex>` | Inspect connected HID interfaces (defaults to `VID 2F4C`) |
| `static` | `--color <val>` *(required)*, `--brightness 0..100`, `--leds 0..200`, `--save`, `--dry-run` | Set hardware-latched static color across LEDs |
| `off` | `--save`, `--dry-run` | Turn motherboard LEDs off |

### Inspect Connected HID Interfaces

```powershell
.\colorful-led.exe list
```

### Set Static Color

```powershell
# Static white at 39% brightness across all 200 LED slots (12V/5V headers + onboard)
.\colorful-led.exe static --color FFFFFF --brightness 39

# Accepts RRGGBB, #RRGGBB, 0xRRGGBB, or R,G,B
.\colorful-led.exe static --color "#00FBFF" --brightness 50
.\colorful-led.exe static --color "255,255,255" --brightness 39 --leds 100

# Preview exact 65-byte HID Output Reports without writing to hardware
.\colorful-led.exe static --color FFFFFF --brightness 39 --dry-run

# Persist to motherboard EEPROM across full power-off (100 ms delay + save packet)
.\colorful-led.exe static --color FFFFFF --brightness 39 --save
```

### Turn LEDs Off

```powershell
.\colorful-led.exe off
.\colorful-led.exe off --dry-run
```

## Protocol Summary (`VID_2F4C&PID_1000`)

- **Target interface:** `MI_02` (`Product="COLORFUL"`, `UsagePage=0xFF01`, `Usage=0x0001`, `OutputReportByteLength=65`, `FeatureReportByteLength=0`). `MI_01` (`UsagePage=0xFF00`) and `MI_00` (keyboard) are ignored.
- **Transport:** 65-byte HID Output Reports via Win32 `WriteFile` (Report ID `0x00` + 64-byte zero-padded payload).

### Reports

| Operation | Packets | Wire Format (65 bytes, zero-padded) |
| --- | --- | --- |
| Static color data (`CMD 0x88`) | 10 (`0x00..0x09`) | `00 01 00 88 <idx>` + `20 × [R, G, B]` (host-scaled brightness) |
| Static color latch (`CMD 0x88`) | 1 | `00 01 00 88 FF` + 60 zero bytes (MCU holds frame after exit) |
| Hardware OFF (`CMD 0x00`) | 1 | `00 01 00 00` + 61 zero bytes |
| Save to EEPROM (`--save`) | 1 (after `100 ms` delay) | `00 05 01 33 55 77 AA CC FF` + 56 zero bytes |

### 200-LED Zone Layout

| Zone | LED Indices | Count |
| --- | --- | --- |
| `12V_1` | `0` | 1 |
| `12V_2` | `1` | 1 |
| Onboard | `2..19` | 18 |
| `5V_1` | `20..79` | 60 |
| `5V_2` | `80..139` | 60 |
| `5V_3` | `140..199` | 60 |

## Windows Task Scheduler Logon Task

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

## License

Licensed under the **MIT + NO CLAUDE License (MITNC-1.0)** (`LicenseRef-MITNC-1.0`). See [LICENSE](LICENSE) for full terms.

