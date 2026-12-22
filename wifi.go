package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WifiService reads Wi-Fi state through the native WLAN API (wlanapi.dll),
// which doesn't depend on the Windows display language like `netsh` output does.
type WifiService struct{}

// WifiStatus is the current connection of each wireless adapter.
type WifiStatus struct {
	Available        bool            `json:"available"` // a Wi-Fi adapter exists
	LocationRequired bool            `json:"locationRequired"`
	Interfaces       []WifiInterface `json:"interfaces"`
}

// WifiInterface is one wireless adapter.
type WifiInterface struct {
	GUID        string  `json:"guid"`
	Description string  `json:"description"`
	State       string  `json:"state"`
	Connected   bool    `json:"connected"`
	SSID        string  `json:"ssid"`
	BSSID       string  `json:"bssid"`
	Profile     string  `json:"profile"`
	Signal      int     `json:"signal"` // 0-100
	RSSI        int     `json:"rssi"`   // dBm
	Channel     int     `json:"channel"`
	Band        string  `json:"band"`
	FrequencyMH int     `json:"frequencyMhz"`
	PHY         string  `json:"phy"`
	RxMbps      float64 `json:"rxMbps"`
	TxMbps      float64 `json:"txMbps"`
	Security    string  `json:"security"`
	Cipher      string  `json:"cipher"`
}

// WifiNetwork is one access point seen in a scan.
type WifiNetwork struct {
	SSID      string `json:"ssid"`
	BSSID     string `json:"bssid"`
	Signal    int    `json:"signal"`
	RSSI      int    `json:"rssi"`
	Channel   int    `json:"channel"`
	Band      string `json:"band"`
	PHY       string `json:"phy"`
	Security  string `json:"security"`
	Connected bool   `json:"connected"`
}

var (
	wlanapi                       = windows.NewLazySystemDLL("wlanapi.dll")
	procWlanOpenHandle            = wlanapi.NewProc("WlanOpenHandle")
	procWlanCloseHandle           = wlanapi.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces        = wlanapi.NewProc("WlanEnumInterfaces")
	procWlanQueryInterface        = wlanapi.NewProc("WlanQueryInterface")
	procWlanGetNetworkBssList     = wlanapi.NewProc("WlanGetNetworkBssList")
	procWlanGetAvailableNetworkLs = wlanapi.NewProc("WlanGetAvailableNetworkList")
	procWlanScan                  = wlanapi.NewProc("WlanScan")
	procWlanFreeMemory            = wlanapi.NewProc("WlanFreeMemory")

	errNoWlanService = errors.New("the WLAN AutoConfig service isn't running or there is no Wi-Fi adapter")
)

const (
	wlanIntfOpcodeCurrentConnection = 7
	dot11BssTypeAny                 = 3
	sizeofInterfaceInfo             = 16 + 512 + 4
	sizeofBssEntry                  = 360
	sizeofAvailableNetwork          = 628
)

type wlanClient struct{ h windows.Handle }

func openWlan() (*wlanClient, error) {
	if err := wlanapi.Load(); err != nil {
		return nil, errNoWlanService
	}
	var negotiated uint32
	var h windows.Handle
	ret, _, _ := procWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&h)))
	if ret != 0 {
		return nil, errNoWlanService
	}
	return &wlanClient{h: h}, nil
}

func (c *wlanClient) Close() { procWlanCloseHandle.Call(uintptr(c.h), 0) }

type wlanIface struct {
	guid        windows.GUID
	description string
	state       uint32
}

func (c *wlanClient) interfaces() ([]wlanIface, error) {
	var list unsafe.Pointer
	if ret, _, _ := procWlanEnumInterfaces.Call(uintptr(c.h), 0, uintptr(unsafe.Pointer(&list))); ret != 0 {
		return nil, windows.Errno(ret)
	}
	defer procWlanFreeMemory.Call(uintptr(list))
	n := *(*uint32)(list)
	var out []wlanIface
	for i := range uintptr(n) {
		p := unsafe.Add(list, 8+i*sizeofInterfaceInfo)
		desc := unsafe.Slice((*uint16)(unsafe.Add(p, 16)), 256)
		out = append(out, wlanIface{
			guid:        *(*windows.GUID)(p),
			description: windows.UTF16ToString(desc),
			state:       *(*uint32)(unsafe.Add(p, 16+512)),
		})
	}
	return out, nil
}

// Status returns the current Wi-Fi connection of every wireless adapter.
func (s *WifiService) Status() (WifiStatus, error) {
	c, err := openWlan()
	if err != nil {
		return WifiStatus{}, nil
	}
	defer c.Close()
	ifaces, err := c.interfaces()
	if err != nil || len(ifaces) == 0 {
		return WifiStatus{}, nil
	}
	st := WifiStatus{Available: true}
	for _, it := range ifaces {
		wi := WifiInterface{
			GUID:        it.guid.String(),
			Description: it.description,
			State:       wlanStateName(it.state),
		}
		if it.state == 1 { // connected
			if err := c.fillConnection(&it, &wi); errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				st.LocationRequired = true
			}
		}
		st.Interfaces = append(st.Interfaces, wi)
	}
	return st, nil
}

func (c *wlanClient) fillConnection(it *wlanIface, wi *WifiInterface) error {
	var size uint32
	var data unsafe.Pointer
	ret, _, _ := procWlanQueryInterface.Call(uintptr(c.h), uintptr(unsafe.Pointer(&it.guid)),
		wlanIntfOpcodeCurrentConnection, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
	if ret != 0 {
		return windows.Errno(ret)
	}
	defer procWlanFreeMemory.Call(uintptr(data))
	b := unsafe.Slice((*byte)(data), 604)

	wi.Connected = true
	wi.Profile = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Add(data, 8)), 256))
	a := b[520:] // WLAN_ASSOCIATION_ATTRIBUTES
	ssidLen := min(binary.LittleEndian.Uint32(a[0:]), 32)
	wi.SSID = string(a[4 : 4+ssidLen])
	wi.BSSID = net.HardwareAddr(a[40:46]).String()
	wi.PHY = phyName(binary.LittleEndian.Uint32(a[48:]))
	wi.Signal = int(binary.LittleEndian.Uint32(a[56:]))
	wi.RxMbps = float64(binary.LittleEndian.Uint32(a[60:])) / 1000
	wi.TxMbps = float64(binary.LittleEndian.Uint32(a[64:])) / 1000
	sec := b[588:] // WLAN_SECURITY_ATTRIBUTES
	wi.Security = authName(binary.LittleEndian.Uint32(sec[8:]))
	wi.Cipher = cipherName(binary.LittleEndian.Uint32(sec[12:]))
	if binary.LittleEndian.Uint32(sec[0:]) == 0 {
		wi.Security = "Open"
	}

	// RSSI and channel come from the BSS entry of the access point we're on.
	if bss, err := c.bssList(it); err == nil {
		for _, n := range bss {
			if n.BSSID == wi.BSSID {
				wi.RSSI, wi.Channel, wi.Band = n.RSSI, n.Channel, n.Band
				wi.FrequencyMH = n.freqMHz
				break
			}
		}
	}
	return nil
}

type bssEntry struct {
	WifiNetwork
	freqMHz int
}

func (c *wlanClient) bssList(it *wlanIface) ([]bssEntry, error) {
	var list unsafe.Pointer
	ret, _, _ := procWlanGetNetworkBssList.Call(uintptr(c.h), uintptr(unsafe.Pointer(&it.guid)),
		0, dot11BssTypeAny, 0, 0, uintptr(unsafe.Pointer(&list)))
	if ret != 0 {
		return nil, windows.Errno(ret)
	}
	defer procWlanFreeMemory.Call(uintptr(list))
	n := *(*uint32)(unsafe.Add(list, 4))
	var out []bssEntry
	for i := range uintptr(n) {
		e := unsafe.Slice((*byte)(unsafe.Add(list, 8+i*sizeofBssEntry)), sizeofBssEntry)
		ssidLen := min(binary.LittleEndian.Uint32(e[0:]), 32)
		freq := int(binary.LittleEndian.Uint32(e[92:]) / 1000)
		ch, band := channelOf(freq)
		out = append(out, bssEntry{
			WifiNetwork: WifiNetwork{
				SSID:    string(e[4 : 4+ssidLen]),
				BSSID:   net.HardwareAddr(e[40:46]).String(),
				PHY:     phyName(binary.LittleEndian.Uint32(e[52:])),
				RSSI:    int(int32(binary.LittleEndian.Uint32(e[56:]))),
				Signal:  int(binary.LittleEndian.Uint32(e[60:])),
				Channel: ch,
				Band:    band,
			},
			freqMHz: freq,
		})
	}
	return out, nil
}

// securityBySSID maps SSIDs to their auth type from the available-network list.
func (c *wlanClient) securityBySSID(it *wlanIface) map[string]string {
	out := map[string]string{}
	var list unsafe.Pointer
	ret, _, _ := procWlanGetAvailableNetworkLs.Call(uintptr(c.h), uintptr(unsafe.Pointer(&it.guid)),
		0, 0, uintptr(unsafe.Pointer(&list)))
	if ret != 0 {
		return out
	}
	defer procWlanFreeMemory.Call(uintptr(list))
	n := *(*uint32)(list)
	for i := range uintptr(n) {
		e := unsafe.Slice((*byte)(unsafe.Add(list, 8+i*sizeofAvailableNetwork)), sizeofAvailableNetwork)
		ssidLen := min(binary.LittleEndian.Uint32(e[512:]), 32)
		ssid := string(e[516 : 516+ssidLen])
		auth := authName(binary.LittleEndian.Uint32(e[612:]))
		if binary.LittleEndian.Uint32(e[608:]) == 0 {
			auth = "Open"
		}
		out[ssid] = auth
	}
	return out
}

// Scan asks the adapters to rescan and returns the nearby access points.
func (s *WifiService) Scan(rescan bool) ([]WifiNetwork, error) {
	c, err := openWlan()
	if err != nil {
		return nil, err
	}
	defer c.Close()
	ifaces, err := c.interfaces()
	if err != nil {
		return nil, err
	}
	if len(ifaces) == 0 {
		return nil, errors.New("no Wi-Fi adapter found")
	}
	if rescan {
		for _, it := range ifaces {
			procWlanScan.Call(uintptr(c.h), uintptr(unsafe.Pointer(&it.guid)), 0, 0, 0)
		}
		time.Sleep(4 * time.Second) // Windows finishes a scan within 4 seconds
	}

	connected := map[string]bool{}
	if st, _ := s.Status(); st.Available {
		for _, wi := range st.Interfaces {
			if wi.BSSID != "" {
				connected[wi.BSSID] = true
			}
		}
	}

	var out []WifiNetwork
	for _, it := range ifaces {
		bss, err := c.bssList(&it)
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, errors.New("location-required")
		}
		if err != nil {
			return nil, fmt.Errorf("reading networks: %w", err)
		}
		sec := c.securityBySSID(&it)
		for _, b := range bss {
			n := b.WifiNetwork
			n.Security = sec[n.SSID]
			n.Connected = connected[n.BSSID]
			if n.SSID == "" {
				n.SSID = "(hidden network)"
			}
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RSSI > out[j].RSSI })
	return out, nil
}

// OpenLocationSettings opens the Windows privacy page that unlocks Wi-Fi details.
func (s *WifiService) OpenLocationSettings() error {
	return openURL("ms-settings:privacy-location")
}

func channelOf(mhz int) (int, string) {
	switch {
	case mhz == 2484:
		return 14, "2.4 GHz"
	case mhz >= 2412 && mhz < 2484:
		return (mhz - 2407) / 5, "2.4 GHz"
	case mhz >= 5150 && mhz <= 5925:
		return (mhz - 5000) / 5, "5 GHz"
	case mhz > 5925 && mhz <= 7125:
		return (mhz - 5950) / 5, "6 GHz"
	default:
		return 0, ""
	}
}

func wlanStateName(s uint32) string {
	return map[uint32]string{
		0: "Not ready", 1: "Connected", 2: "Ad hoc", 3: "Disconnecting",
		4: "Disconnected", 5: "Associating", 6: "Discovering", 7: "Authenticating",
	}[s]
}

func phyName(p uint32) string {
	return map[uint32]string{
		4: "802.11a", 5: "802.11b", 6: "802.11g", 7: "Wi-Fi 4 (802.11n)",
		8: "Wi-Fi 5 (802.11ac)", 9: "802.11ad", 10: "Wi-Fi 6 (802.11ax)", 11: "Wi-Fi 7 (802.11be)",
	}[p]
}

func authName(a uint32) string {
	return map[uint32]string{
		1: "Open", 2: "WEP (shared key)", 3: "WPA-Enterprise", 4: "WPA-Personal", 5: "WPA-None",
		6: "WPA2-Enterprise", 7: "WPA2-Personal", 8: "WPA3-Enterprise 192-bit", 9: "WPA3-Personal",
		10: "Enhanced Open (OWE)", 11: "WPA3-Enterprise",
	}[a]
}

func cipherName(c uint32) string {
	return map[uint32]string{
		0: "None", 1: "WEP-40", 2: "TKIP", 4: "CCMP (AES)", 5: "WEP-104", 6: "BIP",
		8: "GCMP-128", 9: "GCMP-256", 10: "CCMP-256", 0x100: "WPA-Group", 0x101: "WEP",
	}[c]
}
