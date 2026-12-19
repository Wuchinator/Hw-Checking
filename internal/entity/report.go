// Package entity holds the core business types of HardCheck.
// It has no dependencies on other project packages.
package entity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// Report is the hardware snapshot produced by the collector script.
type Report struct {
	Version  Num           `json:"v"`
	Tool     string        `json:"tool"`
	Created  string        `json:"created"`
	Admin    bool          `json:"admin"`
	System   System        `json:"system"`
	OS       OS            `json:"os"`
	CPU      CPU           `json:"cpu"`
	Board    Board         `json:"board"`
	BIOS     BIOS          `json:"bios"`
	RAM      RAM           `json:"ram"`
	GPUs     List[GPU]     `json:"gpus"`
	Displays List[Display] `json:"displays"`
	Disks    List[Disk]    `json:"disks"`
	SysDrive SysDrive      `json:"sysDrive"`
	Power    Power         `json:"power"`
	Security Security      `json:"security"`
}

// System describes the computer as a whole.
type System struct {
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
	Laptop bool   `json:"laptop"`
}

// OS is the installed Windows version.
type OS struct {
	Name    string `json:"name"`
	Build   Num    `json:"build"`
	Version string `json:"version"`
}

// CPU is the processor and its loaded microcode revision.
type CPU struct {
	Name      string `json:"name"`
	Vendor    string `json:"vendor"`
	Cores     Num    `json:"cores"`
	Threads   Num    `json:"threads"`
	MaxMHz    Num    `json:"maxMHz"`
	ID        string `json:"id"`
	Microcode string `json:"ucode"` // raw "Update Revision" bytes as hex
}

// Board is the motherboard.
type Board struct {
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
}

// BIOS is the firmware version.
type BIOS struct {
	Vendor  string `json:"vendor"`
	Version string `json:"version"`
	Date    string `json:"date"` // yyyy-mm-dd
}

// RAM is the installed memory.
type RAM struct {
	Slots   Num                `json:"slots"`
	TotalGB Num                `json:"totalGB"`
	Modules List[MemoryModule] `json:"modules"`
}

// MemoryModule is one memory stick.
type MemoryModule struct {
	SizeGB     Num    `json:"sizeGB"`
	Speed      Num    `json:"speed"`      // SMBIOS rated speed, MT/s
	Configured Num    `json:"configured"` // current speed, MT/s
	Locator    string `json:"locator"`
	Bank       string `json:"bank"`
	Vendor     string `json:"vendor"`
	Part       string `json:"part"`
	Type       Num    `json:"type"`       // SMBIOS memory type: 26 = DDR4, 34 = DDR5
	FormFactor Num    `json:"formFactor"` // 8 = DIMM, 12 = SODIMM
}

// GPU is a video adapter.
type GPU struct {
	Name       string   `json:"name"`
	Vendor     string   `json:"vendor"`
	Driver     string   `json:"driver"`
	DriverDate string   `json:"driverDate"`
	PNP        string   `json:"pnp"`
	VRAMGB     Num      `json:"vramGB"`
	CurW       Num      `json:"curW"`
	CurH       Num      `json:"curH"`
	CurHz      Num      `json:"curHz"`
	PCIe       PCIeLink `json:"pcie"`
}

// PCIeLink is the negotiated and maximal PCI Express link of a device.
type PCIeLink struct {
	CurrentLinkWidth Num `json:"CurrentLinkWidth"`
	MaxLinkWidth     Num `json:"MaxLinkWidth"`
	CurrentLinkSpeed Num `json:"CurrentLinkSpeed"` // 1..5 = PCIe 1.0..5.0
	MaxLinkSpeed     Num `json:"MaxLinkSpeed"`
}

// Display is an active monitor.
type Display struct {
	Adapter    string `json:"adapter"`
	Primary    bool   `json:"primary"`
	W          Num    `json:"w"`
	H          Num    `json:"h"`
	Hz         Num    `json:"hz"`
	MaxHzAtRes Num    `json:"maxHzAtRes"`
	MaxHz      Num    `json:"maxHz"`
	MaxW       Num    `json:"maxW"`
	MaxH       Num    `json:"maxH"`
	Monitor    string `json:"monitor"`
	PNP        string `json:"pnp"`
	EDID       string `json:"edid"` // base64 of the EDID base block, serials stripped
}

// Disk is a physical drive.
type Disk struct {
	Name   string `json:"name"`
	Media  Text   `json:"media"`
	Bus    Text   `json:"bus"`
	SizeGB Num    `json:"sizeGB"`
	Health Text   `json:"health"`
	System bool   `json:"system"`
	Wear   *Num   `json:"wear"`
	Temp   *Num   `json:"temp"`
	Hours  *Num   `json:"hours"`
}

// SysDrive is the volume Windows is installed on.
type SysDrive struct {
	Letter string `json:"letter"`
	SizeGB Num    `json:"sizeGB"`
	FreeGB Num    `json:"freeGB"`
}

// Power is the active power plan.
type Power struct {
	Scheme string `json:"scheme"` // GUID
}

// Security holds virtualization-based security state.
type Security struct {
	VBS  Num  `json:"vbs"`
	HVCI bool `json:"hvci"`
}

// ParseReport decodes a report pasted by a user or sent by the agent.
// It tolerates a UTF-8 BOM and text around the JSON object, and returns the
// compacted JSON that should be stored.
func ParseReport(payload []byte) (Report, []byte, error) {
	b := bytes.TrimSpace(bytes.TrimPrefix(payload, []byte("\xEF\xBB\xBF")))
	start, end := bytes.IndexByte(b, '{'), bytes.LastIndexByte(b, '}')
	if start < 0 || end <= start {
		return Report{}, nil, fmt.Errorf("%w: JSON object not found", ErrInvalidReport)
	}
	b = b[start : end+1]

	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		return Report{}, nil, fmt.Errorf("%w: %w", ErrInvalidReport, err)
	}
	if err := r.Validate(); err != nil {
		return Report{}, nil, err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, b); err != nil {
		return Report{}, nil, fmt.Errorf("%w: %w", ErrInvalidReport, err)
	}
	return r, compact.Bytes(), nil
}

// Validate checks that the report has the minimum data to be analyzed.
func (r Report) Validate() error {
	if r.CPU.Name == "" && len(r.GPUs) == 0 && len(r.RAM.Modules) == 0 {
		return fmt.Errorf("%w: no hardware data (cpu, gpus or ram)", ErrInvalidReport)
	}
	return nil
}

// StoredReport is a report saved under a short public id.
type StoredReport struct {
	ID        string
	CreatedAt time.Time
	ExpiresAt time.Time
	Payload   []byte // compact JSON as received
	Report    Report
}
