// Package xo talks to the Xen Orchestra REST API in read-only mode.
package xo

import (
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

// Tone is the visual severity attached to a value shown in a table cell.
type Tone uint8

const (
	ToneNeutral Tone = iota
	ToneOK
	ToneInfo
	ToneWarn
	ToneBad
	ToneMuted
)

// Severity gives a comparable weight to a tone. Higher is worse.
func (t Tone) Severity() int {
	switch t {
	case ToneBad:
		return 3
	case ToneWarn:
		return 2
	case ToneOK, ToneInfo:
		return 1
	default:
		return 0
	}
}

// Worse returns the most severe of the two tones.
func Worse(a, b Tone) Tone {
	if b.Severity() > a.Severity() {
		return b
	}
	return a
}

// Cell is a single rendered value in a resource table.
type Cell struct {
	Text string
	Tone Tone
	Dot  bool
	Bold bool
}

// Column describes a table column.
type Column struct {
	Title string
	Width float32
}

// Row is a resource rendered as a set of cells. SearchText contains extra
// filterable metadata that is not displayed, such as a VM creator name.
type Row struct {
	ID         string
	Name       string
	PoolID     string
	Cells      []Cell
	Tone       Tone
	SearchText string
}

// Table is a ready-to-render list of resources.
type Table struct {
	Columns []Column
	Rows    []Row
	// Summary is an optional one-line aggregate for the whole table.
	Summary string
}

// User is the account returned by /users/me.
type User struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Username    string          `json:"username"`
	Email       string          `json:"email"`
	Permission  string          `json:"permission"`
	Preferences UserPreferences `json:"preferences"`
}

// UserPreferences holds the account preferences needed by the UI.
type UserPreferences struct {
	SSHKeys []SSHKey `json:"sshKeys"`
}

// SSHKey is a public key saved in the Xen Orchestra user profile.
type SSHKey struct {
	Title string `json:"title"`
	Key   string `json:"key"`
}

// DisplayName returns the most useful label for the account.
func (u User) DisplayName() string {
	switch {
	case u.Name != "":
		return u.Name
	case u.Username != "":
		return u.Username
	case u.Email != "":
		return u.Email
	default:
		return i18n.T("unknown user")
	}
}

// VM is a Xen Orchestra virtual machine. Only the fields XOboard renders are
// decoded, so unknown fields from newer XO versions are ignored.
type VM struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name_label"`
	Description        string            `json:"name_description"`
	PowerState         string            `json:"power_state"`
	CPUs               VMCPUs            `json:"CPUs"`
	Memory             VMMemory          `json:"memory"`
	OSVersion          OSVersion         `json:"os_version"`
	MainIP             string            `json:"mainIpAddress"`
	Addresses          map[string]string `json:"addresses"`
	Tags               []string          `json:"tags"`
	AutoPoweron        bool              `json:"auto_poweron"`
	HighAvailability   string            `json:"high_availability"`
	StartTime          *float64          `json:"startTime"`
	InstallTime        *float64          `json:"installTime"`
	VirtualizationMode string            `json:"virtualizationMode"`
	SecureBoot         bool              `json:"secureBoot"`
	CoresPerSocket     float64           `json:"coresPerSocket"`
	VGA                string            `json:"vga"`
	VideoRAM           float64           `json:"videoram"`
	Pool               string            `json:"$pool"`
	Container          string            `json:"$container"`
	VIFs               []string          `json:"VIFs"`
	VBDs               []string          `json:"$VBDs"`
	Creation           VMCreation        `json:"creation"`
	TemplateInfo       VMTemplateInfo    `json:"template_info"`
	Boot               VMBoot            `json:"boot"`
	BiosStrings        map[string]string `json:"bios_strings"`
	IsDefaultTemplate  bool              `json:"isDefaultTemplate"`
	NeedsVtpm          bool              `json:"needsVtpm"`
	Snapshots          []string          `json:"snapshots"`
	CurrentOperations  map[string]any    `json:"current_operations"`
	BlockedOperations  map[string]any    `json:"blockedOperations"`
	Other              map[string]any    `json:"other"`
}

// VMCreation records how a VM was created by Xen Orchestra. User is the UUID
// of the XO user account; VMs imported outside XO (for example XVA imports)
// have no creation block and therefore no recorded creator.
type VMCreation struct {
	Date     string `json:"date"`
	Template string `json:"template"`
	User     string `json:"user"`
}

// VMTemplateInfo describes the disks and install methods of a VM template.
type VMTemplateInfo struct {
	Disks          []VMTemplateDisk `json:"disks"`
	InstallMethods []string         `json:"install_methods"`
}

// VMTemplateDisk is a disk provisioned when creating a VM from a template.
type VMTemplateDisk struct {
	Bootable bool    `json:"bootable"`
	Device   string  `json:"device"`
	Size     float64 `json:"size"`
	Type     string  `json:"type"`
	SR       string  `json:"SR"`
}

// VMBoot is the firmware configuration of a VM or template.
type VMBoot struct {
	Firmware string `json:"firmware"`
	Order    string `json:"order"`
}

// VMCPUs is the virtual CPU configuration of a VM.
type VMCPUs struct {
	Number float64 `json:"number"`
	Max    float64 `json:"max"`
}

// VMMemory is the memory configuration and live usage of a VM, in bytes.
type VMMemory struct {
	Size    float64   `json:"size"`
	Usage   float64   `json:"usage"`
	Dynamic []float64 `json:"dynamic"`
	Static  []float64 `json:"static"`
}

// OSVersion is the guest operating system reported by the VM.
type OSVersion struct {
	Name   string `json:"name"`
	Distro string `json:"distro"`
	Major  string `json:"major"`
	Minor  string `json:"minor"`
}

// Host is a physical XCP-ng/XenServer host.
type Host struct {
	ID                string         `json:"id"`
	Name              string         `json:"name_label"`
	Description       string         `json:"name_description"`
	PowerState        string         `json:"power_state"`
	Enabled           bool           `json:"enabled"`
	Memory            HostMemory     `json:"memory"`
	CPUs              HostCPUs       `json:"cpus"`
	Version           string         `json:"version"`
	Build             string         `json:"build"`
	Hostname          string         `json:"hostname"`
	Address           string         `json:"address"`
	ProductBrand      string         `json:"productBrand"`
	Pool              string         `json:"$pool"`
	ResidentVMs       []string       `json:"residentVms"`
	CurrentOperations map[string]any `json:"current_operations"`
	Tags              []string       `json:"tags"`
}

// HostMemory is the physical memory installed and currently used, in bytes.
type HostMemory struct {
	Size  float64 `json:"size"`
	Usage float64 `json:"usage"`
}

// HostCPUs is the physical CPU topology of a host.
type HostCPUs struct {
	Cores   float64 `json:"cores"`
	Sockets float64 `json:"sockets"`
}

// Pool is a Xen Orchestra resource pool.
type Pool struct {
	ID              string   `json:"id"`
	Name            string   `json:"name_label"`
	Description     string   `json:"name_description"`
	Master          string   `json:"master"`
	DefaultSR       string   `json:"default_SR"`
	HAEnabled       bool     `json:"HA_enabled"`
	CPUs            PoolCPUs `json:"cpus"`
	PlatformVersion string   `json:"platform_version"`
	AutoPoweron     bool     `json:"auto_poweron"`
	Pool            string   `json:"$pool"`
	Tags            []string `json:"tags"`
}

// PoolCPUs is the aggregated CPU topology of a pool.
type PoolCPUs struct {
	Cores   float64 `json:"cores"`
	Sockets float64 `json:"sockets"`
}

// SR is a storage repository.
type SR struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name_label"`
	Description        string         `json:"name_description"`
	Size               float64        `json:"size"`
	PhysicalUsage      float64        `json:"physical_usage"`
	Usage              float64        `json:"usage"`
	SRType             string         `json:"SR_type"`
	ContentType        string         `json:"content_type"`
	Shared             bool           `json:"shared"`
	InMaintenanceMode  bool           `json:"inMaintenanceMode"`
	Pool               string         `json:"$pool"`
	Container          string         `json:"$container"`
	Tags               []string       `json:"tags"`
	CurrentOperations  map[string]any `json:"current_operations"`
	AllocationStrategy string         `json:"allocationStrategy"`
}

// Network is a Xen Orchestra network.
type Network struct {
	ID                string         `json:"id"`
	Name              string         `json:"name_label"`
	Description       string         `json:"name_description"`
	MTU               float64        `json:"MTU"`
	Bridge            string         `json:"bridge"`
	PIFs              []string       `json:"PIFs"`
	VIFs              []string       `json:"VIFs"`
	Pool              string         `json:"$pool"`
	Automatic         bool           `json:"automatic"`
	IsBonded          bool           `json:"isBonded"`
	DefaultIsLocked   bool           `json:"defaultIsLocked"`
	Tags              []string       `json:"tags"`
	CurrentOperations map[string]any `json:"current_operations"`
}

// Task is an asynchronous Xen Orchestra operation.
type Task struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Method     string     `json:"method"`
	Start      float64    `json:"start"`
	End        float64    `json:"end"`
	Progress   float64    `json:"progress"`
	Properties TaskProps  `json:"properties"`
	Infos      []TaskNote `json:"infos"`
	Warnings   []TaskNote `json:"warnings"`
}

// TaskProps describes the object a task works on.
type TaskProps struct {
	ObjectID   string `json:"objectId"`
	ObjectType string `json:"objectType"`
	Name       string `json:"name"`
	Type       string `json:"type"`
}

// TaskNote is an informational message attached to a task.
type TaskNote struct {
	Message string `json:"message"`
}

// VDI is a virtual disk.
type VDI struct {
	ID          string         `json:"id"`
	Name        string         `json:"name_label"`
	Description string         `json:"name_description"`
	Type        string         `json:"VDI_type"`
	VirtualSize float64        `json:"virtual_size"`
	Size        float64        `json:"size"`
	Usage       float64        `json:"usage"`
	ReadOnly    bool           `json:"read_only"`
	Sharable    bool           `json:"sharable"`
	Missing     bool           `json:"missing"`
	SR          string         `json:"$SR"`
	Pool        string         `json:"$pool"`
	CurrentOps  map[string]any `json:"current_operations"`
}

// VBD is a virtual block device attached to a VM or template.
type VBD struct {
	ID        string `json:"id"`
	VDI       string `json:"VDI"`
	VM        string `json:"VM"`
	Device    string `json:"device"`
	Position  string `json:"position"`
	Bootable  bool   `json:"bootable"`
	ReadOnly  bool   `json:"read_only"`
	IsCDDrive bool   `json:"is_cd_drive"`
}

// VIF is a virtual network interface.
type VIF struct {
	ID                string  `json:"id"`
	MAC               string  `json:"MAC"`
	MTU               float64 `json:"MTU"`
	Device            string  `json:"device"`
	CurrentlyAttached bool    `json:"currently_attached"`
	Network           string  `json:"$network"`
	VM                string  `json:"$VM"`
	Pool              string  `json:"$pool"`
}

// Inventory is a full read-only snapshot of the XO collections.
type Inventory struct {
	VMs       []VM
	Hosts     []Host
	Pools     []Pool
	SRs       []SR
	Networks  []Network
	Tasks     []Task
	Users     []User
	HostStats map[string]Stats
	Fetched   time.Time

	poolsByID    map[string]*Pool
	hostsByID    map[string]*Host
	srsByID      map[string]*SR
	networksByID map[string]*Network
	vmsByID      map[string]*VM
	usersByID    map[string]*User
}

// Sample is one point of an XAPI statistics series.
type Sample struct {
	T time.Time
	V float64
}

// Stats is a point-in-time measurement plus the XAPI history extracted from a
// stats response.
type Stats struct {
	CPUPercent float64 // 0..100, latest sample
	MemUsed    float64 // bytes, latest sample
	MemTotal   float64 // bytes, latest sample
	CPU        []Sample
	Memory     []Sample // used memory in bytes
	Interval   time.Duration
	Available  bool
}

// Snapshot is the aggregated overview data.
type Snapshot struct {
	VMsRunning int
	VMsHalted  int
	VMsPaused  int
	VMsTotal   int
	VMsTone    Tone

	HostsOnline int
	HostsTotal  int
	HostsTone   Tone

	VCPUsAllocated float64
	HostCores      float64

	MemAllocated float64
	MemHostTotal float64
	MemRatio     float64

	SRUsed  float64
	SRTotal float64
	SRTone  Tone

	Pools int

	Attention []Problem
	HostRows  []HostStat
	HasStats  bool
}

// Problem is an item surfaced in the overview attention list.
type Problem struct {
	Kind   string
	Name   string
	Pool   string
	Reason string
	Tone   Tone
}

// HostStat is a compact host summary for the overview.
type HostStat struct {
	Name    string
	Pool    string
	Online  bool
	Enabled bool
	MemPct  float64
	CPUPct  float64
	HasCPU  bool
	VMs     int
}
