package cast

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aniwatch-mygo/internal/miruro"
)

// Status represents the live state of an active Chromecast session.
type Status struct {
	Connected      bool
	Device         Device
	PlayerState    string // IDLE, BUFFERING, PLAYING, PAUSED
	IdleReason     string // FINISHED, CANCELLED, INTERRUPTED, ERROR
	CurrentTime    float64
	Duration       float64
	Volume         float64 // 0..100
	Muted          bool
	SubActive      bool
	HasSubTrack    bool
	MediaSessionID int
	CurrentEpisode string
	QueueLen       int
	LastError      string
}

// Controller abstracts Chromecast discovery and playback for clean headless UI testing.
type Controller interface {
	Discover(ctx context.Context) ([]Device, error)
	Connect(ctx context.Context, dev Device) error
	Disconnect() error
	Load(ctx context.Context, st miruro.PlayableStream, title, subtitle, coverURL string, startSec float64) error
	LoadQueue(ctx context.Context, items []QueueItem, startIdx int, startSec float64, expectSubs bool, resolver ResolveEpisodeFunc) error
	QueueNext() error
	QueuePrev() error
	Play() error
	Pause() error
	TogglePause() error
	Seek(seconds float64) error
	SeekRel(delta float64) error
	SetVolume(vol float64) error
	ToggleMute() error
	ToggleSub() error
	Status() Status
	Close()
}

// Client implements a pure-Go Cast v2 session controller backed by a local LAN HLS proxy.
type Client struct {
	proxy *Proxy

	mu          sync.Mutex
	conn        *tls.Conn
	writeMu     sync.Mutex
	stopCh      chan struct{}
	senderID    string
	transportID string
	sessionID   string
	reqID       atomic.Int64

	status          Status
	statusUpdatedAt time.Time
	launchWaitCh    chan string
	itemIDToEpisode map[int]string
}

// NewClient creates a new Chromecast controller.
func NewClient() *Client {
	return &Client{
		proxy:    NewProxy(miruro.Fetch),
		senderID: fmt.Sprintf("sender-%d", time.Now().UnixNano()%1000000),
	}
}

// Discover finds Chromecast / Google TV devices on the local network.
func (c *Client) Discover(ctx context.Context) ([]Device, error) {
	return Discover(ctx)
}

// Connect establishes a Cast v2 TLS connection to dev and launches the Default Media Receiver.
func (c *Client) Connect(ctx context.Context, dev Device) error {
	_ = c.Disconnect()

	if dev.Port == 0 {
		dev.Port = 8009
	}
	dialer := &net.Dialer{Timeout: 6 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(dev.Host, fmt.Sprintf("%d", dev.Port)))
	if err != nil {
		return fmt.Errorf("connect to %s: %w", dev.DisplayName(), err)
	}
	tlsConn := tls.Client(rawConn, &tls.Config{InsecureSkipVerify: true})
	if deadline, ok := ctx.Deadline(); ok {
		_ = tlsConn.SetDeadline(deadline)
	} else {
		_ = tlsConn.SetDeadline(time.Now().Add(6 * time.Second))
	}
	if err := tlsConn.Handshake(); err != nil {
		_ = tlsConn.Close()
		return fmt.Errorf("TLS handshake with %s: %w", dev.DisplayName(), err)
	}
	_ = tlsConn.SetDeadline(time.Time{})

	stopCh := make(chan struct{})
	launchCh := make(chan string, 2)

	c.mu.Lock()
	c.conn = tlsConn
	c.stopCh = stopCh
	c.transportID = ""
	c.sessionID = ""
	c.launchWaitCh = launchCh
	c.status = Status{
		Connected:   true,
		Device:      dev,
		PlayerState: "IDLE",
		Volume:      100,
		SubActive:   true,
	}
	c.statusUpdatedAt = time.Now()
	c.mu.Unlock()

	go c.readLoop(tlsConn, stopCh)
	go c.heartbeatAndPollLoop(stopCh)

	// 1. Connect virtual channel to receiver-0.
	if err := c.sendJSON("receiver-0", nsConnection, map[string]any{"type": "CONNECT"}); err != nil {
		_ = c.Disconnect()
		return err
	}
	// 2. Launch Default Media Receiver app (CC1AD845).
	if err := c.sendJSON("receiver-0", nsReceiver, map[string]any{
		"type":      "LAUNCH",
		"requestId": c.nextReqID(),
		"appId":     defaultMediaReceiverAppID,
	}); err != nil {
		_ = c.Disconnect()
		return err
	}

	// 3. Wait for RECEIVER_STATUS with the app's transportId.
	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case transportID := <-launchCh:
		if transportID == "" {
			_ = c.Disconnect()
			return fmt.Errorf("receiver did not return a transportId")
		}
		if err := c.sendJSON(transportID, nsConnection, map[string]any{"type": "CONNECT"}); err != nil {
			_ = c.Disconnect()
			return err
		}
		return nil
	case <-stopCh:
		return fmt.Errorf("connection closed while launching Cast receiver")
	case <-waitCtx.Done():
		_ = c.Disconnect()
		return fmt.Errorf("timed out waiting for %s receiver to launch", dev.DisplayName())
	}
}

// Disconnect stops casting and tears down the Cast v2 TLS connection.
func (c *Client) Disconnect() error {
	c.mu.Lock()
	conn := c.conn
	stopCh := c.stopCh
	sessionID := c.sessionID
	c.conn = nil
	c.stopCh = nil
	c.transportID = ""
	c.sessionID = ""
	c.status = Status{}
	c.mu.Unlock()

	if conn != nil {
		if sessionID != "" {
			_ = c.writeToConn(conn, "receiver-0", nsReceiver, map[string]any{
				"type":      "STOP",
				"requestId": c.nextReqID(),
				"sessionId": sessionID,
			})
		}
		_ = c.writeToConn(conn, "receiver-0", nsConnection, map[string]any{"type": "CLOSE"})
		_ = conn.Close()
	}
	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}
	return nil
}

// Close shuts down both the active Cast session and the LAN proxy server.
func (c *Client) Close() {
	_ = c.Disconnect()
	if c.proxy != nil {
		c.proxy.Close()
	}
}

// Load registers st with the LAN HLS proxy and sends a Cast v2 LOAD command to the connected TV.
func (c *Client) Load(ctx context.Context, st miruro.PlayableStream, title, subtitle, coverURL string, startSec float64) error {
	c.mu.Lock()
	connected := c.status.Connected
	dev := c.status.Device
	tid := c.transportID
	c.mu.Unlock()

	if !connected || tid == "" {
		return fmt.Errorf("not connected to a Chromecast device")
	}

	mediaURL, subURL, contentType, err := c.proxy.SetStream(dev.Host, st)
	if err != nil {
		return err
	}

	metadata := map[string]any{
		"metadataType": 0,
		"title":        title,
	}
	if subtitle != "" {
		metadata["subtitle"] = subtitle
	}
	if coverURL != "" {
		metadata["images"] = []map[string]any{{"url": coverURL}}
	}

	media := map[string]any{
		"contentId":   mediaURL,
		"contentType": contentType,
		"streamType":  "BUFFERED",
		"metadata":    metadata,
	}

	var activeTracks []int
	hasSubs := subURL != ""
	if hasSubs {
		media["tracks"] = []map[string]any{{
			"trackId":          1,
			"type":             "TEXT",
			"subtype":          "SUBTITLES",
			"trackContentId":   subURL,
			"trackContentType": "text/vtt",
			"name":             "English",
			"language":         "en-US",
		}}
		media["textTrackStyle"] = map[string]any{
			"backgroundColor": "#00000080",
			"foregroundColor": "#FFFFFFFF",
			"edgeType":        "OUTLINE",
			"edgeColor":       "#000000FF",
			"fontScale":       1.1,
		}
		activeTracks = []int{1}
	}

	payload := map[string]any{
		"type":        "LOAD",
		"requestId":   c.nextReqID(),
		"media":       media,
		"autoplay":    true,
		"currentTime": max(0.0, startSec),
	}
	if len(activeTracks) > 0 {
		payload["activeTrackIds"] = activeTracks
	}

	c.mu.Lock()
	c.status.PlayerState = "BUFFERING"
	c.status.IdleReason = ""
	c.status.CurrentTime = max(0.0, startSec)
	c.status.HasSubTrack = hasSubs
	c.status.SubActive = hasSubs
	c.status.CurrentEpisode = ""
	c.status.QueueLen = 1
	c.status.LastError = ""
	c.itemIDToEpisode = nil
	c.statusUpdatedAt = time.Now()
	c.mu.Unlock()

	return c.sendJSON(tid, nsMedia, payload)
}

// LoadQueue loads a windowed series queue (up to 25 episodes around startIdx) onto Chromecast
// using Cast v2 QUEUE_LOAD so the TV auto-advances and supports Next/Prev Track from TV/phone remotes.
func (c *Client) LoadQueue(ctx context.Context, items []QueueItem, startIdx int, startSec float64, expectSubs bool, resolver ResolveEpisodeFunc) error {
	c.mu.Lock()
	connected := c.status.Connected
	dev := c.status.Device
	tid := c.transportID
	c.mu.Unlock()

	if !connected || tid == "" {
		return fmt.Errorf("not connected to a Chromecast device")
	}
	if len(items) == 0 {
		return fmt.Errorf("empty cast queue")
	}
	if startIdx < 0 || startIdx >= len(items) {
		startIdx = 0
	}

	// Keep Cast JSON payload compact even for 1000-episode shows: 2 previous + current + 22 upcoming.
	winStart := max(0, startIdx-2)
	winEnd := min(len(items), startIdx+23)
	window := items[winStart:winEnd]
	relStartIdx := startIdx - winStart

	base, err := c.proxy.SetQueue(dev.Host, window, resolver)
	if err != nil {
		return err
	}

	queueItems := make([]map[string]any, 0, len(window))
	for i, it := range window {
		epPath := url.PathEscape(it.Episode)
		mediaURL := base + "/ep/" + epPath + "/master.m3u8"
		subURL := base + "/ep/" + epPath + "/subs.vtt"

		metadata := map[string]any{
			"metadataType": 0,
			"title":        it.Title,
		}
		if it.Subtitle != "" {
			metadata["subtitle"] = it.Subtitle
		}
		if it.CoverURL != "" {
			metadata["images"] = []map[string]any{{"url": it.CoverURL}}
		}

		contentType := "application/x-mpegurl"
		if it.Stream != nil && !it.Stream.IsHLS {
			contentType = "video/mp4"
		}

		media := map[string]any{
			"contentId":   mediaURL,
			"contentType": contentType,
			"streamType":  "BUFFERED",
			"metadata":    metadata,
		}
		if expectSubs {
			media["tracks"] = []map[string]any{{
				"trackId":          1,
				"type":             "TEXT",
				"subtype":          "SUBTITLES",
				"trackContentId":   subURL,
				"trackContentType": "text/vtt",
				"name":             "English",
				"language":         "en-US",
			}}
			media["textTrackStyle"] = map[string]any{
				"backgroundColor": "#00000080",
				"foregroundColor": "#FFFFFFFF",
				"edgeType":        "OUTLINE",
				"edgeColor":       "#000000FF",
				"fontScale":       1.1,
			}
		}

		qItem := map[string]any{
			"media":       media,
			"autoplay":    true,
			"preloadTime": 20,
			"customData":  map[string]any{"episode": it.Episode},
		}
		if i == relStartIdx && startSec > 0 {
			qItem["startTime"] = startSec
		}
		if expectSubs {
			qItem["activeTrackIds"] = []int{1}
		}
		queueItems = append(queueItems, qItem)
	}

	payload := map[string]any{
		"type":       "QUEUE_LOAD",
		"requestId":  c.nextReqID(),
		"items":      queueItems,
		"startIndex": relStartIdx,
		"repeatMode": "REPEAT_OFF",
	}

	c.mu.Lock()
	c.status.PlayerState = "BUFFERING"
	c.status.IdleReason = ""
	c.status.CurrentTime = max(0.0, startSec)
	c.status.HasSubTrack = expectSubs
	c.status.SubActive = expectSubs
	c.status.CurrentEpisode = window[relStartIdx].Episode
	c.status.QueueLen = len(window)
	c.status.LastError = ""
	c.itemIDToEpisode = make(map[int]string)
	c.statusUpdatedAt = time.Now()
	c.mu.Unlock()

	return c.sendJSON(tid, nsMedia, payload)
}

// QueueNext advances Chromecast's native media queue by one episode.
func (c *Client) QueueNext() error {
	return c.sendMediaCommand("QUEUE_UPDATE", map[string]any{"jump": 1})
}

// QueuePrev steps Chromecast's native media queue back by one episode.
func (c *Client) QueuePrev() error {
	return c.sendMediaCommand("QUEUE_UPDATE", map[string]any{"jump": -1})
}

func (c *Client) Play() error {
	return c.sendMediaCommand("PLAY", nil)
}

func (c *Client) Pause() error {
	return c.sendMediaCommand("PAUSE", nil)
}

func (c *Client) TogglePause() error {
	st := c.Status()
	if st.PlayerState == "PAUSED" {
		return c.Play()
	}
	return c.Pause()
}

func (c *Client) Seek(seconds float64) error {
	sec := max(0.0, seconds)
	if err := c.sendMediaCommand("SEEK", map[string]any{"currentTime": sec}); err != nil {
		return err
	}
	c.mu.Lock()
	c.status.CurrentTime = sec
	c.statusUpdatedAt = time.Now()
	c.mu.Unlock()
	return nil
}

func (c *Client) SeekRel(delta float64) error {
	st := c.Status()
	target := max(0.0, st.CurrentTime+delta)
	if st.Duration > 0 && target > st.Duration {
		target = st.Duration
	}
	return c.Seek(target)
}

func (c *Client) SetVolume(vol float64) error {
	clamped := max(0.0, min(vol, 100.0))
	level := clamped / 100.0
	if err := c.sendJSON("receiver-0", nsReceiver, map[string]any{
		"type":      "SET_VOLUME",
		"requestId": c.nextReqID(),
		"volume":    map[string]any{"level": level},
	}); err != nil {
		return err
	}
	c.mu.Lock()
	c.status.Volume = clamped
	c.mu.Unlock()
	return nil
}

func (c *Client) ToggleMute() error {
	st := c.Status()
	next := !st.Muted
	if err := c.sendJSON("receiver-0", nsReceiver, map[string]any{
		"type":      "SET_VOLUME",
		"requestId": c.nextReqID(),
		"volume":    map[string]any{"muted": next},
	}); err != nil {
		return err
	}
	c.mu.Lock()
	c.status.Muted = next
	c.mu.Unlock()
	return nil
}

func (c *Client) ToggleSub() error {
	c.mu.Lock()
	hasSub := c.status.HasSubTrack
	next := !c.status.SubActive
	c.mu.Unlock()
	if !hasSub {
		return nil
	}
	tracks := []int{}
	if next {
		tracks = []int{1}
	}
	if err := c.sendMediaCommand("EDIT_TRACKS_INFO", map[string]any{"activeTrackIds": tracks}); err != nil {
		return err
	}
	c.mu.Lock()
	c.status.SubActive = next
	c.mu.Unlock()
	return nil
}

// Status returns the current Chromecast playback status with smooth local time interpolation while PLAYING.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.status
	if st.Connected && st.PlayerState == "PLAYING" && !c.statusUpdatedAt.IsZero() {
		elapsed := time.Since(c.statusUpdatedAt).Seconds()
		if elapsed > 0 && elapsed < 10 {
			st.CurrentTime += elapsed
			if st.Duration > 0 && st.CurrentTime > st.Duration {
				st.CurrentTime = st.Duration
			}
		}
	}
	return st
}

func (c *Client) sendMediaCommand(cmdType string, extra map[string]any) error {
	c.mu.Lock()
	tid := c.transportID
	msid := c.status.MediaSessionID
	c.mu.Unlock()
	if tid == "" || msid == 0 {
		return fmt.Errorf("no active cast media session")
	}
	body := map[string]any{
		"type":           cmdType,
		"requestId":      c.nextReqID(),
		"mediaSessionId": msid,
	}
	for k, v := range extra {
		body[k] = v
	}
	return c.sendJSON(tid, nsMedia, body)
}

func (c *Client) nextReqID() int64 {
	return c.reqID.Add(1)
}

func (c *Client) sendJSON(dest, ns string, payload map[string]any) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("cast connection closed")
	}
	return c.writeToConn(conn, dest, ns, payload)
}

func (c *Client) writeToConn(conn *tls.Conn, dest, ns string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	msg := CastMessage{
		ProtocolVersion: protoVersionCastV2,
		SourceID:        c.senderID,
		DestinationID:   dest,
		Namespace:       ns,
		PayloadType:     payloadTypeString,
		PayloadUTF8:     string(raw),
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err = WriteFrame(conn, msg)
	_ = conn.SetWriteDeadline(time.Time{})
	return err
}

func (c *Client) heartbeatAndPollLoop(stopCh chan struct{}) {
	hb := time.NewTicker(5 * time.Second)
	poll := time.NewTicker(1500 * time.Millisecond)
	defer hb.Stop()
	defer poll.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-hb.C:
			_ = c.sendJSON("receiver-0", nsHeartbeat, map[string]any{"type": "PING"})
		case <-poll.C:
			c.mu.Lock()
			tid := c.transportID
			msid := c.status.MediaSessionID
			c.mu.Unlock()
			if tid != "" && msid > 0 {
				_ = c.sendJSON(tid, nsMedia, map[string]any{
					"type":           "GET_STATUS",
					"requestId":      c.nextReqID(),
					"mediaSessionId": msid,
				})
			}
		}
	}
}

func (c *Client) readLoop(conn *tls.Conn, stopCh chan struct{}) {
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
			c.status.Connected = false
			c.status.PlayerState = "IDLE"
		}
		c.mu.Unlock()
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}()

	for {
		msg, err := ReadFrame(conn)
		if err != nil {
			return
		}
		if msg.PayloadType != payloadTypeString || msg.PayloadUTF8 == "" {
			continue
		}
		c.handleIncoming(msg)
	}
}

func (c *Client) handleIncoming(msg CastMessage) {
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(msg.PayloadUTF8), &envelope); err != nil {
		return
	}

	switch msg.Namespace {
	case nsHeartbeat:
		if envelope.Type == "PING" {
			_ = c.sendJSON(msg.SourceID, nsHeartbeat, map[string]any{"type": "PONG"})
		}
	case nsReceiver:
		if envelope.Type == "RECEIVER_STATUS" {
			c.handleReceiverStatus(msg.PayloadUTF8)
		}
	case nsMedia:
		switch envelope.Type {
		case "MEDIA_STATUS":
			c.handleMediaStatus(msg.PayloadUTF8)
		case "LOAD_FAILED", "LOAD_CANCELLED", "INVALID_REQUEST":
			c.mu.Lock()
			c.status.PlayerState = "IDLE"
			c.status.LastError = "Chromecast could not load this stream (" + envelope.Type + "). Try another server."
			c.mu.Unlock()
		}
	case nsConnection:
		if envelope.Type == "CLOSE" && msg.SourceID != "receiver-0" {
			c.mu.Lock()
			if msg.SourceID == c.transportID {
				c.transportID = ""
				c.status.PlayerState = "IDLE"
			}
			c.mu.Unlock()
		}
	}
}

func (c *Client) handleReceiverStatus(payload string) {
	var resp struct {
		Status struct {
			Applications []struct {
				AppID       string `json:"appId"`
				SessionID   string `json:"sessionId"`
				TransportID string `json:"transportId"`
			} `json:"applications"`
			Volume *struct {
				Level float64 `json:"level"`
				Muted bool    `json:"muted"`
			} `json:"volume"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(payload), &resp); err != nil {
		return
	}

	c.mu.Lock()
	if resp.Status.Volume != nil {
		c.status.Volume = resp.Status.Volume.Level * 100.0
		c.status.Muted = resp.Status.Volume.Muted
	}
	var foundTID string
	for _, app := range resp.Status.Applications {
		if app.AppID == defaultMediaReceiverAppID && app.TransportID != "" {
			c.transportID = app.TransportID
			c.sessionID = app.SessionID
			foundTID = app.TransportID
			break
		}
	}
	waitCh := c.launchWaitCh
	c.mu.Unlock()

	if foundTID != "" && waitCh != nil {
		select {
		case waitCh <- foundTID:
		default:
		}
	}
}

func (c *Client) handleMediaStatus(payload string) {
	var resp struct {
		Status []struct {
			MediaSessionID int     `json:"mediaSessionId"`
			CurrentItemID  int     `json:"currentItemId"`
			PlayerState    string  `json:"playerState"`
			IdleReason     string  `json:"idleReason"`
			CurrentTime    float64 `json:"currentTime"`
			ActiveTrackIDs []int   `json:"activeTrackIds"`
			Media          *struct {
				ContentID string  `json:"contentId"`
				Duration  float64 `json:"duration"`
			} `json:"media"`
			Items []struct {
				ItemID     int `json:"itemId"`
				CustomData *struct {
					Episode string `json:"episode"`
				} `json:"customData"`
				Media *struct {
					ContentID string `json:"contentId"`
				} `json:"media"`
			} `json:"items"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(payload), &resp); err != nil || len(resp.Status) == 0 {
		return
	}
	ms := resp.Status[0]

	c.mu.Lock()
	defer c.mu.Unlock()
	if ms.MediaSessionID > 0 {
		c.status.MediaSessionID = ms.MediaSessionID
	}
	if ms.PlayerState != "" {
		c.status.PlayerState = ms.PlayerState
	}
	c.status.IdleReason = ms.IdleReason
	c.status.CurrentTime = ms.CurrentTime
	if ms.Media != nil {
		if ms.Media.Duration > 0 {
			c.status.Duration = ms.Media.Duration
		}
		if ep := episodeFromProxyURL(ms.Media.ContentID); ep != "" {
			c.status.CurrentEpisode = ep
		}
	}
	if len(ms.Items) > 0 {
		if c.itemIDToEpisode == nil {
			c.itemIDToEpisode = make(map[int]string)
		}
		for _, it := range ms.Items {
			ep := ""
			if it.CustomData != nil && it.CustomData.Episode != "" {
				ep = it.CustomData.Episode
			} else if it.Media != nil {
				ep = episodeFromProxyURL(it.Media.ContentID)
			}
			if it.ItemID > 0 && ep != "" {
				c.itemIDToEpisode[it.ItemID] = ep
			}
		}
	}
	if ms.CurrentItemID > 0 {
		if ep, ok := c.itemIDToEpisode[ms.CurrentItemID]; ok && ep != "" {
			c.status.CurrentEpisode = ep
		}
	}
	if c.status.HasSubTrack {
		c.status.SubActive = len(ms.ActiveTrackIDs) > 0
	}
	c.statusUpdatedAt = time.Now()
}

func episodeFromProxyURL(contentID string) string {
	idx := strings.Index(contentID, "/ep/")
	if idx < 0 {
		return ""
	}
	rest := contentID[idx+len("/ep/"):]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return ""
	}
	ep, err := url.PathUnescape(rest[:slash])
	if err != nil {
		return rest[:slash]
	}
	return ep
}
