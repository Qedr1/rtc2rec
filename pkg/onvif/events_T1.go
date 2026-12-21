package onvif

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	eventNS     = "http://www.onvif.org/ver10/events/wsdl"
	wsn         = "http://docs.oasis-open.org/wsn/b-2"
	wsnAction   = "http://docs.oasis-open.org/wsn/bw-2/SubscriptionManager/"
	motionTopic = "RuleEngine/CellMotionDetector/Motion"
	alarmTopic  = "VideoSource/MotionAlarm"
)

type EventInfo struct {
	Address    string   `json:"address,omitempty"`
	Available  bool     `json:"available"`
	Events     bool     `json:"events"`
	PullPoint  bool     `json:"pullpoint"`
	Topics     []string `json:"topics"`
	Subscribed bool     `json:"subscribed"`
	Error      string   `json:"error,omitempty"`
}

type Subscription struct {
	device   *url.URL
	endpoint string
	expires  time.Time
}

type eventReply struct {
	Body struct {
		Fault        *struct{} `xml:"Fault"`
		Capabilities struct {
			Events struct {
				URL  string `xml:"XAddr"`
				Pull bool   `xml:"WSPullPointSupport"`
			} `xml:"Events"`
		} `xml:"GetCapabilitiesResponse>Capabilities"`
		Topics struct {
			Motion *struct{} `xml:"RuleEngine>CellMotionDetector>Motion"`
			Alarm  *struct{} `xml:"VideoSource>MotionAlarm"`
		} `xml:"GetEventPropertiesResponse>TopicSet"`
		Subscription struct {
			Address string `xml:"SubscriptionReference>Address"`
			Current string `xml:"CurrentTime"`
			End     string `xml:"TerminationTime"`
		} `xml:"CreatePullPointSubscriptionResponse"`
		Pull *struct {
			Messages []struct {
				Topic string `xml:"Topic"`
				Items []struct {
					Name  string `xml:"Name,attr"`
					Value string `xml:"Value,attr"`
				} `xml:"Message>Message>Data>SimpleItem"`
			} `xml:"NotificationMessage"`
		} `xml:"PullMessagesResponse"`
	} `xml:"Body"`
}

func (s *Subscription) request(ctx context.Context, action, body string) (*eventReply, error) {
	const addressing = "http://www.w3.org/2005/08/addressing"
	headers := fmt.Sprintf(`<a:Action xmlns:a="%s">%s</a:Action><a:MessageID xmlns:a="%s">urn:uuid:%s</a:MessageID><a:To xmlns:a="%s">%s</a:To>`, addressing, action, addressing, UUID(), addressing, html.EscapeString(s.endpoint))
	env := newEnvelope(s.device.User, headers)
	env.Append(body)
	req, err := http.NewRequestWithContext(ctx, "POST", s.endpoint, bytes.NewReader(env.Bytes()))
	if err != nil {
		return nil, errors.New("invalid ONVIF endpoint")
	}
	req.Header.Set("Content-Type", `application/soap+xml; charset=utf-8; action="`+action+`"`)
	client := http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("ONVIF request failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("ONVIF HTTP %d", res.StatusCode)
	}
	var reply eventReply
	if err = xml.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&reply); err != nil {
		return nil, errors.New("invalid ONVIF response")
	}
	if reply.Body.Fault != nil {
		return nil, errors.New("ONVIF SOAP fault")
	}
	return &reply, nil
}

// Bind advertised paths to the configured camera. Never forward credentials
// to another host supplied by a discovery or subscription response.
func (s *Subscription) target(addr string) error {
	u, err := url.Parse(strings.TrimSpace(addr))
	if err != nil || !strings.HasPrefix(u.Path, "/") {
		return errors.New("missing ONVIF service address")
	}
	host := s.device.Host
	if u.Port() != "" && u.Hostname() == s.device.Hostname() {
		host = u.Host
	}
	s.endpoint = "http://" + host + u.RequestURI()
	return nil
}

func Subscribe(ctx context.Context, device *url.URL, info *EventInfo) (*Subscription, error) {
	s := &Subscription{device: device, endpoint: "http://" + device.Host + GetPath(device.Path, PathDevice)}
	info.Address = device.Host
	r, err := s.request(ctx, "http://www.onvif.org/ver10/device/wsdl/GetCapabilities", `<tds:GetCapabilities><tds:Category>Events</tds:Category></tds:GetCapabilities>`)
	if err != nil {
		return nil, fmt.Errorf("GetCapabilities: %w", err)
	}
	e := r.Body.Capabilities.Events
	info.Available = true
	info.Events = e.URL != ""
	info.PullPoint = e.Pull
	if !info.Events || !e.Pull {
		return nil, errors.New("ONVIF PullPoint unavailable")
	}
	if err = s.target(e.URL); err != nil {
		return nil, err
	}
	r, err = s.request(ctx, eventNS+"/EventPortType/GetEventPropertiesRequest", `<t:GetEventProperties xmlns:t="`+eventNS+`"/>`)
	if err != nil {
		return nil, fmt.Errorf("GetEventProperties: %w", err)
	}
	if r.Body.Topics.Motion != nil {
		info.Topics = append(info.Topics, motionTopic)
	}
	if r.Body.Topics.Alarm != nil {
		info.Topics = append(info.Topics, alarmTopic)
	}
	if len(info.Topics) == 0 {
		return nil, errors.New("no motion topics advertised")
	}
	r, err = s.request(ctx, eventNS+"/EventPortType/CreatePullPointSubscriptionRequest", `<t:CreatePullPointSubscription xmlns:t="`+eventNS+`"><t:InitialTerminationTime>PT120S</t:InitialTerminationTime></t:CreatePullPointSubscription>`)
	if err != nil {
		return nil, fmt.Errorf("Subscribe: %w", err)
	}
	sub := r.Body.Subscription
	if err = s.target(sub.Address); err != nil {
		return nil, err
	}
	now, _ := time.Parse(time.RFC3339, sub.Current)
	end, _ := time.Parse(time.RFC3339, sub.End)
	ttl := end.Sub(now)
	if ttl <= 0 || now.IsZero() {
		ttl = 120 * time.Second
	}
	s.expires = time.Now().Add(ttl - min(ttl/4, 10*time.Second))
	info.Subscribed = true
	return s, nil
}

func (s *Subscription) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := s.request(ctx, wsnAction+"UnsubscribeRequest", `<b:Unsubscribe xmlns:b="`+wsn+`"/>`)
	return err
}

// Listen returns nil when the caller should replace the expiring subscription.
func (s *Subscription) Listen(ctx context.Context, onMotion func(time.Time)) error {
	for time.Now().Before(s.expires) {
		start := time.Now()
		r, err := s.request(ctx, eventNS+"/PullPointSubscription/PullMessagesRequest", `<t:PullMessages xmlns:t="`+eventNS+`"><t:Timeout>PT4S</t:Timeout><t:MessageLimit>32</t:MessageLimit></t:PullMessages>`)
		if err != nil {
			return fmt.Errorf("PullMessages: %w", err)
		}
		if r.Body.Pull == nil {
			return errors.New("invalid PullMessages response")
		}
		r.motion(onMotion)
		// Some devices return immediately even when there are no events.
		if d := 100*time.Millisecond - time.Since(start); d > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
	}
	return nil
}

func (r *eventReply) motion(onMotion func(time.Time)) {
	for _, msg := range r.Body.Pull.Messages {
		parts := strings.Split(strings.TrimSpace(msg.Topic), "/")
		for i, p := range parts {
			if _, v, ok := strings.Cut(p, ":"); ok {
				parts[i] = v
			}
		}
		topic := strings.Join(parts, "/")
		for _, item := range msg.Items {
			if (topic == motionTopic && item.Name == "IsMotion") || (topic == alarmTopic && item.Name == "State") {
				if value, err := strconv.ParseBool(strings.TrimSpace(item.Value)); err == nil && value {
					onMotion(time.Now())
				}
			}
		}
	}
}
