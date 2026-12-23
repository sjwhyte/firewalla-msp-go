package firewalla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/url"
	"strconv"
)

// unmarshalFlexibleString decodes either a JSON string (returned as-is) or a
// JSON number / other non-null token (returned as the trimmed raw bytes) into
// *s. Used by the MSP types whose fields the API may return as either form.
func unmarshalFlexibleString(s *string, data []byte) error {
	data = bytes.TrimSpace(data)
	if string(data) == "null" {
		*s = ""
		return nil
	}
	if len(data) >= 2 && data[0] == '"' && data[len(data)-1] == '"' {
		*s = string(data[1 : len(data)-1])
		return nil
	}
	*s = string(data)
	return nil
}

// AlarmID identifies an alarm. The MSP API returns this as a JSON number;
// AlarmID accepts both numeric and string forms when decoding so the type is
// resilient to either server-side representation.
type AlarmID string

func (a *AlarmID) UnmarshalJSON(data []byte) error {
	var s string
	if err := unmarshalFlexibleString(&s, data); err != nil {
		return err
	}
	*a = AlarmID(s)
	return nil
}

func (a AlarmID) MarshalJSON() ([]byte, error) {
	return []byte(`"` + string(a) + `"`), nil
}

// String returns the alarm ID as a plain string (e.g. for URL paths or logging).
func (a AlarmID) String() string { return string(a) }

// AlarmStatus is the status of an alarm. The MSP API documents a numeric
// enum in responses (1 = active, 2 = archived) and the string form in search
// queries. Decoding maps the numeric codes to the string form, so values can
// be compared against AlarmStatusActive and AlarmStatusArchived. Unknown
// codes are kept as their decimal text.
type AlarmStatus string

const (
	AlarmStatusActive   AlarmStatus = "active"
	AlarmStatusArchived AlarmStatus = "archived"
)

func (a *AlarmStatus) UnmarshalJSON(data []byte) error {
	var s string
	if err := unmarshalFlexibleString(&s, data); err != nil {
		return err
	}
	switch s {
	case "1":
		*a = AlarmStatusActive
	case "2":
		*a = AlarmStatusArchived
	default:
		*a = AlarmStatus(s)
	}
	return nil
}

func (a AlarmStatus) MarshalJSON() ([]byte, error) {
	return []byte(`"` + string(a) + `"`), nil
}

// String returns the alarm status as a plain string.
func (a AlarmStatus) String() string { return string(a) }

// AlarmType is the documented enum 1..16.
type AlarmType int

const (
	AlarmSecurityActivity AlarmType = 1
	AlarmAbnormalUpload   AlarmType = 2
	AlarmLargeBandwidth   AlarmType = 3
	AlarmMonthlyDataPlan  AlarmType = 4
	AlarmNewDevice        AlarmType = 5
	AlarmDeviceBackOnline AlarmType = 6
	AlarmDeviceOffline    AlarmType = 7
	AlarmVideo            AlarmType = 8
	AlarmGaming           AlarmType = 9
	AlarmPorn             AlarmType = 10
	AlarmVPNActivity      AlarmType = 11
	AlarmVPNRestored      AlarmType = 12
	AlarmVPNError         AlarmType = 13
	AlarmOpenPort         AlarmType = 14
	AlarmInternetConn     AlarmType = 15
	AlarmLargeUpload      AlarmType = 16
)

func (t AlarmType) String() string {
	switch t {
	case AlarmSecurityActivity:
		return "SecurityActivity"
	case AlarmAbnormalUpload:
		return "AbnormalUpload"
	case AlarmLargeBandwidth:
		return "LargeBandwidth"
	case AlarmMonthlyDataPlan:
		return "MonthlyDataPlan"
	case AlarmNewDevice:
		return "NewDevice"
	case AlarmDeviceBackOnline:
		return "DeviceBackOnline"
	case AlarmDeviceOffline:
		return "DeviceOffline"
	case AlarmVideo:
		return "Video"
	case AlarmGaming:
		return "Gaming"
	case AlarmPorn:
		return "Porn"
	case AlarmVPNActivity:
		return "VPNActivity"
	case AlarmVPNRestored:
		return "VPNRestored"
	case AlarmVPNError:
		return "VPNError"
	case AlarmOpenPort:
		return "OpenPort"
	case AlarmInternetConn:
		return "InternetConnectivity"
	case AlarmLargeUpload:
		return "LargeUpload"
	default:
		return fmt.Sprintf("Unknown(%d)", int(t))
	}
}

// Alarm represents one alarm record.
type Alarm struct {
	AID         AlarmID         `json:"aid"`
	GID         string          `json:"gid"`
	Type        AlarmType       `json:"type"`
	TypeName    string          `json:"_type,omitempty"`
	TS          Timestamp       `json:"ts"`
	ActiveTS    Timestamp       `json:"activeTs,omitempty"`
	Status      AlarmStatus     `json:"status"`
	CloudAction string          `json:"cloudaction,omitempty"`
	Direction   string          `json:"direction,omitempty"`
	Count       int             `json:"count,omitempty"`
	Message     string          `json:"message,omitempty"`
	Device      *AlarmDevice    `json:"device,omitempty"`
	Remote      *AlarmRemote    `json:"remote,omitempty"`
	Transfer    *AlarmTransfer  `json:"transfer,omitempty"`
	Analytics   json.RawMessage `json:"analytics,omitempty"`
	Protocol    string          `json:"protocol,omitempty"`

	// DataPlan is set for AlarmMonthlyDataPlan.
	DataPlan *AlarmDataPlan `json:"dataPlan,omitempty"`
	// VPN is set for the three VPN alarm types.
	VPN *AlarmVPN `json:"vpn,omitempty"`
	// Port is set for AlarmOpenPort.
	Port *AlarmOpenedPort `json:"port,omitempty"`
	// WAN is set for AlarmInternetConn.
	WAN *AlarmWAN `json:"wan,omitempty"`
}

type AlarmDevice struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	IP         string         `json:"ip,omitempty"`
	MACVendor  string         `json:"macVendor,omitempty"`
	Port       []int          `json:"port,omitempty"`
	Network    *NetworkRef    `json:"network,omitempty"`
	DeviceType string         `json:"deviceType,omitempty"`
	PortInfo   *AlarmPortInfo `json:"portInfo,omitempty"`
	Group      *DeviceGroup   `json:"group,omitempty"`
	// LastActive is set for AlarmDeviceOffline.
	LastActive Timestamp `json:"lastActive,omitempty"`
}

type AlarmRemote struct {
	Domain     string         `json:"domain,omitempty"`
	IP         string         `json:"ip,omitempty"`
	Region     string         `json:"region,omitempty"`
	Category   string         `json:"category,omitempty"`
	Latitude   float64        `json:"latitude,omitempty"`
	Longitude  float64        `json:"longitude,omitempty"`
	Port       []int          `json:"port,omitempty"`
	RootDomain string         `json:"rootDomain,omitempty"`
	PortInfo   *AlarmPortInfo `json:"portInfo,omitempty"`
}

type AlarmTransfer struct {
	Download int64   `json:"download"`
	Upload   int64   `json:"upload"`
	Total    int64   `json:"total"`
	Duration float64 `json:"duration,omitempty"`
	// Percentage is the share of total bandwidth or of the data plan.
	Percentage float64        `json:"percentage,omitempty"`
	Stats      []TransferStat `json:"stats,omitempty"`
}

// TransferStat is one point in a transfer time series.
type TransferStat struct {
	TS       Timestamp `json:"ts"`
	Download int64     `json:"download"`
	Upload   int64     `json:"upload"`
}

// AlarmDataPlan describes the data plan that was exceeded.
type AlarmDataPlan struct {
	Quota int64     `json:"quota"`
	Begin Timestamp `json:"begin"`
	End   Timestamp `json:"end"`
}

// AlarmVPN describes the VPN profile whose connection status changed.
type AlarmVPN struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`    // "ovpn" or "wg"
	SubType     string `json:"subType"` // "cs" (remote access) or "s2s" (site to site)
	DeviceCount int    `json:"deviceCount"`
	Strict      bool   `json:"strict"` // kill switch enabled
}

// AlarmOpenedPort describes a port that was opened on the WAN.
type AlarmOpenedPort struct {
	DevicePort  int    `json:"devicePort"`
	Protocol    string `json:"protocol"`
	PublicPort  int    `json:"publicPort"`
	Description string `json:"description,omitempty"` // UPnP only
}

// AlarmWAN describes an Internet connectivity change.
type AlarmWAN struct {
	Name     string   `json:"name"`
	Status   int      `json:"status"` // 1 connected, 2 standby, 3 disconnected
	Active   []string `json:"active"`
	Switched bool     `json:"switched"`
	Type     string   `json:"type"` // "primary_standby" or "load_balance"
	Ready    bool     `json:"ready"`
}

// AlarmPortInfo describes a port used by a device or remote endpoint in an alarm.
type AlarmPortInfo struct {
	Protocol    string `json:"protocol,omitempty"`
	Port        int    `json:"port,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

type AlarmListOptions struct {
	Query   string
	GroupBy string
	SortBy  string
	Limit   int
	Cursor  string
}

func alarmListQuery(opts *AlarmListOptions) url.Values {
	q := url.Values{}
	if opts == nil {
		return q
	}
	if opts.Query != "" {
		q.Set("query", opts.Query)
	}
	if opts.GroupBy != "" {
		q.Set("groupBy", opts.GroupBy)
	}
	if opts.SortBy != "" {
		q.Set("sortBy", opts.SortBy)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Cursor != "" {
		q.Set("cursor", opts.Cursor)
	}
	return q
}

func (s *AlarmsService) List(ctx context.Context, opts *AlarmListOptions) (*Page[Alarm], error) {
	var out Page[Alarm]
	if err := s.client.do(ctx, "GET", "/alarms", alarmListQuery(opts), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *AlarmsService) All(ctx context.Context, opts *AlarmListOptions) iter.Seq2[Alarm, error] {
	return paginate(ctx, func(cursor string) (*Page[Alarm], error) {
		o := AlarmListOptions{}
		if opts != nil {
			o = *opts
		}
		o.Cursor = cursor
		return s.List(ctx, &o)
	})
}

func (s *AlarmsService) Get(ctx context.Context, gid string, aid AlarmID) (*Alarm, error) {
	if gid == "" || aid == "" {
		return nil, errors.New("firewalla: gid and aid are required")
	}
	var out Alarm
	path := "/alarms/" + url.PathEscape(gid) + "/" + url.PathEscape(string(aid))
	if err := s.client.do(ctx, "GET", path, nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *AlarmsService) Delete(ctx context.Context, gid string, aid AlarmID) error {
	if gid == "" || aid == "" {
		return errors.New("firewalla: gid and aid are required")
	}
	path := "/alarms/" + url.PathEscape(gid) + "/" + url.PathEscape(string(aid))
	return s.client.do(ctx, "DELETE", path, nil, nil, nil)
}

// Archive moves an alarm to the archived state. Unlike Mute it creates no
// silence exception, so matching traffic can raise new alarms. Requires MSP
// 2.11.0 or later.
func (s *AlarmsService) Archive(ctx context.Context, gid string, aid AlarmID) error {
	if gid == "" || aid == "" {
		return errors.New("firewalla: gid and aid are required")
	}
	path := "/alarms/" + url.PathEscape(gid) + "/" + url.PathEscape(string(aid)) + "/archive"
	return s.client.do(ctx, "POST", path, nil, nil, nil)
}

// MuteTargetType selects what a mute silences.
type MuteTargetType string

const (
	MuteTargetAlarmType MuteTargetType = "alarmType" // every alarm of the same type
	MuteTargetDomain    MuteTargetType = "domain"    // a domain and its subdomains
	MuteTargetIP        MuteTargetType = "ip"
)

// MuteScopeType selects which devices a mute applies to.
type MuteScopeType string

const (
	MuteScopeDevice  MuteScopeType = "device"
	MuteScopeGroup   MuteScopeType = "group"
	MuteScopeUser    MuteScopeType = "user"
	MuteScopeNetwork MuteScopeType = "network"
	MuteScopeAll     MuteScopeType = "all" // every device on the box
)

// MuteTarget is what to silence. Value is required for domain and ip targets.
type MuteTarget struct {
	Type  MuteTargetType `json:"type"`
	Value string         `json:"value,omitempty"`
}

// MuteScope is where the silence applies. Value is the device, group, user,
// or network id, and is not used with MuteScopeAll.
type MuteScope struct {
	Type  MuteScopeType `json:"type"`
	Value string        `json:"value,omitempty"`
}

// AlarmMute is the request body for AlarmsService.Mute.
type AlarmMute struct {
	Target MuteTarget `json:"target"`
	Scope  MuteScope  `json:"scope"`
}

// Mute archives an alarm and creates a silence exception on the box for
// matching future traffic. Requires MSP 2.11.0 or later.
func (s *AlarmsService) Mute(ctx context.Context, gid string, aid AlarmID, body *AlarmMute) error {
	if gid == "" || aid == "" {
		return errors.New("firewalla: gid and aid are required")
	}
	if body == nil || body.Target.Type == "" || body.Scope.Type == "" {
		return errors.New("firewalla: mute target type and scope type are required")
	}
	path := "/alarms/" + url.PathEscape(gid) + "/" + url.PathEscape(string(aid)) + "/mute"
	return s.client.do(ctx, "POST", path, nil, body, nil)
}
