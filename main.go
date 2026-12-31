package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type packetSender interface {
	SendPackets([]Packet) error
	Close() error
}

type hidBackend struct {
	enumerate func(vid, pid uint16) ([]HIDDeviceInfo, error)
	open      func(info HIDDeviceInfo) (packetSender, error)
}

var defaultHIDBackend = hidBackend{
	enumerate: EnumerateHIDDevices,
	open: func(info HIDDeviceInfo) (packetSender, error) {
		return OpenHIDDevice(info)
	},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithBackend(args, stdout, stderr, defaultHIDBackend)
}

func runWithBackend(args []string, stdout, stderr io.Writer, hid hidBackend) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	switch strings.ToLower(args[0]) {
	case "list", "--list", "-list":
		return cmdList(args[1:], stdout, stderr, hid)
	case "static":
		return cmdStatic(args[1:], stdout, stderr, hid)
	case "off":
		return cmdOff(args[1:], stdout, stderr, hid)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "colorful-led - Userspace HID RGB CLI for Colorful CVN B650M GAMING FROZEN V14 (VID_2F4C&PID_1000)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  colorful-led list [--all] [--vid 2F4C] [--pid 0]")
	fmt.Fprintln(w, "  colorful-led static --color FFFFFF [--brightness 100] [--leds 200] [--save] [--dry-run]")
	fmt.Fprintln(w, "  colorful-led off [--save] [--dry-run]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --color       RGB color in RRGGBB, #RRGGBB, 0xRRGGBB, or R,G,B (0..255)")
	fmt.Fprintln(w, "  --brightness  Host-scaled brightness percentage 0..100 (default 100)")
	fmt.Fprintln(w, "  --leds        Number of LEDs to light 0..200 (default 200 = all zones/headers)")
	fmt.Fprintln(w, "  --save        Persist effect to motherboard EEPROM after 100ms delay (default false)")
	fmt.Fprintln(w, "  --dry-run     Print target device and exact 65-byte HID packets without writing")
}

func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) bool {
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", fs.Args())
		return false
	}
	return true
}

func parseHexUint16(s string) (uint16, error) {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		s = s[2:]
	}
	if s == "" {
		return 0, fmt.Errorf("empty hex value")
	}
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, err
	}
	return uint16(v), nil
}

func formatInterfaceTag(d HIDDeviceInfo) string {
	if mi := d.InterfaceTag(); mi != "" {
		return mi
	}
	return "-"
}

func cmdList(args []string, stdout, stderr io.Writer, hid hidBackend) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	allFlag := fs.Bool("all", false, "List all HID devices instead of filtering to VID 2F4C")
	vidStr := fs.String("vid", fmt.Sprintf("%04X", TargetVID), "Filter by Vendor ID (hex, 0 for any)")
	pidStr := fs.String("pid", "0", "Filter by Product ID (hex, 0 for any)")

	if !parseFlags(fs, args, stderr) {
		return 2
	}

	var vid, pid uint16
	if !*allFlag {
		var err error
		vid, err = parseHexUint16(*vidStr)
		if err != nil {
			fmt.Fprintf(stderr, "invalid --vid %q: %v\n", *vidStr, err)
			return 2
		}
		pid, err = parseHexUint16(*pidStr)
		if err != nil {
			fmt.Fprintf(stderr, "invalid --pid %q: %v\n", *pidStr, err)
			return 2
		}
	}

	devices, err := hid.enumerate(vid, pid)
	if err != nil {
		fmt.Fprintf(stderr, "error enumerating HID devices: %v\n", err)
		return 1
	}
	if len(devices) == 0 {
		fmt.Fprintf(stdout, "No matching HID devices found (VID=%04X PID=%04X)\n", vid, pid)
		return 0
	}

	for i, d := range devices {
		marker := ""
		if d.IsTarget(TargetVID, TargetPID) {
			marker = " [TARGET]"
		}
		fmt.Fprintf(stdout, "[%d] VID=%04X PID=%04X Rev=%04X %s UsagePage=0x%04X Usage=0x%04X In=%d Out=%d Feat=%d%s\n",
			i, d.VendorID, d.ProductID, d.VersionNumber, formatInterfaceTag(d),
			d.UsagePage, d.Usage,
			d.InputReportByteLength, d.OutputReportByteLength, d.FeatureReportByteLength, marker)
		if d.Manufacturer != "" || d.Product != "" {
			fmt.Fprintf(stdout, "    Manufacturer=%q Product=%q\n", d.Manufacturer, d.Product)
		}
		fmt.Fprintf(stdout, "    Path=%s\n", d.Path)
	}
	return 0
}

func cmdStatic(args []string, stdout, stderr io.Writer, hid hidBackend) int {
	fs := flag.NewFlagSet("static", flag.ContinueOnError)
	colorStr := fs.String("color", "", "RGB color (RRGGBB, #RRGGBB, 0xRRGGBB, or R,G,B)")
	brightness := fs.Int("brightness", 100, "Brightness percentage 0..100")
	leds := fs.Int("leds", TotalLEDs, "Number of LEDs to light 0..200 (default 200 = all zones)")
	saveFlash := fs.Bool("save", false, "Persist to motherboard EEPROM after 100ms delay")
	dryRun := fs.Bool("dry-run", false, "Print target device and encoded packets without writing to HID")

	if !parseFlags(fs, args, stderr) {
		return 2
	}
	if strings.TrimSpace(*colorStr) == "" {
		fmt.Fprintln(stderr, "missing required flag --color (e.g. --color FFFFFF)")
		return 2
	}

	rawColor, err := ParseColor(*colorStr)
	if err != nil {
		fmt.Fprintf(stderr, "invalid --color: %v\n", err)
		return 2
	}

	clampedBri := ClampInt(*brightness, 0, 100)
	clampedLEDs := ClampInt(*leds, 0, TotalLEDs)
	scaled := ScaleColor(rawColor, clampedBri)

	packets := EncodeStaticFrame(rawColor, clampedBri, clampedLEDs)
	if *saveFlash {
		packets = append(packets, EncodeSaveToFlash())
	}

	summary := fmt.Sprintf("static color=#%s brightness=%d%% scaled=#%s (%d,%d,%d) leds=%d/%d save=%v",
		rawColor, clampedBri, scaled, scaled.R, scaled.G, scaled.B, clampedLEDs, TotalLEDs, *saveFlash)
	return dispatchPackets(summary, packets, *dryRun, stdout, stderr, hid)
}

func cmdOff(args []string, stdout, stderr io.Writer, hid hidBackend) int {
	fs := flag.NewFlagSet("off", flag.ContinueOnError)
	saveFlash := fs.Bool("save", false, "Persist OFF state to motherboard EEPROM after 100ms delay")
	dryRun := fs.Bool("dry-run", false, "Print target device and encoded packets without writing to HID")

	if !parseFlags(fs, args, stderr) {
		return 2
	}

	packets := EncodeOff()
	if *saveFlash {
		packets = append(packets, EncodeSaveToFlash())
	}

	summary := fmt.Sprintf("off save=%v", *saveFlash)
	return dispatchPackets(summary, packets, *dryRun, stdout, stderr, hid)
}

func dispatchPackets(summary string, packets []Packet, dryRun bool, stdout, stderr io.Writer, hid hidBackend) int {
	devices, enumErr := hid.enumerate(TargetVID, TargetPID)
	if enumErr != nil && !dryRun {
		fmt.Fprintf(stderr, "error enumerating HID devices: %v\n", enumErr)
		return 1
	}

	var (
		target HIDDeviceInfo
		selErr error
	)
	if enumErr != nil {
		selErr = enumErr
	} else {
		target, selErr = SelectTargetDevice(devices, TargetVID, TargetPID)
	}

	if dryRun {
		fmt.Fprintf(stdout, "[dry-run] %s\n", summary)
		if selErr == nil {
			fmt.Fprintf(stdout, "[dry-run] target: VID=%04X PID=%04X %s UsagePage=0x%04X Usage=0x%04X Out=%d Product=%q\n",
				target.VendorID, target.ProductID, formatInterfaceTag(target),
				target.UsagePage, target.Usage, target.OutputReportByteLength, target.Product)
			fmt.Fprintf(stdout, "[dry-run] path:   %s\n", target.Path)
		} else {
			fmt.Fprintf(stdout, "[dry-run] target: (not detected locally: %v)\n", selErr)
		}
		fmt.Fprintf(stdout, "[dry-run] transport: WriteFile Output Report (%d bytes, %d packet(s))\n", ReportLength, len(packets))
		for i := range packets {
			pkt := &packets[i]
			delayNote := ""
			if pkt.DelayBefore > 0 {
				delayNote = fmt.Sprintf(" [sleep %v before write]", pkt.DelayBefore)
			}
			fmt.Fprintf(stdout, "packet[%02d] (%dB) %s%s:\n  %s\n",
				i, len(pkt.Data), pkt.Label, delayNote, FormatPacketHex(pkt.Data[:]))
		}
		return 0
	}

	if selErr != nil {
		fmt.Fprintf(stderr, "error: %v\n", selErr)
		return 1
	}

	dev, err := hid.open(target)
	if err != nil {
		fmt.Fprintf(stderr, "error opening controller: %v\n", err)
		return 1
	}
	defer dev.Close()

	if err := dev.SendPackets(packets); err != nil {
		fmt.Fprintf(stderr, "error writing HID packets: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "ok: %s (%d packets sent to %s UsagePage=0x%04X)\n",
		summary, len(packets), formatInterfaceTag(target), target.UsagePage)
	return 0
}
