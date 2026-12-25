package cast

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Device represents a discovered Chromecast / Google TV / Android TV receiver on the LAN.
type Device struct {
	ID    string
	Name  string
	Model string
	Host  string
	Port  int
}

// DisplayName returns a friendly label for UI pickers.
func (d Device) DisplayName() string {
	if d.Name != "" {
		return d.Name
	}
	return d.Host
}

// DeviceFromAddress creates a Device entry from a manual IP or host:port input (default port 8009).
func DeviceFromAddress(raw string) (Device, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Device{}, fmt.Errorf("empty device address")
	}
	host := s
	port := 8009
	if h, p, err := net.SplitHostPort(s); err == nil {
		host = h
		if pn, err := strconv.Atoi(p); err == nil && pn > 0 {
			port = pn
		}
	}
	return Device{
		ID:    fmt.Sprintf("manual:%s:%d", host, port),
		Name:  host,
		Model: "Chromecast",
		Host:  host,
		Port:  port,
	}, nil
}

// Discover searches the local network for Chromecast devices using both pure-Go mDNS multicast
// and macOS's mDNSResponder (via dns-sd) when available, merging and deduplicating results.
func Discover(ctx context.Context) ([]Device, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2500*time.Millisecond)
		defer cancel()
	}

	var mu sync.Mutex
	found := make(map[string]Device)
	addDev := func(d Device) {
		if d.Host == "" {
			return
		}
		if d.Port == 0 {
			d.Port = 8009
		}
		key := d.ID
		if key == "" {
			key = fmt.Sprintf("%s:%d", d.Host, d.Port)
		}
		mu.Lock()
		defer mu.Unlock()
		if cur, exists := found[key]; exists {
			if cur.Name == "" || cur.Name == cur.Host {
				cur.Name = d.Name
			}
			if cur.Model == "" {
				cur.Model = d.Model
			}
			found[key] = cur
			return
		}
		// Deduplicate also by host:port in case one source lacked TXT id.
		for k, cur := range found {
			if cur.Host == d.Host && cur.Port == d.Port {
				if d.Name != "" && (cur.Name == "" || cur.Name == cur.Host) {
					cur.Name = d.Name
				}
				if d.Model != "" && cur.Model == "" {
					cur.Model = d.Model
				}
				if d.ID != "" && cur.ID == "" {
					cur.ID = d.ID
				}
				found[k] = cur
				return
			}
		}
		found[key] = d
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, d := range discoverMDNS(ctx) {
			addDev(d)
		}
	}()

	if runtime.GOOS == "darwin" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, d := range discoverMacDNSSD(ctx) {
				addDev(d)
			}
		}()
	}

	wg.Wait()

	out := make([]Device, 0, len(found))
	for _, d := range found {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].DisplayName()) < strings.ToLower(out[j].DisplayName())
	})
	return out, nil
}

// discoverMDNS sends a unicast-response mDNS PTR query for _googlecast._tcp.local.
// Using an ephemeral UDP port with the QU (unicast response) bit avoids port 5353 conflicts.
func discoverMDNS(ctx context.Context) []Device {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil
	}
	defer conn.Close()

	query := buildMDNSQuery("_googlecast._tcp.local.")
	mcastAddr := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	_, _ = conn.WriteToUDP(query, mcastAddr)

	// Send a second query after 350ms to guard against UDP loss.
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(350 * time.Millisecond):
			_, _ = conn.WriteToUDP(query, mcastAddr)
		}
	}()

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Second)
	}
	_ = conn.SetReadDeadline(deadline)

	// Collect SRV, TXT, and A records across all response packets.
	type srvRec struct {
		target string
		port   int
	}
	srvs := make(map[string]srvRec)
	txts := make(map[string]map[string]string)
	ips := make(map[string]string)

	buf := make([]byte, 65535)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		parseMDNSPacket(buf[:n], func(name string, rtype uint16, rdata []byte, pkt []byte) {
			lname := strings.ToLower(strings.TrimSuffix(name, "."))
			switch rtype {
			case 1: // A
				if len(rdata) == 4 {
					ip := net.IP(rdata).String()
					ips[lname] = ip
				}
			case 33: // SRV
				if len(rdata) >= 6 {
					port := int(binary.BigEndian.Uint16(rdata[4:6]))
					// rdata starts inside pkt; decode target using slice offset.
					target, _ := decodeDNSNameInSlice(pkt, rdata, 6)
					if target != "" {
						srvs[lname] = srvRec{target: strings.ToLower(strings.TrimSuffix(target, ".")), port: port}
					}
				}
			case 16: // TXT
				kv := parseTXTRecord(rdata)
				if len(kv) > 0 {
					txts[lname] = kv
				}
			}
		})
	}

	var out []Device
	for svcName, srv := range srvs {
		if !strings.Contains(svcName, "_googlecast._tcp") {
			continue
		}
		host := ips[srv.target]
		if host == "" {
			if addrs, err := net.LookupHost(srv.target); err == nil && len(addrs) > 0 {
				host = addrs[0]
			}
		}
		if host == "" {
			continue
		}
		kv := txts[svcName]
		name := kv["fn"]
		if name == "" {
			if idx := strings.Index(svcName, "._googlecast"); idx > 0 {
				name = svcName[:idx]
			}
		}
		out = append(out, Device{
			ID:    kv["id"],
			Name:  name,
			Model: kv["md"],
			Host:  host,
			Port:  srv.port,
		})
	}
	return out
}

// buildMDNSQuery builds a standard DNS PTR query with the mDNS unicast-response (QU) bit set.
func buildMDNSQuery(qname string) []byte {
	var pkt []byte
	// Header: ID=0, Flags=0, QDCOUNT=1, AN=0, NS=0, AR=0
	pkt = append(pkt, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0)
	for _, label := range strings.Split(strings.TrimSuffix(qname, "."), ".") {
		pkt = append(pkt, byte(len(label)))
		pkt = append(pkt, label...)
	}
	pkt = append(pkt, 0) // root terminator
	// QTYPE = PTR (12)
	pkt = append(pkt, 0, 12)
	// QCLASS = IN (1) | QU bit (0x8000) -> 0x8001
	pkt = append(pkt, 0x80, 0x01)
	return pkt
}

func parseMDNSPacket(pkt []byte, visit func(name string, rtype uint16, rdata []byte, pkt []byte)) {
	if len(pkt) < 12 {
		return
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	nsCount := int(binary.BigEndian.Uint16(pkt[8:10]))
	arCount := int(binary.BigEndian.Uint16(pkt[10:12]))

	off := 12
	for i := 0; i < qdCount; i++ {
		_, next := decodeDNSName(pkt, off)
		if next < 0 || next+4 > len(pkt) {
			return
		}
		off = next + 4
	}
	totalRR := anCount + nsCount + arCount
	for i := 0; i < totalRR; i++ {
		name, next := decodeDNSName(pkt, off)
		if next < 0 || next+10 > len(pkt) {
			return
		}
		rtype := binary.BigEndian.Uint16(pkt[next : next+2])
		rdlen := int(binary.BigEndian.Uint16(pkt[next+8 : next+10]))
		rstart := next + 10
		if rstart+rdlen > len(pkt) {
			return
		}
		visit(name, rtype, pkt[rstart:rstart+rdlen], pkt)
		off = rstart + rdlen
	}
}

func decodeDNSName(pkt []byte, off int) (string, int) {
	var labels []string
	jumped := false
	endOff := off
	steps := 0
	for off < len(pkt) && steps < 64 {
		steps++
		l := int(pkt[off])
		if l == 0 {
			if !jumped {
				endOff = off + 1
			}
			return strings.Join(labels, "."), endOff
		}
		if l&0xC0 == 0xC0 {
			if off+1 >= len(pkt) {
				return "", -1
			}
			ptr := int(binary.BigEndian.Uint16(pkt[off:off+2]) & 0x3FFF)
			if !jumped {
				endOff = off + 2
				jumped = true
			}
			off = ptr
			continue
		}
		off++
		if off+l > len(pkt) {
			return "", -1
		}
		labels = append(labels, string(pkt[off:off+l]))
		off += l
	}
	return "", -1
}

func decodeDNSNameInSlice(pkt, rdata []byte, relOff int) (string, int) {
	if relOff >= len(rdata) {
		return "", -1
	}
	// Find rdata's absolute offset within pkt to support DNS compression pointers cleanly.
	if len(pkt) > 0 && len(rdata) > 0 {
		// Compute offset by pointer arithmetic via cap difference when sub-sliced from pkt.
		off := len(pkt) - cap(rdata) + relOff
		if off >= 0 && off < len(pkt) {
			return decodeDNSName(pkt, off)
		}
	}
	return decodeDNSName(rdata, relOff)
}

func parseTXTRecord(rdata []byte) map[string]string {
	out := make(map[string]string)
	i := 0
	for i < len(rdata) {
		l := int(rdata[i])
		i++
		if l == 0 || i+l > len(rdata) {
			break
		}
		entry := string(rdata[i : i+l])
		i += l
		if eq := strings.IndexByte(entry, '='); eq > 0 {
			out[entry[:eq]] = entry[eq+1:]
		}
	}
	return out
}

// discoverMacDNSSD leverages macOS's native mDNSResponder via /usr/bin/dns-sd for fast cached discovery.
func discoverMacDNSSD(ctx context.Context) []Device {
	browseCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(browseCtx, "/usr/bin/dns-sd", "-B", "_googlecast._tcp", "local.")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		return nil
	}

	var instances []string
	seenInst := make(map[string]struct{})
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, "Add") || !strings.Contains(line, "_googlecast._tcp.") {
			continue
		}
		idx := strings.Index(line, "_googlecast._tcp.")
		if idx < 0 {
			continue
		}
		inst := strings.TrimSpace(line[idx+len("_googlecast._tcp."):])
		if inst != "" {
			if _, ok := seenInst[inst]; !ok {
				seenInst[inst] = struct{}{}
				instances = append(instances, inst)
			}
		}
	}
	_ = cmd.Wait()

	if len(instances) == 0 {
		return nil
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var out []Device

	for _, inst := range instances {
		name := inst
		wg.Add(1)
		go func() {
			defer wg.Done()
			if d, ok := lookupMacDNSSDInstance(ctx, name); ok {
				mu.Lock()
				out = append(out, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return out
}

func lookupMacDNSSDInstance(ctx context.Context, instance string) (Device, bool) {
	lCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(lCtx, "/usr/bin/dns-sd", "-L", instance, "_googlecast._tcp", "local.")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Device{}, false
	}
	if err := cmd.Start(); err != nil {
		return Device{}, false
	}

	var hostTarget string
	port := 8009
	kv := make(map[string]string)

	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.Contains(line, "can be reached at ") {
			idx := strings.Index(line, "can be reached at ")
			rest := strings.TrimSpace(line[idx+len("can be reached at "):])
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				hp := fields[0]
				if h, p, err := net.SplitHostPort(hp); err == nil {
					hostTarget = strings.TrimSuffix(h, ".")
					if pn, err := strconv.Atoi(p); err == nil && pn > 0 {
						port = pn
					}
				}
			}
		} else if strings.Contains(line, "fn=") || strings.Contains(line, "id=") || strings.Contains(line, "md=") {
			for k, v := range parseDNSSDTXTLine(line) {
				kv[k] = v
			}
			if hostTarget != "" {
				cancel()
				break
			}
		}
	}
	_ = cmd.Wait()

	if hostTarget == "" {
		return Device{}, false
	}
	ip := resolveIPv4Mac(ctx, hostTarget)
	if ip == "" {
		return Device{}, false
	}
	friendly := kv["fn"]
	if friendly == "" {
		friendly = instance
	}
	return Device{
		ID:    kv["id"],
		Name:  friendly,
		Model: kv["md"],
		Host:  ip,
		Port:  port,
	}, true
}

func parseDNSSDTXTLine(line string) map[string]string {
	out := make(map[string]string)
	// dns-sd escapes spaces inside TXT values as "\ "
	var tokens []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) {
			cur.WriteByte(line[i+1])
			i++
			continue
		}
		if line[i] == ' ' || line[i] == '\t' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(line[i])
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	for _, tok := range tokens {
		if eq := strings.IndexByte(tok, '='); eq > 0 {
			out[tok[:eq]] = tok[eq+1:]
		}
	}
	return out
}

func resolveIPv4Mac(ctx context.Context, hostTarget string) string {
	if ip := net.ParseIP(hostTarget); ip != nil && ip.To4() != nil {
		return ip.String()
	}
	// First try Go's resolver (uses mDNSResponder on macOS).
	rCtx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	if ips, err := net.DefaultResolver.LookupIP(rCtx, "ip4", hostTarget); err == nil && len(ips) > 0 {
		return ips[0].String()
	}
	// Fallback: dns-sd -G v4 <hostTarget>
	gCtx, gCancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer gCancel()
	cmd := exec.CommandContext(gCtx, "/usr/bin/dns-sd", "-G", "v4", hostTarget)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	if err := cmd.Start(); err != nil {
		return ""
	}
	var resolved string
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		for _, f := range fields {
			if ip := net.ParseIP(f); ip != nil && ip.To4() != nil && !ip.IsLoopback() {
				resolved = ip.String()
				gCancel()
				break
			}
		}
	}
	_ = cmd.Wait()
	return resolved
}
